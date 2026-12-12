package examples

import "testing"

// Every example is deployable: single ones carry wrangler+script (or assets), multi-worker ones
// carry members named by their wrangler.toml, the entry point last.
func TestAll(t *testing.T) {
	got := map[string]Example{}
	for _, e := range All() {
		got[e.Name] = e
		if len(e.Members) == 0 && (e.Wrangler == "" || (e.Script == "" && len(e.Assets) == 0)) {
			t.Errorf("%s: incomplete", e.Name)
		}
		for _, m := range e.Members {
			if m.Name == "" || m.Wrangler == "" || m.Script == "" {
				t.Errorf("%s member %q: incomplete", e.Name, m.Name)
			}
		}
		if e.Description == "" {
			t.Errorf("%s: no description", e.Name)
		}
	}
	if a := got["assets-site"]; a.Assets["/_headers"] == "" || a.Assets["/docs/index.html"] == "" {
		t.Errorf("assets-site assets: %v", len(a.Assets))
	}
	for name, entry := range map[string]string{"services": "svc-front", "dispatch": "dispatch-platform", "tail": "tail-producer", "multi-worker": "mw-api"} {
		m := got[name].Members
		if len(m) < 2 || m[len(m)-1].Name != entry {
			t.Errorf("%s: members %v, want %s last", name, m, entry)
		}
	}
}
