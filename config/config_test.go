package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParse(t *testing.T) {
	m, err := ParseTOML(`
name = "w" # comment
main = "src/index.js"
compatibility_flags = ["nodejs_compat", 'x']
[vars]
A = "a # not a comment"
N = 3
[[kv_namespaces]]
binding = "KV"
id = "abc"
[[kv_namespaces]]
binding = "K2"
`)
	if err != nil {
		t.Fatal(err)
	}
	c, err := fromMap(m)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "w" || c.Vars["A"] != "a # not a comment" || c.Vars["N"] != "3" || len(c.KV) != 2 || c.KV[0].ID != "abc" || c.KV[1].ID != "K2" || len(c.CompatFlags) != 2 {
		t.Fatalf("%+v", c)
	}
}

func TestBindingKinds(t *testing.T) {
	m, err := ParseTOML(`
name = "w"
main = "i.js"
[[vectorize]]
binding = "V"
index_name = "x"
[images]
binding = "IMG"
[[mtls_certificates]]
binding = "CERT"
certificate_id = "1"
[[worker_loaders]]
binding = "LOADER"
[unsafe_eval]
binding = "EVAL"
`)
	if err != nil {
		t.Fatal(err)
	}
	c, err := fromMap(m)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, u := range c.Unsupported {
		got[u.Binding] = u.Kind
	}
	if got["V"] != "Vectorize" || got["IMG"] != "Images" || got["CERT"] != "mTLS certificates" || len(c.WorkerLoaders) != 1 || c.UnsafeEval[0] != "EVAL" {
		t.Fatalf("%+v %v", c, got)
	}
}

func TestMultiLineTOML(t *testing.T) {
	m, err := ParseTOML(`
name = "w"
main = "src/index.ts"
compatibility_date = 2025-02-01
compatibility_flags = [
  "nodejs_compat",   # comment inside an array
  "global_navigator",
]

[triggers]
crons = [
  "*/5 * * * *",
  "0 9 * * MON-FRI",
]

[[migrations]]
tag = "v1"
new_sqlite_classes = [
  "Counter",
  "Room",
]

[[queues.consumers]]
queue = "jobs"
max_batch_size = 10
max_retries = 0

[[ratelimits]]
name = "RL"
namespace_id = "1"
simple = { limit = 3, period = 60 }

[assets]
directory = "./public"
binding = "ASSETS"

[vars]
LONG = """
multi
line"""
`)
	if err != nil {
		t.Fatal(err)
	}
	c, err := fromMap(m)
	if err != nil {
		t.Fatal(err)
	}
	if c.CompatDate != "2025-02-01" || len(c.CompatFlags) != 2 || len(c.Crons) != 2 || len(c.QueueConsumers) != 1 || c.QueueConsumers[0].MaxRetries != 0 || c.QueueConsumers[0].MaxBatchSize != 10 ||
		len(c.RateLimits) != 1 || c.RateLimits[0].Limit != 3 || c.Assets == nil || c.Vars["LONG"] != "multi\nline" {
		t.Fatalf("%+v", c)
	}
}

// What `npm create cloudflare` writes: comments, trailing commas, a $schema key.
func TestWranglerJSONC(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "wrangler.jsonc")
	os.WriteFile(p, []byte(`/**
 * For more details on how to configure Wrangler, refer to:
 * https://developers.cloudflare.com/workers/wrangler/configuration/
 */
{
	"$schema": "node_modules/wrangler/config-schema.json",
	"name": "my-worker", // the name
	"main": "src/index.ts",
	"compatibility_date": "2025-06-01",
	"compatibility_flags": ["nodejs_compat"],
	"observability": { "enabled": true, },
	"kv_namespaces": [
		{ "binding": "KV", "id": "abc", },
	],
	"vars": { "URL": "https://example.com/a//b", "N": 3 },
	"triggers": { "crons": ["0 * * * *",], },
	/* "d1_databases": [{ "binding": "DB" }], */
}
`), 0o600)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "my-worker" || len(c.KV) != 1 || c.KV[0].ID != "abc" || c.Vars["URL"] != "https://example.com/a//b" || c.Vars["N"] != "3" || len(c.Crons) != 1 || len(c.D1) != 0 {
		t.Fatalf("%+v", c)
	}
}
