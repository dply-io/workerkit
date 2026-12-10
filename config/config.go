// Package config reads a wrangler configuration (wrangler.toml or wrangler.json).
package config

import (
	"encoding/json"
	"fmt"
	"github.com/BurntSushi/toml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Config is the part of a wrangler config the host understands.
type Config struct {
	Name           string
	Main           string
	CompatDate     string
	CompatFlags    []string
	Vars           map[string]string // string and number vars; secrets are added by the host
	KV             []KV
	R2             []R2
	D1             []D1
	QueueProducers []QueueProducer
	QueueConsumers []QueueConsumer
	Crons          []string
	Services       []Service
	RateLimits     []RateLimit
	Workflows      []Workflow
	AI             string // [ai] binding
	Browser        string // [browser] binding
	Analytics      []Analytics
	Unsupported    []Unsupported
	SecretsStore   []StoreSecret
	Dispatch       []Dispatch
	TailConsumers  []string // worker names that receive this worker's tail events
	WorkerLoaders  []string
	UnsafeEval     []string
	SendEmail      []SendEmail
	Assets         *Assets
	Hyperdrive     []Hyperdrive
	VersionBinding string // [version_metadata] binding
	DO             []DO   // one per class; Bindings name the env bindings of it
}

// QueueProducer is one [[queues.producers]] entry.
type QueueProducer struct{ Binding, Queue string }

// QueueConsumer is one [[queues.consumers]] entry; MaxRetries is -1 when unset.
type QueueConsumer struct {
	Queue, DeadLetterQueue                                string
	MaxBatchSize, MaxBatchTimeout, MaxRetries, RetryDelay int
}

// Assets is the [assets] table. Directory is only read by tools that upload (the CLI); the
// host serves what was uploaded.
type Assets struct {
	Directory, Binding, NotFound, HTML string // NotFound: none, 404-page, single-page-application; HTML: auto-trailing-slash (default), force-trailing-slash, drop-trailing-slash, none
	RunWorkerFirst                     bool
}

// Dispatch is one [[dispatch_namespaces]] entry: env.Binding.get(name) reaches the tenant's
// worker named "<namespace>--<name>".
type Dispatch struct{ Binding, Namespace string }

// StoreSecret is one [[secrets_store_secrets]] entry: env.Binding.get() returns the secret.
type StoreSecret struct{ Binding, Store, Name string }

// Unsupported is a binding of a product dply base does not have (Vectorize, Images, ...). The
// config still deploys; using the binding throws a clear error.
type Unsupported struct{ Kind, Binding string }

// unsupportedKeys maps wrangler keys to the product named in the error.
var unsupportedKeys = map[string]string{
	"vectorize": "Vectorize", "images": "Images", "media": "Media Transformations", "stream": "Stream", "pipelines": "Pipelines",
	"ai_search": "AI Search", "ai_search_namespaces": "AI Search", "mtls_certificates": "mTLS certificates", "vpc_services": "VPC services",
	"blobs": "legacy blobs", "containers": "Containers", "sandbox": "Sandbox",
}

// bindingsOf returns the binding names of a key that is a table or an array of tables.
func bindingsOf(v any) []string {
	var out []string
	if m, ok := v.(map[string]any); ok {
		v = []any{m}
	}
	for _, e := range asList(v) {
		if b, _ := e["binding"].(string); b != "" {
			out = append(out, b)
		}
	}
	return out
}

// Analytics is one [[analytics_engine_datasets]] entry.
type Analytics struct{ Binding, Dataset string }

// SendEmail is one [[send_email]] entry; empty lists mean "not restricted by this binding".
type SendEmail struct {
	Name, Destination        string
	AllowedDest, AllowedFrom []string
}

// Workflow is one [[workflows]] entry: a WorkflowEntrypoint class exported by this worker.
type Workflow struct{ Name, Binding, Class string }

// RateLimit is one [[ratelimits]] entry (or an unsafe binding of type ratelimit).
type RateLimit struct {
	Name, Namespace string
	Limit, Period   int
}

// Hyperdrive is one [[hyperdrive]] entry. Local is localConnectionString (a postgres:// or
// mysql:// URL), used when the host has no connection string set for the binding.
type Hyperdrive struct{ Binding, ID, Local string }

// Service is one [[services]] entry: a binding to another worker of the same tenant.
type Service struct {
	Binding, Service, Entrypoint string
	Props                        map[string]any
}

// DO is one Durable Object class: the env bindings that point at it and whether it is
// SQLite-backed (listed in a migration's new_sqlite_classes).
type DO struct {
	Class    string
	Bindings []string
	SQL      bool
}

// D1 is one [[d1_databases]] entry; ID is database_id, else database_name, else the binding.
type D1 struct{ Binding, ID string }

// R2 is one [[r2_buckets]] entry; Bucket is the bucket name.
type R2 struct{ Binding, Bucket string }

// KV is one [[kv_namespaces]] entry.
type KV struct{ Binding, ID string }

// Load reads path; .json and .jsonc are JSON (comments and trailing commas allowed), anything else TOML.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	switch filepath.Ext(path) {
	case ".json", ".jsonc":
		err = json.Unmarshal(StripJSONC(b), &raw)
	default:
		raw, err = ParseTOML(string(b))
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return fromMap(raw)
}

// ParseTOML parses a TOML document into the same generic shape JSON gives (numbers are
// float64, dates are strings), so one reader serves both formats.
func ParseTOML(src string) (map[string]any, error) {
	var m map[string]any
	if _, err := toml.Decode(src, &m); err != nil {
		return nil, err
	}
	return normalize(m).(map[string]any), nil
}

func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = normalize(e)
		}
		return x
	case []map[string]any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normalize(e)
		}
		return out
	case []any:
		for i, e := range x {
			x[i] = normalize(e)
		}
		return x
	case int64:
		return float64(x)
	case time.Time: // an unquoted date such as compatibility_date = 2025-01-01
		if x.Hour() == 0 && x.Minute() == 0 && x.Second() == 0 {
			return x.Format("2006-01-02")
		}
		return x.Format(time.RFC3339)
	}
	return v
}

// StripJSONC removes // and /* */ comments and trailing commas, leaving strings alone, so
// wrangler.jsonc (what `create cloudflare` writes) parses as JSON.
func StripJSONC(b []byte) []byte {
	var out []byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(b) && b[j] != '"' {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(b) {
				j = len(b) - 1
			}
			out = append(out, b[i:j+1]...)
			i = j
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			out = append(out, '\n')
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			i += 2
			for i+1 < len(b) && !(b[i] == '*' && b[i+1] == '/') {
				i++
			}
			i++
		case c == '}' || c == ']':
			k := len(out) - 1
			for k >= 0 && (out[k] == ' ' || out[k] == '\n' || out[k] == '\t' || out[k] == '\r') {
				k--
			}
			if k >= 0 && out[k] == ',' { // a trailing comma
				out = append(out[:k], out[k+1:]...)
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

func fromMap(m map[string]any) (*Config, error) {
	c := &Config{Vars: map[string]string{}}
	c.Name, _ = m["name"].(string)
	c.Main, _ = m["main"].(string)
	c.CompatDate, _ = m["compatibility_date"].(string)
	if fl, ok := m["compatibility_flags"].([]any); ok {
		for _, f := range fl {
			if s, ok := f.(string); ok {
				c.CompatFlags = append(c.CompatFlags, s)
			}
		}
	}
	if v, ok := m["vars"].(map[string]any); ok {
		for k, x := range v {
			switch x := x.(type) {
			case string:
				c.Vars[k] = x
			case float64, int64, bool:
				c.Vars[k] = fmt.Sprint(x)
			}
		}
	}
	if l, ok := m["kv_namespaces"].([]any); ok {
		for _, e := range l {
			em, _ := e.(map[string]any)
			b, _ := em["binding"].(string)
			id, _ := em["id"].(string)
			if b == "" {
				return nil, fmt.Errorf("kv_namespaces entry without binding")
			}
			if id == "" {
				id = b
			}
			c.KV = append(c.KV, KV{b, id})
		}
	}
	if l, ok := m["r2_buckets"].([]any); ok {
		for _, e := range l {
			em, _ := e.(map[string]any)
			b, _ := em["binding"].(string)
			bn, _ := em["bucket_name"].(string)
			if b == "" || bn == "" {
				return nil, fmt.Errorf("r2_buckets entry needs binding and bucket_name")
			}
			c.R2 = append(c.R2, R2{b, bn})
		}
	}
	if l, ok := m["d1_databases"].([]any); ok {
		for _, e := range l {
			em, _ := e.(map[string]any)
			b, _ := em["binding"].(string)
			id, _ := em["database_id"].(string)
			if id == "" {
				id, _ = em["database_name"].(string)
			}
			if b == "" {
				return nil, fmt.Errorf("d1_databases entry without binding")
			}
			if id == "" {
				id = b
			}
			c.D1 = append(c.D1, D1{b, id})
		}
	}
	if qm, ok := m["queues"].(map[string]any); ok {
		for _, e := range asList(qm["producers"]) {
			b, _ := e["binding"].(string)
			q, _ := e["queue"].(string)
			if b == "" || q == "" {
				return nil, fmt.Errorf("queues.producers entry needs binding and queue")
			}
			c.QueueProducers = append(c.QueueProducers, QueueProducer{b, q})
		}
		for _, e := range asList(qm["consumers"]) {
			q, _ := e["queue"].(string)
			if q == "" {
				return nil, fmt.Errorf("queues.consumers entry needs queue")
			}
			qc := QueueConsumer{Queue: q, MaxRetries: -1}
			qc.DeadLetterQueue, _ = e["dead_letter_queue"].(string)
			if f, ok := e["max_batch_size"].(float64); ok {
				qc.MaxBatchSize = int(f)
			}
			if f, ok := e["max_batch_timeout"].(float64); ok {
				qc.MaxBatchTimeout = int(f)
			}
			if f, ok := e["max_retries"].(float64); ok {
				qc.MaxRetries = int(f)
			}
			if f, ok := e["retry_delay"].(float64); ok {
				qc.RetryDelay = int(f)
			}
			c.QueueConsumers = append(c.QueueConsumers, qc)
		}
	}
	if tm, ok := m["triggers"].(map[string]any); ok {
		c.Crons = asStrings(tm["crons"])
	}
	if vm, ok := m["version_metadata"].(map[string]any); ok {
		c.VersionBinding, _ = vm["binding"].(string)
	}
	for _, e := range asList(m["services"]) {
		b, _ := e["binding"].(string)
		sv, _ := e["service"].(string)
		if b == "" || sv == "" {
			return nil, fmt.Errorf("services entry needs binding and service")
		}
		sc := Service{Binding: b, Service: sv}
		sc.Entrypoint, _ = e["entrypoint"].(string)
		sc.Props, _ = e["props"].(map[string]any)
		c.Services = append(c.Services, sc)
	}
	for _, e := range asList(m["hyperdrive"]) {
		b, _ := e["binding"].(string)
		if b == "" {
			return nil, fmt.Errorf("hyperdrive entry without binding")
		}
		h := Hyperdrive{Binding: b}
		h.ID, _ = e["id"].(string)
		h.Local, _ = e["localConnectionString"].(string)
		c.Hyperdrive = append(c.Hyperdrive, h)
	}
	for _, e := range asList(m["workflows"]) {
		n, _ := e["name"].(string)
		b, _ := e["binding"].(string)
		cl, _ := e["class_name"].(string)
		if sn, _ := e["script_name"].(string); sn != "" {
			return nil, fmt.Errorf("workflow %s: script_name (a workflow class from another worker) is not supported yet", n)
		}
		if n == "" || b == "" || cl == "" {
			return nil, fmt.Errorf("workflows entry needs name, binding and class_name")
		}
		c.Workflows = append(c.Workflows, Workflow{n, b, cl})
	}
	for _, e := range asList(m["send_email"]) {
		n, _ := e["name"].(string)
		if n == "" {
			return nil, fmt.Errorf("send_email entry without name")
		}
		se := SendEmail{Name: n, AllowedDest: asStrings(e["allowed_destination_addresses"]), AllowedFrom: asStrings(e["allowed_sender_addresses"])}
		se.Destination, _ = e["destination_address"].(string)
		c.SendEmail = append(c.SendEmail, se)
	}
	for _, e := range asList(m["dispatch_namespaces"]) {
		b, _ := e["binding"].(string)
		n, _ := e["namespace"].(string)
		if b == "" || !regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`).MatchString(n) || strings.Contains(n, "--") {
			return nil, fmt.Errorf("dispatch_namespaces entry needs a binding and a namespace of a-z, 0-9 and single dashes")
		}
		c.Dispatch = append(c.Dispatch, Dispatch{b, n})
	}
	for _, e := range asList(m["secrets_store_secrets"]) {
		b, _ := e["binding"].(string)
		st, _ := e["store_id"].(string)
		n, _ := e["secret_name"].(string)
		if b == "" || st == "" || n == "" {
			return nil, fmt.Errorf("secrets_store_secrets entry needs binding, store_id and secret_name")
		}
		c.SecretsStore = append(c.SecretsStore, StoreSecret{b, st, n})
	}
	for _, e := range asList(m["tail_consumers"]) {
		if sv, _ := e["service"].(string); sv != "" {
			c.TailConsumers = append(c.TailConsumers, sv)
		}
	}
	keys := make([]string, 0, len(unsupportedKeys))
	for k := range unsupportedKeys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, b := range bindingsOf(m[k]) {
			c.Unsupported = append(c.Unsupported, Unsupported{unsupportedKeys[k], b})
		}
	}
	c.WorkerLoaders = bindingsOf(m["worker_loaders"])
	c.UnsafeEval = bindingsOf(m["unsafe_eval"])
	for _, e := range asList(m["analytics_engine_datasets"]) {
		b, _ := e["binding"].(string)
		d, _ := e["dataset"].(string)
		if d == "" {
			d = b
		}
		if b == "" || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`).MatchString(d) {
			return nil, fmt.Errorf("analytics_engine_datasets entry needs a binding and a dataset name of letters, digits and _")
		}
		c.Analytics = append(c.Analytics, Analytics{b, d})
	}
	if bm, ok := m["browser"].(map[string]any); ok {
		c.Browser, _ = bm["binding"].(string)
	}
	if am, ok := m["ai"].(map[string]any); ok {
		c.AI, _ = am["binding"].(string)
	}
	rl := asList(m["ratelimits"])
	if u, ok := m["unsafe"].(map[string]any); ok {
		for _, e := range asList(u["bindings"]) {
			if t, _ := e["type"].(string); t == "ratelimit" {
				rl = append(rl, e)
			}
		}
	}
	for _, e := range rl {
		n, _ := e["name"].(string)
		ns, _ := e["namespace_id"].(string)
		simple, _ := e["simple"].(map[string]any)
		lim, _ := simple["limit"].(float64)
		per, _ := simple["period"].(float64)
		if n == "" || lim < 1 || per < 1 || per > 3600 {
			return nil, fmt.Errorf("ratelimits entry %q needs name and simple = { limit >= 1, period 1..3600 }", n)
		}
		if ns == "" {
			ns = n
		}
		c.RateLimits = append(c.RateLimits, RateLimit{n, ns, int(lim), int(per)})
	}
	sqlClasses := map[string]bool{}
	for _, mg := range asList(m["migrations"]) {
		for _, n := range asStrings(mg["new_sqlite_classes"]) {
			sqlClasses[n] = true
		}
	}
	if dm, ok := m["durable_objects"].(map[string]any); ok {
		idx := map[string]int{}
		for _, e := range asList(dm["bindings"]) {
			name, _ := e["name"].(string)
			class, _ := e["class_name"].(string)
			if script, _ := e["script_name"].(string); script != "" {
				return nil, fmt.Errorf("durable object %s: script_name (a class from another worker) is not supported yet", name)
			}
			if name == "" || class == "" {
				return nil, fmt.Errorf("durable_objects.bindings entry needs name and class_name")
			}
			i, seen := idx[class]
			if !seen {
				i = len(c.DO)
				idx[class] = i
				c.DO = append(c.DO, DO{Class: class, SQL: sqlClasses[class]})
			}
			c.DO[i].Bindings = append(c.DO[i].Bindings, name)
		}
	}
	if am, ok := m["assets"].(map[string]any); ok {
		a := &Assets{}
		a.Directory, _ = am["directory"].(string)
		a.Binding, _ = am["binding"].(string)
		a.NotFound, _ = am["not_found_handling"].(string)
		a.HTML, _ = am["html_handling"].(string)
		a.RunWorkerFirst, _ = am["run_worker_first"].(bool)
		if rw, ok := am["run_worker_first"].([]any); ok && len(rw) > 0 {
			a.RunWorkerFirst = true // ponytail: route patterns collapse to "always"
		}
		switch a.NotFound {
		case "", "none", "404-page", "single-page-application":
		default:
			return nil, fmt.Errorf("assets.not_found_handling %q is not one of none, 404-page, single-page-application", a.NotFound)
		}
		switch a.HTML {
		case "", "auto-trailing-slash", "force-trailing-slash", "drop-trailing-slash", "none":
		default:
			return nil, fmt.Errorf("assets.html_handling %q is not valid", a.HTML)
		}
		c.Assets = a
	}
	if c.Name == "" || (c.Main == "" && c.Assets == nil) {
		return nil, fmt.Errorf("name and main are required (main may be left out when [assets] is set)")
	}
	if c.CompatDate == "" {
		c.CompatDate = "2025-01-01"
	}
	return c, nil
}

func asList(v any) []map[string]any {
	var out []map[string]any
	l, _ := v.([]any)
	for _, e := range l {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func asStrings(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, e := range l {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
