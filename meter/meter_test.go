package meter

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWrapReportsOneEventWithCounts(t *testing.T) {
	var got []Event
	h := Wrap("d1", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		Add(r, "rows", 3)
		Add(r, "rows", 4)
		w.WriteHeader(201)
		w.Write([]byte("hello"))
	}), func(tok string) (string, bool) { return "t-" + tok, tok == "good" }, func(e Event) { got = append(got, e) })

	r := httptest.NewRequest("POST", "/query", strings.NewReader("abcd"))
	r.Header.Set("Authorization", "Bearer good")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if len(got) != 1 {
		t.Fatalf("events %v", got)
	}
	e := got[0]
	if e.Tenant != "t-good" || e.Binding != "d1" || e.Status != 201 || e.In != 4 || e.Out != 5 || e.Counts["rows"] != 7 {
		t.Fatalf("event %+v", e)
	}
	r = httptest.NewRequest("POST", "/query", nil) // unknown token: served, not reported
	h.ServeHTTP(httptest.NewRecorder(), r)
	if len(got) != 1 {
		t.Fatal("unresolved call was reported")
	}
}

func TestAddOutsideWrapIsNoop(t *testing.T) { Add(httptest.NewRequest("GET", "/", nil), "x", 1) }

func TestInCountsBytesReadNotContentLength(t *testing.T) {
	var got Event
	h := Wrap("kv", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
	}), func(string) (string, bool) { return "t", true }, func(e Event) { got = e })
	r := httptest.NewRequest("PUT", "/k", strings.NewReader("0123456789"))
	r.ContentLength = -1 // chunked: no length claimed
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got.In != 10 {
		t.Fatalf("In = %d, want 10", got.In)
	}
}
