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
func TestTailWorkers(t *testing.T) {
	bin := os.Getenv("WORKERD_BIN")
	if bin == "" {
		t.Skip("WORKERD_BIN not set")
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	h := host.New(&host.Process{Bin: bin}, t.TempDir(), l.Addr().String(), ".x", time.Hour)
	go http.Serve(l, FromEnv(h))
	cfg := func(name, extra string) []byte { return []byte("name='" + name + "'\nmain='i.js'\n" + extra) }
	producer := `export default { async fetch(req) { console.log("seen", new URL(req.url).pathname); if (new URL(req.url).pathname === "/boom") throw new Error("kaput"); return new Response("ok") } }`
	consumer := `let got = []; export default { async tail(events) { got.push(...events.map((e) => ({ script: e.scriptName, outcome: e.outcome, logs: e.logs.map((l) => l.message.join(" ")), ex: e.exceptions.map((x) => x.message), status: e.event?.response?.status }))) }, async fetch() { return Response.json(got) } }`
	deploy := func(tenant, name, extra, src string) {
		if err := h.Deploy(tenant, name, cfg(name, extra), "wrangler.toml", []byte(src)); err != nil {
			t.Fatal(err)
		}
	}
	deploy("t1", "producer", "tail_consumers = [{ service = 'consumer' }, { service = 'foreign' }]\n", producer)
	deploy("t1", "consumer", "", consumer)
	deploy("t2", "foreign", "", consumer) // another tenant's worker named as a consumer
	get := func(worker, path string) (int, string) {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = worker + ".x"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(b)
	}
	get("producer", "/hello")
	get("producer", "/boom")
	var body string
	for i := 0; i < 40; i++ {
		_, body = get("consumer", "/")
		if strings.Count(body, `"script"`) >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, want := range []string{`"script":"producer"`, `"outcome":"ok"`, `"outcome":"exception"`, `"seen /hello"`, `"kaput"`, `"status":200`} {
		if !strings.Contains(body, want) {
			t.Errorf("consumer events lack %s: %s", want, body)
		}
	}
	// a worker of another tenant never receives them
	if _, b := get("foreign", "/"); b != "[]" {
		t.Errorf("another tenant received tail events: %s", b)
	}
}
