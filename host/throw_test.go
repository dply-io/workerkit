package host

import (
	"io"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// A worker that throws must answer 500 as itself, not be read as a wrong pod and killed.
// WORKERD_BIN=/path/to/workerd go test ./host -run Throw
func TestAThrowingWorkerStaysUp(t *testing.T) {
	bin := os.Getenv("WORKERD_BIN")
	if bin == "" {
		t.Skip("WORKERD_BIN not set")
	}
	h := New(&Process{Bin: bin}, t.TempDir(), "127.0.0.1:0", ".x", time.Hour)
	src := `export default { fetch(r) { if (new URL(r.url).pathname === "/boom") throw new Error("boom"); return new Response("ok") } }`
	if err := h.Deploy("t1", "thrower", []byte("name='thrower'\nmain='i.js'\n"), "wrangler.toml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, string) {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "thrower.x"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(b)
	}
	addr := func() string { w := h.workers["thrower"]; w.mu.Lock(); defer w.mu.Unlock(); return w.addr }
	if c, b := get("/"); c != 200 || b != "ok" {
		t.Fatalf("before: %d %q", c, b)
	}
	before := addr()
	if c, b := get("/boom"); c != 500 || b == "worker unavailable" {
		t.Errorf("throw: %d %q", c, b)
	}
	if a := addr(); a != before {
		t.Errorf("after a throw the worker was dropped: addr %q -> %q", before, a)
	}
}
