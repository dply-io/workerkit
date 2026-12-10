package host

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func assetsFixture(t *testing.T, extra string) (*Host, countDriver) {
	d := countDriver{make(chan string, 8)}
	h := New(d, t.TempDir(), "gw", ".x", time.Hour)
	cfg := "name='site'\nmain='i.js'\n[assets]\ndirectory='public'\nbinding='ASSETS'\n" + extra
	files := map[string][]byte{
		"/index.html":      []byte("<h1>home</h1>"),
		"/about.html":      []byte("about"),
		"/docs/index.html": []byte("docs"),
		"/404.html":        []byte("custom 404"),
		"/app.css":         []byte("body{}"),
		"/_headers":        []byte("/app.css\n  X-Test: yes\n/docs/*\n  X-Docs: 1\n"),
		"/_redirects":      []byte("/old /about 301\n/blog/* /news/:splat 302\n"),
	}
	if err := h.DeployAssets("a", "site", []byte(cfg), "wrangler.toml", []byte("x"), files); err != nil {
		t.Fatal(err)
	}
	return h, d
}

func get(h *Host, path string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Host = "site.x"
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAssetsServedWithoutWaking(t *testing.T) {
	h, d := assetsFixture(t, "")
	for _, c := range []struct {
		path   string
		code   int
		body   string
		header string // "Name: value" expected
		loc    string
	}{
		{"/", 200, "<h1>home</h1>", "", ""},
		{"/about", 200, "about", "", ""},
		{"/about.html", 200, "about", "", ""},
		{"/docs", 307, "", "", "/docs/"},
		{"/docs/", 200, "docs", "X-Docs: 1", ""},
		{"/app.css", 200, "body{}", "X-Test: yes", ""},
		{"/old", 301, "", "", "/about"},
		{"/blog/2026/post", 302, "", "", "/news/2026/post"},
	} {
		w := get(h, c.path)
		if w.Code != c.code || (c.body != "" && w.Body.String() != c.body) || (c.loc != "" && w.Header().Get("Location") != c.loc) {
			t.Errorf("%s: %d %q loc=%q", c.path, w.Code, w.Body.String(), w.Header().Get("Location"))
		}
		if k, v, ok := strings.Cut(c.header, ": "); ok && w.Header().Get(k) != v {
			t.Errorf("%s: header %s = %q", c.path, k, w.Header().Get(k))
		}
	}
	if ct := get(h, "/app.css").Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("content type %q", ct)
	}
	first := get(h, "/app.css")
	if w := get(h, "/app.css", "If-None-Match", first.Header().Get("ETag")); w.Code != 304 {
		t.Errorf("etag revalidation: %d", w.Code)
	}
	select {
	case n := <-d.starts:
		t.Fatalf("worker %s was woken by an asset request", n)
	default:
	}
	// a miss goes to the worker (the fake driver sees the wake)
	get(h, "/api/hello")
	select {
	case <-d.starts:
	case <-time.After(time.Second):
		t.Fatal("a request with no file did not reach the worker")
	}
}

func TestAssetsNotFoundHandling(t *testing.T) {
	h, _ := assetsFixture(t, "not_found_handling='single-page-application'\n")
	if w := get(h, "/some/route", "Sec-Fetch-Mode", "navigate"); w.Code != 200 || w.Body.String() != "<h1>home</h1>" {
		t.Errorf("spa: %d %q", w.Code, w.Body)
	}
	h, d := assetsFixture(t, "not_found_handling='404-page'\n")
	if w := get(h, "/nope"); w.Code != 404 || w.Body.String() != "custom 404" {
		t.Errorf("404 page: %d %q", w.Code, w.Body)
	}
	select {
	case <-d.starts:
		t.Error("404-page mode woke the worker")
	default:
	}
}

func TestAssetsUploadIsSandboxed(t *testing.T) {
	d := countDriver{make(chan string, 1)}
	h := New(d, t.TempDir(), "gw", ".x", time.Hour)
	for _, bad := range []string{"../escape", "/a/../../escape", "/x\x00y"} {
		if err := h.DeployAssets("a", "w", []byte("name='w'\nmain='i.js'\n[assets]\ndirectory='p'\n"), "wrangler.toml", []byte("x"), map[string][]byte{bad: []byte("x")}); err == nil {
			t.Errorf("asset path %q accepted", bad)
		}
	}
	if err := h.DeployAssets("a", "w2", []byte("name='w'\nmain='i.js'\n"), "wrangler.toml", []byte("x"), map[string][]byte{"/a": nil}); err == nil {
		t.Error("assets accepted for a config without [assets]")
	}
}

func TestAssetsOnlyWorker(t *testing.T) {
	d := countDriver{make(chan string, 1)}
	h := New(d, t.TempDir(), "gw", ".x", time.Hour)
	if err := h.DeployAssets("a", "site", []byte("name='site'\n[assets]\ndirectory='p'\n"), "wrangler.toml", nil, map[string][]byte{"/index.html": []byte("hi")}); err != nil {
		t.Fatal(err)
	}
	if w := get(h, "/"); w.Body.String() != "hi" {
		t.Errorf("%q", w.Body)
	}
	if w := get(h, "/missing"); w.Code != 404 {
		t.Errorf("missing: %d", w.Code)
	}
	select {
	case <-d.starts:
		t.Error("assets-only worker was started")
	default:
	}
}
