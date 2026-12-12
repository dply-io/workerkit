// Package meter is a generic usage hook for binding services. A host wraps a binding handler
// with Wrap; the sink gets one Event per call (who, which binding, how big, how it ended), and
// a handler that knows more than the wire shows (rows read, messages sent) adds it with Add.
// There is no billing here: what the events mean is the embedder's business.
package meter

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Event is one binding call.
type Event struct {
	Tenant, Binding, Method, Path string
	Status                        int
	In, Out                       int64            // request and response body bytes
	Counts                        map[string]int64 // set by the handler through Add
}

type ctxKey struct{}

type span struct {
	mu     sync.Mutex
	counts map[string]int64
}

// Add records n of key against the call being served; a no-op when the handler is not wrapped.
func Add(r *http.Request, key string, n int64) {
	s, _ := r.Context().Value(ctxKey{}).(*span)
	if s == nil || n == 0 {
		return
	}
	s.mu.Lock()
	if s.counts == nil {
		s.counts = map[string]int64{}
	}
	s.counts[key] += n
	s.mu.Unlock()
}

type recorder struct {
	http.ResponseWriter
	status int
	out    int64
}

func (w *recorder) WriteHeader(c int) {
	if w.status == 0 {
		w.status = c
	}
	w.ResponseWriter.WriteHeader(c)
}

func (w *recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	n, err := w.ResponseWriter.Write(b)
	w.out += int64(n)
	return n, err
}

func (w *recorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type counter struct {
	io.ReadCloser
	n int64
}

func (c *counter) Read(b []byte) (int, error) {
	n, err := c.ReadCloser.Read(b)
	c.n += int64(n)
	return n, err
}

// Wrap reports every call h serves to sink. resolve maps the bearer token to the tenant (calls
// it cannot resolve are not reported: the handler refuses them anyway). sink runs on the
// request's goroutine after the response, so it must be cheap.
func Wrap(binding string, h http.Handler, resolve func(token string) (string, bool), sink func(Event)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenant, ok := resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if !ok {
			h.ServeHTTP(w, r)
			return
		}
		s := &span{}
		rec := &recorder{ResponseWriter: w}
		body := &counter{ReadCloser: r.Body}
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, s))
		r.Body = body
		h.ServeHTTP(rec, r)
		in := body.n // bytes the handler read, not the client's Content-Length claim
		if rec.status == 0 {
			rec.status = 200
		}
		sink(Event{Tenant: tenant, Binding: binding, Method: r.Method, Path: r.URL.Path, Status: rec.status, In: in, Out: rec.out, Counts: s.counts})
	})
}
