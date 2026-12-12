// Package actors is the Go client for workerkit actors (@workerkit/actors): the same shape as the
// JavaScript createClient. It talks to a local workerkit worker or to the hosted actor API
// (https://actors.workers.base.dply.io/v1/<worker>, with a project token).
//
//	c := actors.New("http://127.0.0.1:8100", actors.WithHeader("X-Worker", "actors-chat"))
//	room := c.Actor("chat").GetOrCreate("lobby")
//	var m struct{ ID int; Who, Text string }
//	err := room.Call(ctx, &m, "say", "ann", "hi")
package actors

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Error is an error an actor action (or the gateway) returned: {"ok":false,"error":{...}}.
type Error struct {
	Code     string          `json:"code"`
	Message  string          `json:"message"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Client holds the base URL and credentials. It is safe for concurrent use.
type Client struct {
	base   string
	token  string
	header http.Header
	hc     *http.Client
}

// Option configures New.
type Option func(*Client)

// WithToken sends a project token: as a Bearer header on HTTP calls and as ?token= on the WebSocket.
func WithToken(t string) Option { return func(c *Client) { c.token = t } }

// WithHTTPClient replaces http.DefaultClient.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.hc = h } }

// WithHeader adds a header to every request (workerkit dev routes by "X-Worker: <name>").
func WithHeader(k, v string) Option { return func(c *Client) { c.header.Set(k, v) } }

// New returns a client for url: a local worker (http://host:port) or the hosted API (https://<gateway>/v1/<worker>).
func New(url string, opts ...Option) *Client {
	c := &Client{base: strings.TrimRight(url, "/"), header: http.Header{}, hc: http.DefaultClient}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Namespace is one actor definition ("chat") on the worker.
type Namespace struct {
	c    *Client
	name string
}

// Actor selects an actor definition by the name given to setup({use: {...}}).
func (c *Client) Actor(name string) Namespace { return Namespace{c, name} }

// Handle is one actor instance. Copy it with WithInput / Existing to change how it is reached.
type Handle struct {
	c      *Client
	Name   string
	Key    []string
	input  any
	create bool
}

// GetOrCreate returns the actor with this key, creating it on first use. With no key the key is [].
func (n Namespace) GetOrCreate(key ...string) *Handle {
	return &Handle{c: n.c, Name: n.name, Key: append([]string{}, key...), create: true}
}

// Get returns a handle that never creates: actions fail with code actor_not_found if the actor is new.
func (n Namespace) Get(key ...string) *Handle {
	h := n.GetOrCreate(key...)
	h.create = false
	return h
}

// WithInput passes input to createState / onCreate if this call creates the actor.
func (h *Handle) WithInput(v any) *Handle { d := *h; d.input = v; return &d }

func (h *Handle) root() string {
	k, _ := json.Marshal(h.Key)
	return h.c.base + "/actors/" + url.PathEscape(h.Name) + "/" + url.PathEscape(string(k))
}

// RequestURL is the actor's onRequest endpoint (with a trailing slash): what the streams client opens.
func (h *Handle) RequestURL() string { return h.root() + "/request/" }

func (c *Client) post(ctx context.Context, u string, body any) (json.RawMessage, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	for k, v := range c.header {
		req.Header[k] = v
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	var r struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error *Error          `json:"error"`
	}
	if json.Unmarshal(data, &r) != nil {
		return nil, &Error{Code: "bad_response", Message: fmt.Sprintf("HTTP %d", res.StatusCode)}
	}
	if !r.OK {
		if r.Error == nil {
			r.Error = &Error{Code: "error", Message: fmt.Sprintf("HTTP %d", res.StatusCode)}
		}
		return nil, r.Error
	}
	return r.Value, nil
}

// Action calls an action over HTTP and returns the raw JSON result.
func (h *Handle) Action(ctx context.Context, name string, args ...any) (json.RawMessage, error) {
	if args == nil {
		args = []any{}
	}
	body := map[string]any{"args": args, "create": h.create}
	if h.input != nil {
		body["input"] = h.input
	}
	return h.c.post(ctx, h.root()+"/action/"+url.PathEscape(name), body)
}

// Call is Action plus decoding the result into out (nil to discard).
func (h *Handle) Call(ctx context.Context, out any, name string, args ...any) error {
	raw, err := h.Action(ctx, name, args...)
	return decode(raw, out, err)
}

func decode(raw json.RawMessage, out any, err error) error {
	if err != nil || out == nil || len(raw) == 0 {
		return err
	}
	return json.Unmarshal(raw, out)
}

// Send puts body on the actor's queue. With wait > 0 it blocks until a consumer calls complete(value)
// (or the wait times out, code "timeout") and returns that value.
func (h *Handle) Send(ctx context.Context, queue string, body any, wait time.Duration) (json.RawMessage, error) {
	b := map[string]any{"body": body}
	if wait > 0 {
		b["wait"] = wait.Milliseconds()
	}
	return h.c.post(ctx, h.root()+"/queue/"+url.PathEscape(queue), b)
}
