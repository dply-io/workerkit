// Package streams is the Go client for workerkit streams (@workerkit/streams), which speak the Durable
// Streams HTTP protocol. A stream is an actor's onRequest endpoint: open it with
// actors Handle.RequestURL(), or with any URL that serves the protocol.
//
//	s := streams.Open(room.RequestURL(), streams.WithToken(tok))
//	s.Create(ctx, streams.CreateOpts{ContentType: "application/json"})
//	s.AppendJSON(ctx, map[string]any{"n": 1}, streams.AppendOpts{})
//	page, _ := s.Read(ctx, "-1", streams.ReadOpts{})
package streams

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// HTTPError is a non-success response.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%d %s", e.Status, strings.TrimSpace(e.Body)) }

// Stream is one stream's URL plus credentials. Safe for concurrent use.
type Stream struct {
	url    string
	token  string
	header http.Header
	hc     *http.Client
}

// Option configures Open.
type Option func(*Stream)

// WithToken sends a Bearer token (the hosted API's project token).
func WithToken(t string) Option { return func(s *Stream) { s.token = t } }

// WithHeader adds a header to every request (workerkit dev routes by "X-Worker: <name>").
func WithHeader(k, v string) Option { return func(s *Stream) { s.header.Set(k, v) } }

// WithHTTPClient replaces http.DefaultClient. Give it no overall Timeout: long polls and SSE are long.
func WithHTTPClient(h *http.Client) Option { return func(s *Stream) { s.hc = h } }

// Open returns a handle for the stream at url. It makes no request.
func Open(url string, opts ...Option) *Stream {
	s := &Stream{url: url, header: http.Header{}, hc: http.DefaultClient}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Meta is what the stream headers report.
type Meta struct {
	NextOffset string
	UpToDate   bool
	Closed     bool
	Cursor     string
}

func metaOf(r *http.Response) Meta {
	h := r.Header
	return Meta{h.Get("Stream-Next-Offset"), h.Get("Stream-Up-To-Date") == "true", h.Get("Stream-Closed") == "true", h.Get("Stream-Cursor")}
}

func (s *Stream) do(ctx context.Context, method string, query url.Values, body []byte, h map[string]string) (*http.Response, error) {
	u := s.url
	if len(query) > 0 {
		u += map[bool]string{true: "&", false: "?"}[strings.Contains(u, "?")] + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range s.header {
		req.Header[k] = v
	}
	if s.token != "" {
		req.Header.Set("Authorization", "Bearer "+s.token)
	}
	for k, v := range h {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	res, err := s.hc.Do(req)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func fail(res *http.Response) error {
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return &HTTPError{res.StatusCode, string(b)}
}

// CreateOpts: ContentType defaults to the stream's configured type; TTL is in seconds.
type CreateOpts struct {
	ContentType string
	TTL         int
}

// Create makes the stream (idempotent: created is false if it already existed).
func (s *Stream) Create(ctx context.Context, o CreateOpts) (m Meta, created bool, err error) {
	h := map[string]string{"Content-Type": o.ContentType}
	if o.TTL > 0 {
		h["Stream-TTL"] = strconv.Itoa(o.TTL)
	}
	res, err := s.do(ctx, http.MethodPut, nil, nil, h)
	if err != nil {
		return m, false, err
	}
	if res.StatusCode != 200 && res.StatusCode != 201 {
		return m, false, fail(res)
	}
	res.Body.Close()
	return metaOf(res), res.StatusCode == 201, nil
}

// Producer makes appends idempotent: a repeat of (ID, Epoch, Seq) is reported as Duplicate, not appended.
type Producer struct {
	ID         string
	Epoch, Seq int
}

// AppendOpts: Seq orders writers (Stream-Seq), Close ends the stream with this append.
type AppendOpts struct {
	ContentType string
	Seq         string
	Producer    *Producer
	Close       bool
}

// AppendResult is Meta plus whether the producer's append was a repeat.
type AppendResult struct {
	Meta
	Duplicate bool
}

// Append writes body to the stream.
func (s *Stream) Append(ctx context.Context, body []byte, o AppendOpts) (AppendResult, error) {
	h := map[string]string{"Content-Type": o.ContentType, "Stream-Seq": o.Seq}
	if o.Close {
		h["Stream-Closed"] = "true"
	}
	if p := o.Producer; p != nil {
		h["Producer-Id"], h["Producer-Epoch"], h["Producer-Seq"] = p.ID, strconv.Itoa(p.Epoch), strconv.Itoa(p.Seq)
	}
	res, err := s.do(ctx, http.MethodPost, nil, body, h)
	if err != nil {
		return AppendResult{}, err
	}
	if res.StatusCode != 200 && res.StatusCode != 204 {
		return AppendResult{}, fail(res)
	}
	res.Body.Close()
	return AppendResult{metaOf(res), o.Producer != nil && res.StatusCode == 204 && !o.Close}, nil
}

// AppendJSON marshals v (an array appends one record per element) and appends it as application/json.
func (s *Stream) AppendJSON(ctx context.Context, v any, o AppendOpts) (AppendResult, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return AppendResult{}, err
	}
	if o.ContentType == "" {
		o.ContentType = "application/json"
	}
	return s.Append(ctx, b, o)
}

// Head returns the stream's tail offset and state without reading.
func (s *Stream) Head(ctx context.Context) (Meta, error) {
	res, err := s.do(ctx, http.MethodHead, nil, nil, nil)
	if err != nil {
		return Meta{}, err
	}
	if res.StatusCode != 200 {
		return Meta{}, fail(res)
	}
	res.Body.Close()
	return metaOf(res), nil
}

// Delete removes the stream.
func (s *Stream) Delete(ctx context.Context) error {
	res, err := s.do(ctx, http.MethodDelete, nil, nil, nil)
	if err != nil {
		return err
	}
	if res.StatusCode != 204 {
		return fail(res)
	}
	res.Body.Close()
	return nil
}

// Page is one read. Data is the raw body; for a JSON stream Items holds its records.
type Page struct {
	Meta
	ContentType string
	Data        []byte
	Items       []json.RawMessage
}

// ReadOpts: Live is "" (catch up and return), "long-poll" (wait for data). Cursor is the Meta.Cursor of the last page.
type ReadOpts struct {
	Live   string
	Cursor string
}

// Read returns the records after offset from ("-1" is the start, "now" the tail). A long poll that
// times out returns an empty page with UpToDate set.
func (s *Stream) Read(ctx context.Context, from string, o ReadOpts) (*Page, error) {
	q := url.Values{"offset": {from}}
	if o.Live != "" {
		q.Set("live", o.Live)
	}
	if o.Cursor != "" {
		q.Set("cursor", o.Cursor)
	}
	res, err := s.do(ctx, http.MethodGet, q, nil, nil)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 && res.StatusCode != 204 {
		return nil, fail(res)
	}
	defer res.Body.Close()
	p := &Page{Meta: metaOf(res), ContentType: res.Header.Get("Content-Type")}
	if res.StatusCode == 204 {
		return p, nil
	}
	if p.Data, err = io.ReadAll(res.Body); err != nil {
		return nil, err
	}
	if strings.HasPrefix(strings.ToLower(p.ContentType), "application/json") {
		if err := json.Unmarshal(p.Data, &p.Items); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Record is one item handed to Tail: Data is the record's bytes (its JSON text for a JSON stream);
// NextOffset is where to resume after it.
type Record struct {
	Data       []byte
	NextOffset string
}

// Tail long-polls from `from` ("now" for new records only) and calls fn for each record, until ctx is
// done (returns nil), the stream closes (nil), it is deleted (nil), or fn returns an error. Network
// errors back off 250 ms doubling to 10 s.
func (s *Stream) Tail(ctx context.Context, from string, fn func(Record) error) error {
	off, cursor, backoff := from, "", 250*time.Millisecond
	for ctx.Err() == nil {
		p, err := s.Read(ctx, off, ReadOpts{Live: "long-poll", Cursor: cursor})
		if err != nil {
			var he *HTTPError
			if ctx.Err() != nil || (errors.As(err, &he) && he.Status == 404) {
				return nil
			}
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return nil
			}
			backoff = min(backoff*2, 10*time.Second)
			continue
		}
		backoff = 250 * time.Millisecond
		if p.Cursor != "" {
			cursor = p.Cursor
		}
		recs := [][]byte{}
		if p.Items != nil {
			for _, it := range p.Items {
				recs = append(recs, it)
			}
		} else if len(p.Data) > 0 {
			recs = append(recs, p.Data)
		}
		for _, r := range recs {
			if err := fn(Record{r, p.NextOffset}); err != nil {
				return err
			}
		}
		off = p.NextOffset
		if p.Closed {
			return nil
		}
	}
	return nil
}

// Control is an SSE control event: the offset to resume from and the stream's state.
type Control struct {
	StreamNextOffset string `json:"streamNextOffset"`
	StreamCursor     string `json:"streamCursor"`
	UpToDate         bool   `json:"upToDate"`
	StreamClosed     bool   `json:"streamClosed"`
}

// SSEEvent is a "data" event (Data: a JSON array's text for JSON streams, the bytes otherwise) or a
// "control" event (Control set).
type SSEEvent struct {
	Type    string
	Data    []byte
	Control *Control
}

// SSE reads the stream as server-sent events from offset `from`, calling fn per event, until the server
// ends the response (about a minute on workerkit; resume from the last Control.StreamNextOffset),
// the stream closes, ctx is done or fn errors. A cut connection is returned as an error.
func (s *Stream) SSE(ctx context.Context, from string, fn func(SSEEvent) error) error {
	res, err := s.do(ctx, http.MethodGet, url.Values{"offset": {from}, "live": {"sse"}}, nil, map[string]string{"Accept": "text/event-stream"})
	if err != nil {
		return err
	}
	if res.StatusCode != 200 {
		return fail(res)
	}
	defer res.Body.Close()
	b64 := strings.EqualFold(res.Header.Get("Stream-Sse-Data-Encoding"), "base64")
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	var typ string
	var data []string
	flush := func() error {
		defer func() { typ, data = "", nil }()
		if typ == "" && len(data) == 0 {
			return nil
		}
		d := strings.Join(data, "\n")
		switch typ {
		case "control":
			var c Control
			if err := json.Unmarshal([]byte(d), &c); err != nil {
				return err
			}
			return fn(SSEEvent{Type: "control", Control: &c})
		case "data":
			b := []byte(d)
			if b64 {
				if b, err = base64.StdEncoding.DecodeString(d); err != nil {
					return err
				}
			}
			return fn(SSEEvent{Type: "data", Data: b})
		}
		return nil
	}
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "":
			if err := flush(); err != nil {
				return err
			}
		case strings.HasPrefix(line, "event:"):
			typ = strings.TrimSpace(line[6:])
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(line[5:], " "))
		}
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}
