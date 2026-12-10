package gateway

import (
	"os"

	"github.com/dply-io/workerkit/ai"
	"github.com/dply-io/workerkit/analytics"
	"github.com/dply-io/workerkit/browser"
	"github.com/dply-io/workerkit/cache"
	"github.com/dply-io/workerkit/d1"
	"github.com/dply-io/workerkit/email"
	"github.com/dply-io/workerkit/host"
	"github.com/dply-io/workerkit/kv"
	"github.com/dply-io/workerkit/queues"
	"github.com/dply-io/workerkit/r2"
	"github.com/dply-io/workerkit/ratelimit"
	"github.com/dply-io/workerkit/workflows"
)

// FromEnv builds the gateway from the environment: KV on Valkey (VALKEY_ADDR, VALKEY_PASSWORD)
// or memory, R2 on S3 when R2_S3_ENDPOINT is set (R2_S3_REGION, R2_S3_ACCESS_KEY,
// R2_S3_SECRET_KEY, R2_S3_BUCKET). resolve maps a worker's bearer token to its tenant.
func FromEnv(h *host.Host) Mux {
	resolve := h.Resolve
	var store kv.Store = kv.NewMemory()
	if a := os.Getenv("VALKEY_ADDR"); a != "" {
		store = kv.NewValkey(a, os.Getenv("VALKEY_PASSWORD"))
	}
	m := Mux{"kv": kv.Handler{Store: store, Resolve: resolve}}
	if ep := os.Getenv("R2_S3_ENDPOINT"); ep != "" {
		s3 := &r2.S3{Endpoint: ep, Region: envOr("R2_S3_REGION", "us-east-1"), AccessKey: os.Getenv("R2_S3_ACCESS_KEY"),
			SecretKey: os.Getenv("R2_S3_SECRET_KEY"), Bucket: envOr("R2_S3_BUCKET", "workers-r2")}
		if os.Getenv("R2_S3_MAKE_BUCKET") == "1" { // local stacks only
			s3.MakeBucket()
		}
		m["r2"] = r2.Handler{S3: s3, Resolve: resolve}
	}
	if as := AnalyticsFromEnv(); as != nil {
		m["analytics"] = analytics.Handler{Store: as, Resolve: resolve}
	}
	if d := os.Getenv("D1_SQLD_URL"); d != "" {
		m["d1"] = d1.Handler{Hrana: &d1.Hrana{Data: d, Admin: os.Getenv("D1_SQLD_ADMIN_URL"), Domain: os.Getenv("D1_SQLD_DOMAIN")}, Resolve: resolve}
	}
	var qs queues.Store = queues.NewMemory()
	if a := os.Getenv("VALKEY_ADDR"); a != "" {
		qs = queues.NewValkey(a, os.Getenv("VALKEY_PASSWORD"))
	}
	m["alarms"] = h.AlarmsHandler()
	m["service"] = h.ServiceHandler()
	m["assets"] = h.AssetsHandler()
	m["tail"] = h.TailHandler()
	m["dispatch"] = h.DispatchHandler()
	m["secretsstore"] = h.SecretsStoreHandler()
	var rs ratelimit.Store = ratelimit.NewMemory()
	if a := os.Getenv("VALKEY_ADDR"); a != "" {
		rs = ratelimit.NewValkey(a, os.Getenv("VALKEY_PASSWORD"))
	}
	m["ratelimit"] = ratelimit.Handler{Store: rs, Resolve: resolve}
	var ws workflows.Store = workflows.NewMemory()
	if a := os.Getenv("VALKEY_ADDR"); a != "" {
		ws = workflows.NewValkey(a, os.Getenv("VALKEY_PASSWORD"))
	}
	m["workflow"] = workflows.New(ws, h, resolve)
	var cs cache.Store = cache.NewMemory()
	if a := os.Getenv("VALKEY_ADDR"); a != "" {
		cs = cache.NewValkey(a, os.Getenv("VALKEY_PASSWORD"))
	}
	m["cache"] = cache.Handler{Store: cs, Resolve: resolve}
	if a := ai.FromEnv(resolve); a != nil {
		m["ai"] = a
	}
	if e := email.FromEnv(resolve); e != nil {
		m["email"] = e
	}
	if b := browser.FromEnv(resolve); b != nil {
		m["browser"] = b
	}
	m["queue"] = queues.New(qs, h, resolve)
	return m
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// AnalyticsFromEnv returns the Analytics Engine store, which lives in the same sqld as D1
// (D1_SQLD_URL, D1_SQLD_ADMIN_URL), or nil when sqld is not configured.
func AnalyticsFromEnv() *analytics.Store {
	d := os.Getenv("D1_SQLD_URL")
	if d == "" {
		return nil
	}
	return &analytics.Store{Hrana: &d1.Hrana{Data: d, Admin: os.Getenv("D1_SQLD_ADMIN_URL"), Domain: os.Getenv("D1_SQLD_DOMAIN")}}
}
