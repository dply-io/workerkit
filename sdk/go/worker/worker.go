// Package worker runs a Go program as a Cloudflare-style Worker (workerd, GOOS=js GOARCH=wasm, stdlib only).
//
//	func main() {
//		worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
//			n, _, err := env.KV("KV").Get(ctx, "hits")
//			...
//			return worker.Text(200, "hi"), nil
//		})
//	}
//
// The JS side (shim.js next to this file, plus Go's own wasm_exec.js) turns a fetch into a call of the
// handler and hands it the Worker's env. Bindings are JS objects whose methods return promises; Binding.Call
// awaits them on a goroutine, so Go code reads like blocking code. This file holds the types that need no
// JS (and so build and test anywhere); js.go has Serve and the bindings.
package worker

import (
	"encoding/json"
	"net/url"
	"strings"
)

// Header is a set of request or response headers. Names are lower case, as the Fetch API gives them.
type Header map[string][]string

// Get returns the first value of a header, or "".
func (h Header) Get(k string) string {
	if v := h[strings.ToLower(k)]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// Set replaces a header's values.
func (h Header) Set(k, v string) { h[strings.ToLower(k)] = []string{v} }

// Add appends a value to a header.
func (h Header) Add(k, v string) { k = strings.ToLower(k); h[k] = append(h[k], v) }

// Request is the incoming request, its body read in full.
type Request struct {
	Method string
	URL    string // absolute, as the Worker sees it
	Header Header
	Body   []byte
}

// Parse is the request URL parsed (net/url); the zero URL if it does not parse.
func (r *Request) Parse() *url.URL { u, _ := url.Parse(r.URL); return orEmpty(u) }

func orEmpty(u *url.URL) *url.URL {
	if u == nil {
		return &url.URL{}
	}
	return u
}

// Query is the value of a query parameter, or "".
func (r *Request) Query(k string) string { return r.Parse().Query().Get(k) }

// Response is what a handler answers with.
type Response struct {
	Status int // 0 means 200
	Header Header
	Body   []byte
}

// Text is a text/plain response.
func Text(status int, s string) *Response {
	return &Response{Status: status, Header: Header{"content-type": {"text/plain; charset=utf-8"}}, Body: []byte(s)}
}

// JSON is an application/json response of v.
func JSON(status int, v any) (*Response, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &Response{Status: status, Header: Header{"content-type": {"application/json"}}, Body: b}, nil
}
