package host

import (
	"github.com/dply-io/workerkit/config"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type nopDriver struct{}

func (nopDriver) Start(*Worker, Gateway) (string, error) { return "127.0.0.1:1", nil }
func (nopDriver) Stop(*Worker)                           {}

const toml = "name='w'\nmain='i.js'\n"

// snapshot returns every file under dir with its bytes.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

func TestRejectedDeployTouchesNothing(t *testing.T) {
	root := t.TempDir()
	h := New(nopDriver{}, root, "gw", ".x", time.Hour)
	if err := h.Deploy("a", "w", []byte(toml), "wrangler.toml", []byte("export default {}// A")); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	if err := h.Deploy("b", "w", []byte(toml+"[vars]\nX='1'\n"), "wrangler.toml", []byte("EVIL")); err == nil {
		t.Fatal("cross-tenant deploy accepted")
	}
	if after := snapshot(t, root); len(after) != len(before) || after["w/worker.js"] != before["w/worker.js"] || after["w/wrangler.toml"] != before["w/wrangler.toml"] || after["w/owner"] != "a" {
		t.Fatalf("files changed:\nbefore %v\nafter  %v", before, after)
	}
	// an invalid config from the owner is rejected without touching the live files either
	if err := h.Deploy("a", "w", []byte("not toml ["), "wrangler.toml", []byte("BROKEN")); err == nil {
		t.Fatal("bad config accepted")
	}
	if after := snapshot(t, root); after["w/worker.js"] != before["w/worker.js"] {
		t.Fatal("failed deploy changed the live worker")
	}
	ents, _ := os.ReadDir(root)
	if len(ents) != 1 {
		t.Fatalf("leftover temp dirs: %v", ents)
	}
	// the owner can redeploy
	if err := h.Deploy("a", "w", []byte(toml), "wrangler.toml", []byte("v2")); err != nil || snapshot(t, root)["w/worker.js"] != "v2" {
		t.Fatalf("owner redeploy: %v", err)
	}
}

func TestOwnershipSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	h := New(nopDriver{}, root, "gw", ".x", time.Hour)
	if err := h.Deploy("a", "w", []byte(toml), "wrangler.toml", []byte("A")); err != nil {
		t.Fatal(err)
	}
	h2 := New(nopDriver{}, root, "gw", ".x", time.Hour) // restart
	if err := h2.Deploy("b", "w", []byte(toml), "wrangler.toml", []byte("EVIL")); err == nil {
		t.Fatal("name claimed after restart")
	}
	if b, _ := os.ReadFile(filepath.Join(root, "w", "worker.js")); string(b) != "A" {
		t.Fatalf("worker.js is %q", b)
	}
	if err := h2.Deploy("a", "w", []byte(toml), "wrangler.toml", []byte("A2")); err != nil {
		t.Fatalf("owner after restart: %v", err)
	}
	if h2.workers["w"] == nil {
		t.Fatal("worker not loaded")
	}
}

type countDriver struct{ starts chan string }

func (d countDriver) Start(w *Worker, _ Gateway) (string, error) {
	d.starts <- w.Name
	return "127.0.0.1:1", nil
}
func (countDriver) Stop(*Worker) {}

func TestAlarmWakesSleepingWorker(t *testing.T) {
	root := t.TempDir()
	d := countDriver{make(chan string, 4)}
	h := New(d, root, "gw", ".x", time.Hour)
	do := toml + "[[durable_objects.bindings]]\nname='C'\nclass_name='C'\n"
	if err := h.Deploy("a", "w", []byte(do), "wrangler.toml", []byte("x")); err != nil {
		t.Fatal(err)
	}
	set := func(tenant string, body string) int {
		r := httptest.NewRequest("POST", "/set", strings.NewReader(body))
		r.Header.Set("X-Worker-Name", "w")
		r.Header.Set("Authorization", "Bearer "+tenant)
		rw := httptest.NewRecorder()
		h.AlarmsHandler().ServeHTTP(rw, r)
		return rw.Code
	}
	h.tokens["tokA"], h.tokens["tokB"] = "a", "b"
	if c := set("tokB", `{"id":"o1","time":1}`); c != 401 {
		t.Fatalf("other tenant set an alarm: %d", c)
	}
	due := time.Now().Add(time.Minute).UnixMilli()
	if c := set("tokA", `{"id":"o1","time":`+strconv.FormatInt(due, 10)+`}`); c != 200 {
		t.Fatal(c)
	}
	h.wakeDue(time.Now()) // not due yet
	select {
	case <-d.starts:
		t.Fatal("woken early")
	case <-time.After(100 * time.Millisecond):
	}
	// the record is on disk, so a restarted host still knows it
	h2 := New(d, root, "gw", ".x", time.Hour)
	h2.wakeDue(time.Now().Add(2 * time.Minute))
	select {
	case n := <-d.starts:
		if n != "w" {
			t.Fatal(n)
		}
	case <-time.After(time.Second):
		t.Fatal("alarm did not wake the worker")
	}
}

func TestHyperdriveStringIsNotASecretBinding(t *testing.T) {
	root := t.TempDir()
	key, _ := LoadOrCreateKey(root)
	s, _ := NewSecrets(root, key)
	if err := s.PutHyperdrive("w", "DB", "postgres://u:p@h/db"); err != nil {
		t.Fatal(err)
	}
	if names, _ := s.Names("w"); len(names) != 0 {
		t.Fatalf("listing shows %v", names)
	}
	if err := s.Put("w", "__hd_DB", "x"); err == nil {
		t.Fatal("public API can write reserved names")
	}
	if s.All("w")["__hd_DB"] != "postgres://u:p@h/db" {
		t.Fatal("not stored")
	}
}

func TestSaaSIgnoresLocalConnectionString(t *testing.T) {
	cfg, _ := config.Load(writeTemp(t, "name='w'\nmain='i.js'\n[[hyperdrive]]\nbinding='DB'\nlocalConnectionString='postgres://u:p@127.0.0.1:6379/x'\n"))
	w := &Worker{Cfg: cfg}
	secrets := map[string]string{}
	saas := &Process{}
	conns, guard := saas.hyperdrive(w, secrets)
	if conns["DB"] != "" || guard == nil {
		t.Fatalf("SaaS used localConnectionString or has no guard: %q %v", conns["DB"], guard)
	}
	secrets["__hd_DB"] = "postgres://u:p@db.example.com/app"
	if conns, _ := saas.hyperdrive(w, secrets); conns["DB"] != secrets["__hd_DB"] {
		t.Fatal("the stored secret is not used")
	}
	dev := &Process{DevMode: true}
	if conns, guard := dev.hyperdrive(w, map[string]string{}); conns["DB"] == "" || guard != nil {
		t.Fatalf("dev mode: %q %v", conns["DB"], guard)
	}
}

func writeTemp(t *testing.T, s string) string {
	p := filepath.Join(t.TempDir(), "wrangler.toml")
	os.WriteFile(p, []byte(s), 0o600)
	return p
}

func TestSecretsStore(t *testing.T) {
	root := t.TempDir()
	key, _ := LoadOrCreateKey(root)
	sec, _ := NewSecrets(root, key)
	h := New(nopDriver{}, root, "gw", ".x", time.Hour)
	h.Secrets = sec
	h.tokens["tokA"], h.tokens["tokB"] = "orgA", "orgB"
	if err := h.PutStoreSecret("orgA", "prod", "stripe", "sk-live-123"); err != nil {
		t.Fatal(err)
	}
	get := func(tok, store, name string) (int, string) {
		r := httptest.NewRequest("GET", "/get", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		r.Header.Set("X-Store", store)
		r.Header.Set("X-Secret-Name", name)
		w := httptest.NewRecorder()
		h.SecretsStoreHandler().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	if c, b := get("tokA", "prod", "stripe"); c != 200 || b != "sk-live-123" {
		t.Fatalf("own secret: %d %q", c, b)
	}
	if c, _ := get("tokB", "prod", "stripe"); c != 404 {
		t.Fatalf("another org read it: %d", c)
	}
	if c, _ := get("tokA", "other", "stripe"); c != 404 {
		t.Fatalf("another store: %d", c)
	}
	if c, _ := get("nope", "prod", "stripe"); c != 401 {
		t.Fatalf("no token: %d", c)
	}
	if names, _ := h.StoreSecretNames("orgA", "prod"); len(names) != 1 || names[0] != "stripe" {
		t.Fatalf("names: %v", names)
	}
	// the value is not in the secrets file in clear text
	b, _ := os.ReadFile(sec.path(storeKey("orgA", "prod")))
	if strings.Contains(string(b), "sk-live") {
		t.Fatal("stored in clear text")
	}
	h.DeleteStoreSecret("orgA", "prod", "stripe")
	if c, _ := get("tokA", "prod", "stripe"); c != 404 {
		t.Fatalf("deleted secret still served: %d", c)
	}
}

// nonceDriver starts an HTTP server per worker that answers with the nonce (or without it, or with a
// wrong one), like a pod whose address may later belong to someone else.
type nonceDriver struct {
	mode    string // "good", "none", "wrong"
	stopped int
	srv     *httptest.Server
}

func (d *nonceDriver) Start(w *Worker, gw Gateway) (string, error) {
	d.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch d.mode {
		case "good":
			rw.Header().Set("X-Dply-Pod", gw.Nonce)
		case "wrong":
			rw.Header().Set("X-Dply-Pod", "someone-else")
		}
		io.WriteString(rw, "hello")
	}))
	return strings.TrimPrefix(d.srv.URL, "http://"), nil
}
func (d *nonceDriver) Stop(*Worker) { d.stopped++; d.srv.Close() }

func TestNonceMismatchDropsTheAddress(t *testing.T) {
	for _, mode := range []string{"none", "wrong"} {
		d := &nonceDriver{mode: mode}
		h := New(d, t.TempDir(), "gw", ".x", time.Hour)
		if err := h.Deploy("a", "w", []byte(toml), "wrangler.toml", []byte("x")); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = "w.x"
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, r)
		if rw.Code != 502 || strings.Contains(rw.Body.String(), "hello") {
			t.Fatalf("%s: a response from the wrong pod was passed on: %d %q", mode, rw.Code, rw.Body)
		}
		if h.Running("w") || d.stopped != 1 {
			t.Fatalf("%s: the address was kept (running=%v, stops=%d)", mode, h.Running("w"), d.stopped)
		}
	}
	d := &nonceDriver{mode: "good"}
	h := New(d, t.TempDir(), "gw", ".x", time.Hour)
	h.Deploy("a", "w", []byte(toml), "wrangler.toml", []byte("x"))
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "w.x"
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != 200 || rw.Body.String() != "hello" || rw.Header().Get("X-Dply-Pod") != "" {
		t.Fatalf("the right pod: %d %q hdr=%q", rw.Code, rw.Body, rw.Header().Get("X-Dply-Pod"))
	}
	// a connection error drops the address too
	d.srv.Close()
	rw = httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if rw.Code != 502 || h.Running("w") {
		t.Fatalf("a dead address was kept: %d running=%v", rw.Code, h.Running("w"))
	}
}

func TestDeployJSONC(t *testing.T) {
	h := New(nopDriver{}, t.TempDir(), "gw", ".x", time.Hour)
	jsonc := "{\n  // a C3 config\n  \"name\": \"w\",\n  \"main\": \"src/index.ts\", /* ts is bundled before deploy */\n  \"kv_namespaces\": [{ \"binding\": \"KV\", \"id\": \"x\", },],\n}\n"
	if err := h.Deploy("a", "w", []byte(jsonc), "wrangler.jsonc", []byte("x")); err != nil {
		t.Fatal(err)
	}
	// a restarted host loads it back
	h2 := New(nopDriver{}, h.Root, "gw", ".x", time.Hour)
	if w := h2.workers["w"]; w == nil || len(w.Cfg.KV) != 1 {
		t.Fatalf("not reloaded: %+v", w)
	}
}

// An org's secrets store lives under a Secrets key (storeKey). A worker may not be deployed
// under that name, or its env (all secrets of that key) would be the store's values.
func TestWorkerCannotTakeASecretsStoreName(t *testing.T) {
	root := t.TempDir()
	key, _ := LoadOrCreateKey(root)
	sec, _ := NewSecrets(root, key)
	h := New(nopDriver{}, root, "gw", ".x", time.Hour)
	h.Secrets = sec
	if err := h.PutStoreSecret("1", "prod", "stripe", "sk-live-123"); err != nil {
		t.Fatal(err)
	}
	if err := h.Deploy("2", storeKey("1", "prod"), []byte(toml), "", []byte("x")); err == nil {
		t.Fatal("a worker named after another org's secrets store was accepted")
	}
	if err := h.Deploy("2", "store-front", []byte(toml), "", []byte("x")); err != nil {
		t.Fatalf("an ordinary store- name must still work: %v", err)
	}
}

// slowDriver is a "worker" that answers (with the nonce the host expects) after a delay.
type slowDriver struct{ delay time.Duration }

func (d slowDriver) Start(_ *Worker, gw Gateway) (string, error) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		time.Sleep(d.delay)
		rw.Header().Set("X-Dply-Pod", gw.Nonce)
		io.WriteString(rw, "ok")
	}))
	return strings.TrimPrefix(srv.URL, "http://"), nil
}
func (slowDriver) Stop(*Worker) {}

func TestWallLimit(t *testing.T) {
	h := New(slowDriver{300 * time.Millisecond}, t.TempDir(), "gw", ".localhost", time.Hour)
	if err := h.Deploy("local", "w", []byte(toml), "wrangler.toml", []byte("x")); err != nil {
		t.Fatal(err)
	}
	get := func() int {
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, httptest.NewRequest("GET", "http://w.localhost/", nil))
		return rw.Code
	}
	if c := get(); c != 200 {
		t.Fatalf("no limit: %d", c)
	}
	h.Wall = 50 * time.Millisecond
	if c := get(); c != http.StatusGatewayTimeout {
		t.Fatalf("over the wall limit: %d, want 504", c)
	}
	if !h.Running("w") { // a slow request is not a dead worker
		t.Fatal("worker dropped after a wall timeout")
	}
}

// A precompiled .wasm module is stored next to the script, rendered as a wasm module and shipped with the
// worker's files; a name that could leave the worker's directory is refused.
func TestDeployWasmModule(t *testing.T) {
	root := t.TempDir()
	h := New(nopDriver{}, root, "gw", ".x", time.Hour)
	mod := []byte("\x00asm\x01\x00\x00\x00")
	if err := h.DeployModules("a", "w", []byte(toml), "wrangler.toml", []byte("export default {}"), nil, map[string][]byte{"../go.wasm": mod}); err == nil {
		t.Fatal("path in module name accepted")
	}
	if err := h.DeployModules("a", "w", []byte(toml), "wrangler.toml", []byte("export default {}"), nil, map[string][]byte{"go.wasm": mod}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "w", "go.wasm")); string(b) != string(mod) {
		t.Fatalf("module not stored: %q", b)
	}
	cfg, files, err := (&Process{}).Prepare(h.workers["w"], Gateway{}, "127.0.0.1:1", "")
	if err != nil || !strings.Contains(cfg, `(name = "go.wasm", wasm = embed "go.wasm")`) || string(files["go.wasm"]) != string(mod) {
		t.Fatalf("%v\n%s\n%v", err, cfg, files)
	}
}
