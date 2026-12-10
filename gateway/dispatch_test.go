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
func TestDispatchNamespaces(t *testing.T) {
	bin := os.Getenv("WORKERD_BIN")
	if bin == "" {
		t.Skip("WORKERD_BIN not set")
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	h := host.New(&host.Process{Bin: bin}, t.TempDir(), l.Addr().String(), ".x", time.Hour)
	go http.Serve(l, FromEnv(h))
	cfg := func(name, extra string) []byte { return []byte("name='" + name + "'\nmain='i.js'\n" + extra) }
	customer := func(who string) string {
		return `import { WorkerEntrypoint } from "cloudflare:workers";
export default class extends WorkerEntrypoint { fetch(r) { return new Response("` + who + ` " + new URL(r.url).pathname) } add(a, b) { return a + b } }`
	}
	platform := `export default { async fetch(req) {
  const [, name, op] = new URL(req.url).pathname.split("/");
  try {
    const w = (globalThis.env ?? arguments[1]).D.get(name);
    if (op === "add") return new Response(String(await w.add(40, 2)));
    return await w.fetch("http://x/hello");
  } catch (e) { return new Response(e.message, { status: 404 }) }
} }`
	platform = strings.ReplaceAll(platform, "(globalThis.env ?? arguments[1])", "env")
	platform = strings.Replace(platform, "async fetch(req)", "async fetch(req, env)", 1)
	deploy := func(tenant, name, extra, src string) {
		if err := h.Deploy(tenant, name, cfg(name, extra), "wrangler.toml", []byte(src)); err != nil {
			t.Fatal(err)
		}
	}
	deploy("t1", "customers--acme", "", customer("acme"))
	deploy("t2", "customers--evil", "", customer("evil"))
	deploy("t1", "platform", "[[dispatch_namespaces]]\nbinding='D'\nnamespace='customers'\n", platform)
	get := func(path string) (int, string) {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "platform.x"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(b)
	}
	if c, b := get("/acme/fetch"); c != 200 || b != "acme /hello" {
		t.Errorf("fetch: %d %q", c, b)
	}
	if c, b := get("/acme/add"); c != 200 || b != "42" {
		t.Errorf("rpc: %d %q", c, b)
	}
	if c, b := get("/nobody/fetch"); c != 404 || b != "Worker not found." {
		t.Errorf("missing worker: %d %q", c, b)
	}
	if c, b := get("/evil/fetch"); c != 404 || strings.Contains(b, "evil") && !strings.Contains(b, "not found") {
		t.Errorf("another tenant's customers--evil was reachable: %d %q", c, b)
	}
	if c, _ := get("/a--b/fetch"); c == 200 {
		t.Errorf("a name with -- escaped the namespace: %d", c)
	}
}
