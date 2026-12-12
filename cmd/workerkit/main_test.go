package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dply-io/workerkit/host"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveTarget(t *testing.T) {
	d := t.TempDir()
	write(t, d+"/one/wrangler.toml", "")
	write(t, d+"/two/wrangler.jsonc", "")
	write(t, d+"/skip/readme", "")
	write(t, d+"/solo/wrangler.json", "")
	write(t, d+"/empty/x", "")
	got, err := resolveTarget(d)
	if err != nil || !reflect.DeepEqual(got, []string{d + "/one/wrangler.toml", d + "/solo/wrangler.json", d + "/two/wrangler.jsonc"}) {
		t.Fatalf("folder of projects: %v %v", got, err)
	}
	if got, _ := resolveTarget(d + "/two"); !reflect.DeepEqual(got, []string{d + "/two/wrangler.jsonc"}) {
		t.Fatalf("project dir: %v", got)
	}
	if got, _ := resolveTarget(d + "/one/wrangler.toml"); !reflect.DeepEqual(got, []string{d + "/one/wrangler.toml"}) {
		t.Fatalf("file: %v", got)
	}
	if _, err := resolveTarget(d + "/empty"); err == nil {
		t.Fatal("empty folder accepted")
	}
	if _, err := resolveTarget(d + "/nope"); err == nil {
		t.Fatal("missing path accepted")
	}
}

func TestPositional(t *testing.T) {
	for args, want := range map[string]int{"app": 0, "--state x app": 2, "app --state x": 0, "--state x": -1, "": -1} {
		if got := positional(strings.Fields(args)); got != want {
			t.Errorf("%q: %d, want %d", args, got, want)
		}
	}
}

type nopDriver struct{}

func (nopDriver) Start(*host.Worker, host.Gateway) (string, error) { return "127.0.0.1:1", nil }
func (nopDriver) Stop(*host.Worker)                                {}

func TestAdmin(t *testing.T) {
	h := host.New(nopDriver{}, t.TempDir(), "gw", ".localhost", time.Hour)
	if err := h.Deploy("local", "a", []byte("name='a'\nmain='i.js'\n"), "wrangler.toml", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.Root, "a", "worker.log"), []byte("hello log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(adminHandler(h, &status{Version: "t"}, "secret"))
	defer srv.Close()
	get := func(path, token string) (int, string) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if c, _ := get("/ready", ""); c != 200 {
		t.Fatalf("/ready: %d", c)
	}
	for _, p := range []string{"/status", "/apps", "/apps/a/logs"} {
		if c, _ := get(p, ""); c != 401 {
			t.Errorf("%s without token: %d", p, c)
		}
		if c, _ := get(p, "wrong"); c != 401 {
			t.Errorf("%s wrong token: %d", p, c)
		}
	}
	if c, b := get("/status", "secret"); c != 200 || !strings.Contains(b, `"apps": 1`) {
		t.Fatalf("status: %d %s", c, b)
	}
	if c, b := get("/apps", "secret"); c != 200 || !strings.Contains(b, `"name": "a"`) {
		t.Fatalf("apps: %d %s", c, b)
	}
	if c, b := get("/apps/a/logs", "secret"); c != 200 || b != "hello log\n" {
		t.Fatalf("logs: %d %q", c, b)
	}
	if c, _ := get("/apps/zz/logs", "secret"); c != 404 {
		t.Fatalf("unknown app: %d", c)
	}
}

func TestAdminSocket(t *testing.T) {
	state, _ := os.MkdirTemp("", "wk")
	defer os.RemoveAll(state)
	h := host.New(nopDriver{}, t.TempDir(), "gw", ".localhost", time.Hour)
	if adminAlive(state) {
		t.Fatal("alive before start")
	}
	if err := startAdmin(state, h, &status{}); err != nil {
		t.Fatal(err)
	}
	if !adminAlive(state) {
		t.Fatal("/ready not 200 over the socket")
	}
	for _, f := range []string{"admin.sock", "admin.token"} {
		if st, err := os.Stat(filepath.Join(state, f)); err != nil || st.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: %v %v", f, st, err)
		}
	}
	if _, err := net.Dial("unix", socketPath(state)); err != nil {
		t.Fatal(err)
	}
}

func TestDeployBody(t *testing.T) {
	d := t.TempDir()
	write(t, d+"/wrangler.toml", "name = \"hi\"\nmain = \"dist/index.js\"\ncompatibility_date = \"2025-01-01\"\n[assets]\ndirectory = \"public\"\n")
	write(t, d+"/dist/index.js", "export default {}")
	write(t, d+"/public/a.txt", "A")
	name, body, err := deployBody(d + "/wrangler.toml")
	if err != nil || name != "hi" || body["script"] != "export default {}" || body["assets"].(map[string]string)["/a.txt"] != "QQ==" {
		t.Fatalf("%q %v %v", name, body, err)
	}
	if _, ok := body["wrangler_file"]; ok {
		t.Fatal("toml needs no wrangler_file")
	}
	os.Remove(d + "/dist/index.js")
	if _, _, err := deployBody(d + "/wrangler.toml"); err == nil || !strings.Contains(err.Error(), "bundled") {
		t.Fatalf("missing script should explain bundling: %v", err)
	}

	var got struct{ auth, path, method string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.auth, got.path, got.method = r.Header.Get("Authorization"), r.URL.Path, r.Method
		if r.URL.Path == "/api/workers/bad" {
			http.Error(w, `{"error":"taken"}`, 409)
			return
		}
		io.WriteString(w, `{"name":"hi"}`)
	}))
	defer srv.Close()
	out, err := putWorker(srv.Client(), srv.URL+"/api/", "tok", "hi", map[string]any{"example": "x"})
	if err != nil || out != `{"name":"hi"}` || got.auth != "Bearer tok" || got.path != "/api/workers/hi" || got.method != "PUT" {
		t.Fatalf("%q %v %+v", out, err, got)
	}
	if _, err := putWorker(srv.Client(), srv.URL+"/api", "tok", "bad", nil); err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("409 should surface: %v", err)
	}
}

// dev reloads when the script, the config or an asset changes, and not otherwise.
func TestFingerprint(t *testing.T) {
	d := t.TempDir()
	write(t, d+"/wrangler.toml", "name = \"x\"\nmain = \"i.js\"\n[assets]\ndirectory = \"pub\"\n")
	write(t, d+"/i.js", "a")
	write(t, d+"/pub/p.html", "a")
	f := d + "/wrangler.toml"
	base := fingerprint(f)
	if fingerprint(f) != base {
		t.Fatal("not stable")
	}
	for _, p := range []string{"i.js", "pub/p.html", ".dev.vars", "wrangler.toml"} {
		before := fingerprint(f)
		write(t, d+"/"+p, "a longer body than before\n"+p)
		if fingerprint(f) == before {
			t.Errorf("edit of %s not seen", p)
		}
	}
}

// The deploy body carries the .wasm files next to main, base64 in "modules".
func TestDeployBodyWasm(t *testing.T) {
	d := t.TempDir()
	write(t, d+"/wrangler.toml", "name = \"g\"\nmain = \"dist/worker.js\"\ncompatibility_date = \"2025-01-01\"\n")
	write(t, d+"/dist/worker.js", "export default {}")
	write(t, d+"/dist/go.wasm", "\x00asm")
	_, body, err := deployBody(d + "/wrangler.toml")
	if err != nil || body["modules"].(map[string]string)["go.wasm"] != "AGFzbQ==" {
		t.Fatalf("%v %v", body, err)
	}
}
