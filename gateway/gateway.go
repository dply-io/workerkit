// Package gateway routes the calls workers make to their bindings: workerd injects an
// X-Binding header (kv, r2, ...) and the gateway hands the request to that service.
package gateway

import "net/http"

// Mux maps a binding kind to its service.
type Mux map[string]http.Handler

func (m Mux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h, ok := m[r.Header.Get("X-Binding")]
	if !ok {
		http.Error(w, "unknown binding", http.StatusNotFound)
		return
	}
	h.ServeHTTP(w, r)
}
