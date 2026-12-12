package examples

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// step is one request to a deployed example and a substring its answer must contain.
type step struct {
	method, path, body, want string
	status                   int // 0 means 200
}

func get(p, want string) step { return step{"GET", p, "", want, 0} }

// live lists, per example, the requests that prove it works; the worker answers at Host <worker>.
var live = map[string][]step{
	"actors-chat":      {get("/", "actors-chat"), {"POST", "/actors/chat/%5B%22live%22%5D/action/say", `{"args":["ann","hi"]}`, `"ok":true`, 0}, {"POST", "/actors/chat/%5B%22live%22%5D/action/history", `{"args":[]}`, `"who":"ann"`, 0}},
	"actors-workflow":  {get("/", "actors-workflow"), {"POST", "/actors/order/%5B%22{run}%22%5D/action/start", `{"args":[{"item":"book"}]}`, `"ok":true`, 0}, get("/wait?ms=1500", "ok"), {"POST", "/actors/order/%5B%22{run}%22%5D/action/status", `{"args":[]}`, `"queue":["approve"]`, 0}, {"POST", "/actors/order/%5B%22{run}%22%5D/queue/approve", `{"body":{"by":"ann"}}`, `"ok":true`, 0}, get("/wait?ms=500", "ok"), {"POST", "/actors/order/%5B%22{run}%22%5D/action/status", `{"args":[]}`, `completed`, 0}, {"POST", "/actors/order/%5B%22{run}%22%5D/action/result", `{"args":[]}`, `"shipped":"book"`, 0}, {"POST", "/actors/log/%5B%22{run}%22%5D/action/create", `{"args":[]}`, `"ok":true`, 0}, {"POST", "/actors/log/%5B%22{run}%22%5D/request/", "hello", "", 204}, get("/actors/log/%5B%22{run}%22%5D/request/?offset=-1", "hello")},
	"ai-chat":          {get("/chat?q=hi", "echo("), get("/embed?q=abc", "[")},
	"analytics-hits":   {get("/page/home?from=ad", "")},
	"assets-site":      {get("/", "<"), get("/about", "<"), get("/api/hello", "from the worker"), get("/from-assets", "about")},
	"browser-shot":     {get("/", "")},
	"cache-api":        {get("/slow?n=1", "")},
	"cron-ticker":      {get("/", "")},
	"d1-users":         {{"POST", "/users", `{"name":"ann"}`, "", 0}, get("/users", "ann")},
	"dispatch":         {get("/acme/index", ""), get("/bob/pricing", "")},
	"do-counter":       {get("/hit/a", "")},
	"do-facets":        {get("/", "")},
	"env-secrets":      {get("/", "")},
	"hello-actor":      {{"POST", "/actors/hello/%5B%22{run}%22%5D/action/greet", `{"args":["ann"]}`, "hello, ann", 0}},
	"realtime-cursors": {get("/", "realtime-cursors"), get("/client.js", "createClient")},
	"ai-agent":         {get("/", "ai-agent"), {"POST", "/actors/agent/%5B%22{run}%22%5D/action/history", `{"args":[]}`, `"ok":true`, 0}},
	"multi-worker":     {get("/", "mw-api"), get("/results", "{")},
	"hyperdrive-pg":    {get("/", "PostgreSQL")},
	"kv-counter":       {get("/", "")},
	"kv-notes":         {{"PUT", "/notes/a1", "hello", "", 0}, get("/notes/a1", "hello")},
	"loader-and-stubs": {get("/", ""), get("/run?x=21", "")},
	"loader-sandbox":   {get("/hello", "hello from a sandbox"), get("/net", "blocked")},
	"queue-jobs":       {{"POST", "/send", `{"n":1}`, "", 0}},
	"r2-files":         {{"PUT", "/f/demo/hello.txt", "hello world", "", 0}, get("/f/demo/hello.txt", "hello world")},
	"ratelimit-api":    {get("/?key=live-test", "")},
	"secrets-store":    {get("/", "prefix")},
	"send-email":       {get("/simple", "")},
	"services":         {get("/fetch", ""), get("/add", ""), get("/greet", "bonjour")},
	"tail":             {get("/hello", "")},
	"workflow-demo":    {get("/start", "id")},
}

// entry is the worker a visitor starts at, when it isn't the example's own name.
var entry = map[string]string{"services": "svc-front", "dispatch": "dispatch-platform", "tail": "tail-producer", "multi-worker": "mw-api"}

// TestLive deploys every example to a running engine the way the dashboard does (PUT /workers/{name}
// with the example's wrangler, script and assets, members under their own names) and requests it.
//
//	EXAMPLES_ENGINE=http://127.0.0.1:8090 EXAMPLES_HOST=127.0.0.1:8100 go test ./examples -run Live -v
//
// EXAMPLES_ONLY=name,name limits it; EXAMPLES_ORG is the X-Org to deploy as; hyperdrive-pg gets a throwaway database (workers-hd-demo) made through the engine API.
func TestLive(t *testing.T) {
	api := os.Getenv("EXAMPLES_ENGINE")
	if api == "" {
		t.Skip("set EXAMPLES_ENGINE to a running engine to deploy the examples")
	}
	hostAddr := os.Getenv("EXAMPLES_HOST")
	orgID := cmp.Or(os.Getenv("EXAMPLES_ORG"), "examples-live")
	only := os.Getenv("EXAMPLES_ONLY")
	runID := fmt.Sprint("run", time.Now().UnixNano())
	send := func(method, url, host, body string) (int, string) {
		req, _ := http.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("X-Org", orgID)
		if host != "" {
			req.Host = host
		}
		res, err := (&http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for _, e := range All() {
		if only != "" && !strings.Contains(","+only+",", ","+e.Name+",") {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			members := e.Members
			if len(members) == 0 {
				members = []Example{e}
			}
			for _, m := range members {
				body, _ := json.Marshal(map[string]any{"wrangler": m.Wrangler, "script": m.Script, "assets": m.Assets})
				if code, out := send("PUT", api+"/workers/"+m.Name, "", string(body)); code != 200 {
					t.Fatalf("deploy %s: %d %s", m.Name, code, out)
				}
			}
			name := e.Name
			if entry[name] != "" {
				name = entry[name]
			}
			if e.Name == "secrets-store" {
				send("PUT", api+"/secrets-stores/prod/secrets/stripe_key", "", `{"value":"sk_live_example"}`)
			}
			if e.Name == "hyperdrive-pg" { // a database on this engine, reached through its proxy on 6432
				send("DELETE", api+"/databases/workers-hd-demo", "", "")
				code, out := send("POST", api+"/databases", "", `{"name":"workers-hd-demo"}`)
				var db struct{ URL string }
				if code/100 != 2 || json.Unmarshal([]byte(out), &db) != nil || db.URL == "" {
					t.Skipf("cannot create a database for hyperdrive: %d %s", code, out)
				}
				conn := regexp.MustCompile(`@[^/]+/`).ReplaceAllString(db.URL, "@127.0.0.1:6432/")
				b, _ := json.Marshal(map[string]string{"connection_string": strings.SplitN(conn, "?", 2)[0]})
				if code, out := send("PUT", api+"/workers/"+name+"/hyperdrive/DB", "", string(b)); code != 204 {
					t.Fatalf("hyperdrive: %d %s", code, out)
				}
				if os.Getenv("EXAMPLES_ORG") == "" { // a named org keeps it, so the example stays up for people to try
					t.Cleanup(func() { send("DELETE", api+"/databases/workers-hd-demo", "", "") })
				}
			}
			for _, s := range live[e.Name] {
				path := strings.ReplaceAll(s.path, "{run}", runID) // actor state outlives a redeploy: a fresh key per run
				code, out := send(s.method, "http://"+hostAddr+path, name+".workers-base.test", s.body)
				if want := cmpStatus(s.status); code != want || !strings.Contains(out, s.want) {
					logs := ""
					if _, l := send("GET", api+"/workers/"+name+"/logs?tail=3000", "", ""); l != "" {
						logs = "\nlogs:\n" + l
					}
					t.Errorf("%s %s: %d %s (want %d containing %q)%s", s.method, s.path, code, bytes.TrimSpace([]byte(out)), want, s.want, logs)
					return
				}
				t.Logf("%s %s: %d %.120s", s.method, s.path, code, strings.TrimSpace(out))
			}
		})
	}
}

func cmpStatus(s int) int {
	if s == 0 {
		return 200
	}
	return s
}

var _ = fmt.Sprint
