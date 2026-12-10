package workerd

import (
	"strings"
	"testing"

	"github.com/dply-io/workerkit/config"
)

func TestRender(t *testing.T) {
	out := Render(Params{
		Config: &config.Config{CompatDate: "2025-01-01", Vars: map[string]string{"A": "x\"y\nz"}, KV: []config.KV{{Binding: "KV", ID: "ns"}}},
		Script: "worker.js", Listen: "127.0.0.1:1", Gateway: "127.0.0.1:2", Token: "tok",
	})
	for _, want := range []string{`(name = "A", text = "x\"y\nz")`, `kvNamespace = "kv0"`, `value = "Bearer tok"`, `value = "ns"`, `address = "127.0.0.1:1"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
}

func TestRenderDurableObjects(t *testing.T) {
	c := &config.Config{Name: "w", CompatDate: "2025-01-01", Vars: map[string]string{}, DO: []config.DO{{Class: "Counter", Bindings: []string{"C"}, SQL: true}}}
	out := Render(Params{Config: c, Script: "worker.js", Listen: "127.0.0.1:1", Gateway: "g", Token: "t", DataDir: "/data/do", Name: "w"})
	for _, want := range []string{`className = "Counter", uniqueKey = "w-Counter", enableSql = true`, `durableObjectNamespace = "Counter"`, `localDisk = "do-disk"`, `path = "/data/do"`, `embed "dply-wrap.js"`, `X-Worker-Name`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
	if w := WrapperJS([]string{"Counter"}, false); !strings.Contains(w, "export class Counter extends U.Counter") {
		t.Error(w)
	}
}

func TestRenderHyperdrive(t *testing.T) {
	c := &config.Config{Name: "w", CompatDate: "2025-01-01", Vars: map[string]string{}, Hyperdrive: []config.Hyperdrive{{Binding: "DB"}, {Binding: "MY"}, {Binding: "NONE"}}}
	out := Render(Params{Config: c, Script: "worker.js", Listen: "127.0.0.1:1", Gateway: "g", Token: "t", Hyperdrive: map[string]string{
		"DB": "postgres://app.x:pw@x.base.dply.io:5432/app", "MY": "mysql://u:p@127.0.0.1/shop", "NONE": ""},
		Secrets: map[string]string{"__hd_DB": "must-not-appear-as-binding"}})
	for _, want := range []string{
		`hyperdrive = (designator = "hd0", database = "app", user = "app.x", password = "pw", scheme = "postgresql")`,
		`external = (address = "x.base.dply.io:5432", tcp = (tlsOptions = (trustBrowserCas = true), certificateHost = "x.base.dply.io"))`,
		`hyperdrive = (designator = "hd1", database = "shop", user = "u", password = "p", scheme = "mysql")`,
		`external = (address = "127.0.0.1:3306", tcp = ())`, // loopback: no TLS
		`name = "NONE", text = "hyperdrive NONE is not configured`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
	if strings.Contains(out, "__hd_") || strings.Contains(out, "must-not-appear") {
		t.Error("internal hyperdrive secret leaked into bindings")
	}
}

func TestCtxExportsFlagOnlyForOldDates(t *testing.T) {
	for date, want := range map[string]bool{"2025-01-01": true, "2025-11-16": true, "2025-11-17": false, "2026-01-01": false} {
		out := Render(Params{Config: &config.Config{Name: "w", CompatDate: date, Vars: map[string]string{}}, Script: "worker.js", Listen: "127.0.0.1:1", Gateway: "g", Token: "t"})
		if has := strings.Contains(out, "enable_ctx_exports"); has != want {
			t.Errorf("compat date %s: flag present=%v, want %v", date, has, want)
		}
	}
	// the Durable Object wrapper must hand the real state object to the class (extends DurableObject needs it)
	if w := WrapperJS([]string{"C"}, false); strings.Contains(w, "new Proxy(state") || !strings.Contains(w, "return state;") {
		t.Error("wrapper proxies the Durable Object state")
	}
}
