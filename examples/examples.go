// Package examples embeds the example workers so a dashboard can deploy one in a click.
package examples

import (
	"embed"
	"encoding/base64"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Not all:* — a Go example's build output (.dist/, a multi-MB wasm) must stay out of the binary.
//
//go:embed * assets-site/public/_headers assets-site/public/_redirects
var files embed.FS

// Example is a worker ready for the host's deploy API: the wrangler.toml, its one bundled script and
// the static files of its [assets] directory (request path -> base64). An example of several workers
// (services, dispatch, tail) has Members instead, deployed under their own names (the wrangler.toml
// files refer to each other by name), the entry point last.
type Example struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Wrangler    string            `json:"wrangler"`
	Script      string            `json:"script"`
	Assets      map[string]string `json:"assets,omitempty"`
	Members     []Example         `json:"members,omitempty"`
}

// entries names, for a multi-worker example, the member a visitor starts at (deployed last).
var entries = map[string]string{"services": "front", "dispatch": "platform", "tail": "producer", "multi-worker": "api", "php-bindings": "bridge"}

var descriptions = map[string]string{
	"kv-counter":       "Counts requests in a KV namespace and greets with a variable.",
	"kv-notes":         "A small notes API on KV: get, put, list and delete.",
	"r2-files":         "Upload, list and download files in an R2 bucket.",
	"d1-users":         "A users table in a D1 database (SQL from a Worker).",
	"actors-chat":      "A chat room as an actor (@workerkit/actors): SQLite history, a live message event, a welcome timer.",
	"actors-workflow":  "An order as a durable workflow (@workerkit/workflows: step, sleep, queue wait) beside a Durable Streams log (@workerkit/streams).",
	"hello-actor":      "The smallest actor (@workerkit/actors): a greeting log in SQLite, called by RPC.",
	"realtime-cursors": "Multiplayer cursors: one actor per room, a WebSocket per visitor, the JS client in the page.",
	"ai-agent":         "An AI agent as an actor: one per key, conversation and notes in SQLite, tool calling through the ai binding.",
	"actors-guide":     "Every sample in the actors docs: state, events, schedules, SQLite, queues, workflows and a Durable Streams log (run by scripts/actors-guide-check.mjs). Set an ACTORS_API_TOKEN secret first: without it every /actors call answers 401.",
	"do-counter":       "Durable Objects with SQLite storage, alarms and WebSockets.",
	"queue-jobs":       "A queue producer and consumer with batches, retries and a dead-letter queue.",
	"cron-ticker":      "A Cron Trigger that runs every minute.",
	"env-secrets":      "Reads variables and secrets from the environment.",
	"do-facets":        "Durable Object facets: one object class hosting several named sub-objects, each with its own SQLite.",
	"send-email":       "Sends mail through the send_email binding (a simple message and a raw MIME one).",
	"workflow-demo":    "A Workflow: durable steps with sleeps and retries, started from a request.",
	"services":         "Two workers: front calls back by fetch and by RPC (service bindings). Deploys svc-back and svc-front.",
	"dispatch":         "A platform worker that runs each customer's own worker by name. Deploys customers--acme, customers--bob and dispatch-platform.",
	"multi-worker":     "Three workers: service bindings (default and named entrypoint with props), a queue one produces and another consumes, and a Workflow. Deploys mw-notify, mw-store and mw-api.",
	"php-bindings":     "A bridge Worker that exposes its bindings over authenticated HTTP, for PHP and Laravel (workers/sdk/php-bindings). Deploys php-back and php-bridge; set a BRIDGE_TOKEN secret first.",
	"loader-sandbox":   "The Worker Loader: loads fixed scripts into their own isolates, one answers, one tries fetch() and is blocked (no network).",
	"tail":             "A producer worker whose every invocation is reported to a consumer's tail() handler. Deploys tail-consumer and tail-producer.",
}

var (
	nameRe   = regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`)
	assetsRe = regexp.MustCompile(`(?m)^directory\s*=\s*"([^"]+)"`)
)

// load reads the worker in dir (wrangler.toml, src/index.js, assets); ok is false when dir has no wrangler.toml.
func load(dir string) (e Example, ok bool) {
	if _, err := files.ReadFile(dir + "/go/main.go"); err == nil {
		return e, false // a Go worker is built (build.sh), not bundled: it deploys with `workerkit deploy <dir>`
	}
	w, err := files.ReadFile(dir + "/wrangler.toml")
	if err != nil {
		return e, false
	}
	e.Wrangler = string(w)
	if m := nameRe.FindSubmatch(w); m != nil {
		e.Name = string(m[1])
	}
	s, _ := files.ReadFile(dir + "/src/index.js")
	e.Script = string(s)
	if m := assetsRe.FindSubmatch(w); m != nil {
		root := path.Join(dir, string(m[1]))
		e.Assets = map[string]string{}
		fs.WalkDir(files, root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				b, _ := files.ReadFile(p)
				e.Assets["/"+strings.TrimPrefix(p, root+"/")] = base64.StdEncoding.EncodeToString(b)
			}
			return nil
		})
	}
	return e, true
}

// All is every example, by name.
func All() []Example {
	dirs, _ := files.ReadDir(".")
	var out []Example
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		e, ok := load(d.Name())
		if ok && (e.Script == "" && len(e.Assets) == 0 || strings.Contains(e.Wrangler, `main = "dist/`)) {
			continue // not deployable from here (the go-kv, rust-* examples need a build, whose wasm is never committed)
		}
		if !ok { // several workers, one per subdirectory; the entry point goes last
			subs, _ := files.ReadDir(d.Name())
			var last []Example
			for _, s := range subs {
				if m, ok := load(d.Name() + "/" + s.Name()); ok && s.IsDir() {
					if s.Name() == entries[d.Name()] {
						last = append(last, m)
					} else {
						e.Members = append(e.Members, m)
					}
				}
			}
			if e.Members = append(e.Members, last...); len(e.Members) == 0 {
				continue
			}
		}
		e.Name = d.Name()
		e.Description = descriptions[d.Name()]
		if first, _, _ := strings.Cut(e.Script, "\n"); e.Description == "" && strings.HasPrefix(first, "//") {
			e.Description = strings.TrimSpace(strings.TrimPrefix(first, "//")) // a new example describes itself on its first line
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Find is the example called name.
func Find(name string) (Example, bool) {
	for _, e := range All() {
		if e.Name == name {
			return e, true
		}
	}
	return Example{}, false
}
