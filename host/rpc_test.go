package host

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type rpcDriver struct{ got chan string }

func (d rpcDriver) Start(w *Worker, gw Gateway) (string, error) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		d.got <- string(b)
		rw.Header().Set("X-Dply-Pod", gw.Nonce)
		io.WriteString(rw, `{"result":null}`)
	}))
	return strings.TrimPrefix(srv.URL, "http://"), nil
}
func (rpcDriver) Stop(*Worker) {}

// The entrypoint and props of a services binding are its config: a caller that forges them in
// the /__rpc body (or in a header, through a dispatch binding) gets the configured ones.
func TestServiceRPCUsesBindingConfigNotBody(t *testing.T) {
	d := rpcDriver{make(chan string, 4)}
	h := New(d, t.TempDir(), "gw", ".x", time.Hour)
	h.tokens["tok"] = "t"
	if err := h.Deploy("t", "back", []byte("name='back'\nmain='i.js'\n"), "wrangler.toml", []byte("x")); err != nil {
		t.Fatal(err)
	}
	call := func(hdr map[string]string, handler http.Handler) map[string]any {
		r := httptest.NewRequest("POST", "/__rpc", strings.NewReader(`{"entrypoint":"Admin","props":{"role":"root"},"method":"m","args":[1]}`))
		r.Header.Set("Authorization", "Bearer tok")
		r.Header.Set("X-Service-Target", "back")
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		handler.ServeHTTP(httptest.NewRecorder(), r)
		var got map[string]any
		json.Unmarshal([]byte(<-d.got), &got)
		return got
	}
	cfg := base64.StdEncoding.EncodeToString([]byte(`{"entrypoint":"Named","props":{"name":"ok"}}`))
	got := call(map[string]string{"X-Service-Cfg": cfg}, h.ServiceHandler())
	if got["entrypoint"] != "Named" || got["props"].(map[string]any)["name"] != "ok" || got["method"] != "m" {
		t.Fatalf("forged body won: %v", got)
	}
	// a binding with no entrypoint or props: the body's are dropped too
	noCfg := base64.StdEncoding.EncodeToString([]byte(`{"entrypoint":"","props":null}`))
	if got = call(map[string]string{"X-Service-Cfg": noCfg}, h.ServiceHandler()); got["entrypoint"] != "" || got["props"] != nil {
		t.Fatalf("forged body won: %v", got)
	}
	// a dispatch binding has no config; a header the caller adds is ignored
	r := httptest.NewRequest("POST", "/__rpc", strings.NewReader(`{"entrypoint":"Admin","props":{"x":1},"method":"m","args":[]}`))
	r.Header.Set("Authorization", "Bearer tok")
	r.Header.Set("X-Dispatch-Name", "back")
	r.Header.Set("X-Namespace", "ns")
	r.Header.Set("X-Service-Cfg", cfg)
	if err := h.Deploy("t", "ns--back", []byte("name='ns--back'\nmain='i.js'\n"), "wrangler.toml", []byte("x")); err != nil {
		t.Fatal(err)
	}
	h.DispatchHandler().ServeHTTP(httptest.NewRecorder(), r)
	var dg map[string]any
	json.Unmarshal([]byte(<-d.got), &dg)
	if dg["entrypoint"] != "" || dg["props"] != nil {
		t.Fatalf("dispatch caller forged config: %v", dg)
	}
}
