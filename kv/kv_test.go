package kv

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func req(t *testing.T, h http.Handler, method, path, body string, hdr ...string) (int, string, http.Header) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer tok")
	r.Header.Set("X-Namespace", "n1")
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	b, _ := io.ReadAll(w.Result().Body)
	return w.Code, string(b), w.Result().Header
}

// TestHandler runs against Memory; the Valkey store runs the same checks in valkey_test.go.
func TestHandler(t *testing.T) {
	h := Handler{Store: NewMemory(), Resolve: func(tok string) (string, bool) { return "t1", tok == "tok" }}
	runSuite(t, h)
}

func runSuite(t *testing.T, h http.Handler) {
	if c, _, _ := req(t, h, "GET", "/a", ""); c != 404 {
		t.Fatalf("missing key: %d", c)
	}
	if c, _, _ := req(t, h, "PUT", "/a?urlencoded=true", "v1", "CF-KV-Metadata", `{"x":1}`); c != 200 {
		t.Fatal(c)
	}
	c, b, hd := req(t, h, "GET", "/a?urlencoded=true", "")
	if c != 200 || b != "v1" || hd.Get("CF-KV-Metadata") != `{"x":1}` {
		t.Fatalf("%d %q %v", c, b, hd)
	}
	for _, k := range []string{"p/2", "p/1", "q/1", "p/3"} {
		req(t, h, "PUT", "/"+strings.ReplaceAll(k, "/", "%2F")+"?urlencoded=true", k)
	}
	_, b, _ = req(t, h, "GET", "/?prefix=p%2F&key_count_limit=2", "")
	if !strings.Contains(b, `"p/1"`) || !strings.Contains(b, `"p/2"`) || strings.Contains(b, "p/3") || !strings.Contains(b, `"list_complete":false`) || !strings.Contains(b, `"cursor":"p/2"`) {
		t.Fatalf("page 1: %s", b)
	}
	_, b, _ = req(t, h, "GET", "/?prefix=p%2F&cursor=p%2F2", "")
	if !strings.Contains(b, `"p/3"`) || !strings.Contains(b, `"list_complete":true`) {
		t.Fatalf("page 2: %s", b)
	}
	_, b, _ = req(t, h, "POST", "/bulk/get", `{"keys":["a","nope"],"type":"text"}`)
	if !strings.Contains(b, `"a":"v1"`) || !strings.Contains(b, `"nope":null`) {
		t.Fatalf("bulk: %s", b)
	}
	req(t, h, "DELETE", "/a?urlencoded=true", "")
	if c, _, _ := req(t, h, "GET", "/a", ""); c != 404 {
		t.Fatal("delete")
	}
	if c, _, _ := req(t, h, "PUT", "/e?expiration_ttl=5", "x"); c != 400 {
		t.Fatalf("ttl floor: %d", c)
	}
	// another tenant's token never sees these keys
	other := Handler{Store: h.(Handler).Store, Resolve: func(string) (string, bool) { return "t2", true }}
	if c, _, _ := req(t, other, "GET", "/q%2F1?urlencoded=true", ""); c != 404 {
		t.Fatalf("cross-tenant read: %d", c)
	}
	if c, _, _ := req(t, Handler{Store: h.(Handler).Store, Resolve: func(string) (string, bool) { return "", false }}, "GET", "/a", ""); c != 401 {
		t.Fatal("no auth")
	}
}
