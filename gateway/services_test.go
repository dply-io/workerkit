package gateway

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dply-io/workerkit/host"
)

// WORKERD_BIN=/path/to/workerd go test ./gateway
func TestServiceBindings(t *testing.T) {
	bin := os.Getenv("WORKERD_BIN")
	if bin == "" {
		t.Skip("WORKERD_BIN not set")
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	h := host.New(&host.Process{Bin: bin}, t.TempDir(), l.Addr().String(), ".x", time.Hour)
	go http.Serve(l, FromEnv(h))

	back := `import { WorkerEntrypoint } from "cloudflare:workers";
export default class extends WorkerEntrypoint {
  add(a, b) { return a + b }
  boom() { throw new Error("boom") }
  fetch(req) { return new Response("back:" + new URL(req.url).pathname) }
}
export class Named extends WorkerEntrypoint { who() { return this.ctx.props.name } }`
	front := `export default { async fetch(req, env) {
  const p = new URL(req.url).pathname;
  try {
    if (p === "/add") return new Response(String(await env.B.add(40, 2)));
    if (p === "/fetch") return env.B.fetch("http://b/x");
    if (p === "/named") return new Response(await env.N.who());
    if (p === "/boom") await env.B.boom();
  } catch (e) { return new Response("caught:" + e.message, { status: 500 }) }
  return new Response("nf", { status: 404 });
} }`
	cfg := func(name, extra string) []byte { return []byte("name='" + name + "'\nmain='i.js'\n" + extra) }
	frontCfg := "[[services]]\nbinding='B'\nservice='back'\n[[services]]\nbinding='N'\nservice='back'\nentrypoint='Named'\nprops={name='props-ok'}\n"
	if err := h.Deploy("t1", "back", cfg("back", ""), "wrangler.toml", []byte(back)); err != nil {
		t.Fatal(err)
	}
	if err := h.Deploy("t1", "front", cfg("front", frontCfg), "wrangler.toml", []byte(front)); err != nil {
		t.Fatal(err)
	}
	if err := h.Deploy("t2", "stranger", cfg("stranger", strings.ReplaceAll(frontCfg, "'back'", "'back'")), "wrangler.toml", []byte(front)); err != nil {
		t.Fatal(err)
	}
	get := func(worker, path string) (int, string) {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = worker + ".x"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(b)
	}
	for path, want := range map[string]string{"/add": "42", "/fetch": "back:/x", "/named": "props-ok"} {
		if c, b := get("front", path); c != 200 || b != want {
			t.Errorf("%s: %d %q, want %q", path, c, b, want)
		}
	}
	if c, b := get("front", "/boom"); c != 500 || !strings.Contains(b, "boom") {
		t.Errorf("error across the binding: %d %q", c, b)
	}
	// a worker of another tenant cannot reach "back" through a binding
	if c, b := get("stranger", "/add"); c == 200 || strings.Contains(b, "42") {
		t.Errorf("cross-tenant service call worked: %d %q", c, b)
	}
	if c, _ := get("front", "/__dply/rpc"); c != 404 {
		t.Errorf("internal route is public: %d", c)
	}
}
