// Package host runs workers on demand: it routes a request to a worker by host name,
// starts the worker (through a Driver) when it is asleep, proxies the request, and stops
// the worker after it has been idle. It is the Workers twin of a wake-on-connect proxy.
package host

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dply-io/workerkit/config"
	"github.com/dply-io/workerkit/cron"
	"github.com/dply-io/workerkit/queues"
	"github.com/dply-io/workerkit/workflows"
)

// Worker is one deployed worker.
type Worker struct {
	Name, Tenant string
	Dir          string // holds wrangler.toml and the bundled script
	Version      Version
	DataDir      string // Durable Object storage: outside Dir, so a redeploy keeps it
	Cfg          *config.Config
	Script       string // file name inside Dir

	mu       sync.Mutex
	addr     string // set while running
	token    string
	alarms   map[string]int64 // Durable Object id -> next alarm (unix ms); guarded by Host.alarmMu
	internal string           // secret for the entry worker's /__dply/ routes
	nonce    string           // expected X-Dply-Pod on every response
	inflight int
	last     time.Time
	proxy    *httputil.ReverseProxy
}

// Version identifies one deploy: a hash of its files and when it was made.
type Version struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"` // RFC 3339
}

// Gateway tells a started worker where the binding services are and who it is.
type Gateway struct {
	Addr, Token, Internal string
	// Nonce is put in every response the worker's entry returns (header X-Dply-Pod). The host
	// drops a worker whose address answers without it: after a pod dies, its IP can be reused
	// by another pod, and requests must never end up there.
	Nonce string
}

// Driver starts and stops the process or pod behind a worker.
type Driver interface {
	// Start returns the address the worker serves HTTP on once it accepts connections.
	Start(w *Worker, gw Gateway) (addr string, err error)
	Stop(w *Worker)
}

// Meter is the host's usage and admission hook: an embedder implements it to count and to limit.
// Every method must be cheap; none may call back into the Host.
type Meter interface {
	// Request is called for each request routed to a worker (assets included).
	Request(tenant, name string)
	// Wake is called before a worker starts. A non-nil error refuses the start: the request
	// is answered with the error's StatusCode() when it has one (else 503) and its text.
	Wake(tenant, name string) error
	// Sleep is called once for every successful Wake, when the worker stops, and when its start failed.
	Sleep(tenant, name string)
}

// Egresser is an optional part of a Meter: told, once per request, how many response body bytes
// the host sent back to the client (assets and proxied responses; not headers).
// ponytail: a hijacked WebSocket's frames after the upgrade bypass the ResponseWriter and are not counted.
type Egresser interface {
	Egress(tenant, name string, n int64)
}

type egressWriter struct {
	http.ResponseWriter
	n int64
}

func (e *egressWriter) Write(b []byte) (int, error) {
	n, err := e.ResponseWriter.Write(b)
	e.n += int64(n)
	return n, err
}

func (e *egressWriter) Unwrap() http.ResponseWriter { return e.ResponseWriter }

// StatusError is an error that says which HTTP status a refused wake answers with.
type StatusError interface {
	error
	StatusCode() int
}

// Host is the router and supervisor.
type Host struct {
	Driver  Driver
	Root    string        // deploy directory: <Root>/<name>/
	Gateway string        // binding gateway address handed to workers
	Suffix  string        // ".workers.base.dply.io": the worker is the label before it
	Secrets *Secrets      // org-level secrets stores (Secrets Store bindings); nil = none
	Idle    time.Duration // sleep after this long without a request
	Wall    time.Duration // per-request wall-clock limit (504 past it; WebSocket upgrades exempt); 0 = none
	OnWake  func(name string, boot time.Duration)
	// Meter, when set, is told of requests and of each wake and sleep, and may refuse a wake
	// (see Meter). Nil means no metering and no limits.
	Meter Meter

	cronMin  int64 // last minute (unix/60) crons were run for
	alarmMu  sync.Mutex
	deployMu sync.Mutex
	mu       sync.Mutex
	workers  map[string]*Worker
	tokens   map[string]string // bearer token -> tenant, while a worker runs
	names    map[string]string // bearer token -> worker name, alongside tokens
}

func New(d Driver, root, gateway, suffix string, idle time.Duration) *Host {
	h := &Host{Driver: d, Root: root, Gateway: gateway, Suffix: suffix, Idle: idle, workers: map[string]*Worker{}, tokens: map[string]string{}, names: map[string]string{}}
	h.cronMin = time.Now().Unix() / 60 // crons start at the next minute, not the one in progress
	h.load()
	go h.reaper()
	return h
}

// Resolve is the KV gateway's token check.
func (h *Host) Resolve(token string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, ok := h.tokens[token]
	return t, ok
}

// ResolveWorker is Resolve plus the worker the token was minted for (one pod start).
func (h *Host) ResolveWorker(token string) (tenant, name string, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	tenant, ok = h.tokens[token]
	return tenant, h.names[token], ok && h.names[token] != ""
}

// Deploy stores a worker (wrangler config text, file name for its format, bundled script)
// and puts it to sleep; an old version is stopped. The next request starts the new one.
//
// Ownership is checked before anything is written. The files go into a fresh temporary
// directory with the owner file and replace the worker's directory by rename only once
// everything validated, so a rejected or failed deploy leaves the live worker untouched.
func (h *Host) Deploy(tenant, name string, wrangler []byte, wranglerFile string, script []byte) error {
	return h.DeployAssets(tenant, name, wrangler, wranglerFile, script, nil)
}

// DeployAssets is Deploy with static assets (request path -> content), for configs with [assets].
func (h *Host) DeployAssets(tenant, name string, wrangler []byte, wranglerFile string, script []byte, assets map[string][]byte) error {
	return h.DeployModules(tenant, name, wrangler, wranglerFile, script, assets, nil)
}

// wasmName is a precompiled WebAssembly module's file name: a bare name, so it cannot escape the worker's directory.
var wasmName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.wasm$`)

// IsWasmName reports whether name is a bare *.wasm file name, as DeployModules accepts.
func IsWasmName(name string) bool { return wasmName.MatchString(name) }

// DeployModules is DeployAssets with precompiled WebAssembly modules (file name -> bytes) that the script
// imports (`import mod from "./go.wasm"`): workerd refuses to compile wasm from bytes at runtime.
func (h *Host) DeployModules(tenant, name string, wrangler []byte, wranglerFile string, script []byte, assets, modules map[string][]byte) error {
	for f := range modules {
		if !wasmName.MatchString(f) {
			return fmt.Errorf("module %q: need a bare file name ending in .wasm", f)
		}
	}
	if !validName(name) {
		return fmt.Errorf("worker name must be 1-63 chars of a-z, 0-9, -")
	}
	if tenant == "" || strings.ContainsAny(tenant, "\r\n") || tenant[0] == '.' { // "." prefixes are the host's own keys in the R2 bucket
		return errors.New("bad tenant")
	}
	if wranglerFile != "wrangler.json" && wranglerFile != "wrangler.jsonc" {
		wranglerFile = "wrangler.toml"
	}
	h.deployMu.Lock() // deploys are rare; one at a time makes check-then-swap race free
	defer h.deployMu.Unlock()
	h.mu.Lock()
	old := h.workers[name]
	h.mu.Unlock()
	if old != nil && old.Tenant != tenant {
		return errors.New("name taken")
	}
	if err := os.MkdirAll(h.Root, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(h.Root, ".deploy-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // no-op after a successful rename
	hash := sha256.New()
	hash.Write(append(append([]byte(wranglerFile+"\x00"), wrangler...), script...))
	for _, f := range slices.Sorted(maps.Keys(modules)) {
		hash.Write([]byte(f))
		hash.Write(modules[f])
	}
	sum := hash.Sum(nil)
	ver := Version{ID: hex.EncodeToString(sum[:8]), Timestamp: time.Now().UTC().Format(time.RFC3339)}
	vb, _ := json.Marshal(ver)
	for f, data := range map[string][]byte{wranglerFile: wrangler, "worker.js": script, "owner": []byte(tenant), "version.json": vb} {
		if err := os.WriteFile(filepath.Join(tmp, f), data, 0o600); err != nil {
			return err
		}
	}
	for f, data := range modules {
		if err := os.WriteFile(filepath.Join(tmp, f), data, 0o600); err != nil {
			return err
		}
	}
	cfg, err := config.Load(filepath.Join(tmp, wranglerFile))
	if err != nil {
		return err
	}
	if cfg.Assets == nil && len(assets) > 0 {
		return errors.New("assets were uploaded but the wrangler config has no [assets]")
	}
	if cfg.Assets != nil {
		if len(script) == 0 { // assets only: the worker is a stub that 404s whatever is not a file
			script = []byte("export default { fetch() { return new Response('Not Found', { status: 404 }) } }\n")
			if err := os.WriteFile(filepath.Join(tmp, "worker.js"), script, 0o600); err != nil {
				return err
			}
		}
		if err := writeAssets(filepath.Join(tmp, "assets"), assets); err != nil {
			return err
		}
	}
	for _, expr := range cfg.Crons {
		if _, err := cron.Parse(expr); err != nil {
			return err
		}
	}
	if old != nil {
		h.stop(old) // its process has the directory open
	}
	dir := filepath.Join(h.Root, name)
	trash := ""
	if _, err := os.Stat(dir); err == nil {
		trash = tmp + ".old"
		if err := os.Rename(dir, trash); err != nil {
			return err
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		if trash != "" {
			os.Rename(trash, dir) // put the old version back
		}
		return err
	}
	if trash != "" {
		os.RemoveAll(trash)
	}
	h.mu.Lock()
	nw := &Worker{Name: name, Tenant: tenant, Version: ver, Dir: dir, DataDir: filepath.Join(h.Root, ".data", name), Cfg: cfg, Script: "worker.js"}
	h.loadAlarms(nw)
	h.workers[name] = nw
	h.mu.Unlock()
	return nil
}

// load registers every worker found under Root, with the owner recorded in its
// directory, so names stay claimed across restarts. Leftovers of an interrupted deploy
// (dot directories) are removed.
func (h *Host) load() {
	ents, _ := os.ReadDir(h.Root)
	for _, e := range ents {
		path := filepath.Join(h.Root, e.Name())
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			if strings.HasPrefix(e.Name(), ".deploy-") {
				os.RemoveAll(path)
			}
			continue
		}
		owner, err := os.ReadFile(filepath.Join(path, "owner"))
		if err != nil || len(owner) == 0 {
			log.Printf("host: %s has no owner file, not loaded", path)
			continue
		}
		var cfg *config.Config
		for _, f := range []string{"wrangler.toml", "wrangler.json", "wrangler.jsonc"} {
			if c, err := config.Load(filepath.Join(path, f)); err == nil {
				cfg = c
				break
			}
		}
		if cfg == nil {
			log.Printf("host: %s has no readable wrangler config, not loaded", path)
			continue
		}
		var ver Version
		if vb, err := os.ReadFile(filepath.Join(path, "version.json")); err == nil {
			json.Unmarshal(vb, &ver)
		}
		nw := &Worker{Name: e.Name(), Tenant: string(owner), Version: ver, Dir: path, DataDir: filepath.Join(h.Root, ".data", e.Name()), Cfg: cfg, Script: "worker.js"}
		h.loadAlarms(nw)
		h.workers[e.Name()] = nw
	}
}

func validName(n string) bool {
	if n == "" || len(n) > 63 {
		return false
	}
	for _, c := range n {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func (h *Host) lookup(r *http.Request) *Worker {
	name := r.Header.Get("X-Worker") // local testing without wildcard DNS
	if name == "" {
		hostname := r.Host
		if i := strings.LastIndex(hostname, ":"); i >= 0 {
			hostname = hostname[:i]
		}
		name = strings.TrimSuffix(hostname, h.Suffix)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.workers[name]
}

func (h *Host) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := h.lookup(r)
	if strings.HasPrefix(r.URL.Path, "/__dply/") { // the entry worker's internal routes are not public
		http.Error(rw, "not found", http.StatusNotFound)
		return
	}
	if w == nil {
		http.Error(rw, "no such worker", http.StatusNotFound)
		return
	}
	if h.Meter != nil {
		h.Meter.Request(w.Tenant, w.Name)
		if eg, ok := h.Meter.(Egresser); ok {
			ew := &egressWriter{ResponseWriter: rw}
			rw = ew
			defer func() { eg.Egress(w.Tenant, w.Name, ew.n) }()
		}
	}
	if a := w.Cfg.Assets; a != nil && !a.RunWorkerFirst && h.serveAsset(w, rw, r, false) {
		return
	}
	proxy, err := h.acquire(w)
	if err != nil {
		var se StatusError
		if errors.As(err, &se) {
			http.Error(rw, se.Error(), se.StatusCode())
			return
		}
		log.Printf("worker %s: wake failed: %v", w.Name, err)
		http.Error(rw, "worker failed to start", http.StatusBadGateway)
		return
	}
	defer h.release(w)
	if h.Wall > 0 && r.Header.Get("Upgrade") == "" {
		ctx, cancel := context.WithTimeout(r.Context(), h.Wall)
		defer cancel()
		r = r.WithContext(ctx)
	}
	proxy.ServeHTTP(rw, r)
}

// acquire wakes the worker if needed and counts the request in.
func (h *Host) acquire(w *Worker) (*httputil.ReverseProxy, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.addr == "" {
		if h.Meter != nil {
			if err := h.Meter.Wake(w.Tenant, w.Name); err != nil {
				return nil, err
			}
		}
		token := randToken()
		h.mu.Lock()
		h.tokens[token], h.names[token] = w.Tenant, w.Name
		h.mu.Unlock()
		t0 := time.Now()
		internal, nonce := randToken(), randToken()
		addr, err := h.Driver.Start(w, Gateway{Addr: h.Gateway, Token: token, Internal: internal, Nonce: nonce})
		if err != nil {
			h.mu.Lock()
			delete(h.tokens, token)
			delete(h.names, token)
			h.mu.Unlock()
			if h.Meter != nil {
				h.Meter.Sleep(w.Tenant, w.Name)
			}
			return nil, err
		}
		w.addr, w.token, w.internal, w.nonce = addr, token, internal, nonce
		u := &url.URL{Scheme: "http", Host: addr}
		w.proxy = httputil.NewSingleHostReverseProxy(u)
		w.proxy.ModifyResponse = func(res *http.Response) error {
			if res.Header.Get("X-Dply-Pod") != nonce {
				return errWrongPod
			}
			res.Header.Del("X-Dply-Pod")
			return nil
		}
		w.proxy.ErrorHandler = func(rw http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(r.Context().Err(), context.DeadlineExceeded) { // wall limit: the worker is fine, the request was too slow
				http.Error(rw, "worker exceeded its wall-clock limit", http.StatusGatewayTimeout)
				return
			}
			log.Printf("worker %s: %v", w.Name, err)
			h.dropAddr(w, addr) // a worker that cannot be reached, or answers as someone else, is not kept
			http.Error(rw, "worker unavailable", http.StatusBadGateway)
		}
		if h.OnWake != nil {
			h.OnWake(w.Name, time.Since(t0))
		}
	}
	w.inflight++
	return w.proxy, nil
}

var errWrongPod = errors.New("the address answered without this worker's nonce: it is not the pod that was started")

// dropAddr forgets a worker's address (stopping it) if it is still the one that failed.
func (h *Host) dropAddr(w *Worker, addr string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.addr == addr {
		h.stopLocked(w)
	}
}

func (h *Host) release(w *Worker) {
	w.mu.Lock()
	w.inflight--
	w.last = time.Now()
	w.mu.Unlock()
}

func (h *Host) stop(w *Worker) {
	w.mu.Lock()
	defer w.mu.Unlock()
	h.stopLocked(w)
}

func (h *Host) stopLocked(w *Worker) {
	if w.addr == "" {
		return
	}
	h.Driver.Stop(w)
	if h.Meter != nil {
		h.Meter.Sleep(w.Tenant, w.Name)
	}
	h.mu.Lock()
	delete(h.tokens, w.token)
	delete(h.names, w.token)
	h.mu.Unlock()
	w.addr, w.token, w.internal, w.nonce, w.proxy = "", "", "", "", nil
}

func (h *Host) reaper() {
	var trimmed time.Time
	for range time.Tick(time.Second) {
		h.wakeDue(time.Now())
		h.runCrons(time.Now())
		h.mu.Lock()
		ws := make([]*Worker, 0, len(h.workers))
		for _, w := range h.workers {
			ws = append(ws, w)
		}
		h.mu.Unlock()
		if time.Since(trimmed) > time.Hour {
			trimmed = time.Now()
			for _, w := range ws {
				if err := TrimLog(filepath.Join(w.Dir, "worker.log"), LogHalfLife, trimmed); err != nil {
					log.Printf("worker %s: trim log: %v", w.Name, err)
				}
			}
		}
		for _, w := range ws {
			if !w.mu.TryLock() { // starting or stopping: look again next tick
				continue
			}
			if w.addr != "" && w.inflight == 0 && time.Since(w.last) > h.Idle {
				log.Printf("worker %s: idle, sleeping", w.Name)
				go func() { // a driver's Stop may wait for the pod to flush state; crons and alarms must not
					defer w.mu.Unlock()
					h.stopLocked(w)
				}()
				continue
			}
			w.mu.Unlock()
		}
	}
}

// Running reports whether the worker is awake.
func (h *Host) Running(name string) bool {
	h.mu.Lock()
	w := h.workers[name]
	h.mu.Unlock()
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.addr != ""
}

func randToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Internal wakes the worker if needed and POSTs a JSON body to one of its entry worker's
// /__dply/ routes (queue, scheduled), returning the response body.
func (h *Host) Internal(w *Worker, path string, body any) ([]byte, error) {
	if _, err := h.acquire(w); err != nil {
		return nil, err
	}
	defer h.release(w)
	w.mu.Lock()
	addr, secret, nonce := w.addr, w.internal, w.nonce
	w.mu.Unlock()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", "http://"+addr+path, bytes.NewReader(b))
	// The secret itself is never sent: a signature over time, path and body proves it, so an address
	// that now belongs to some other pod learns nothing it could replay for long.
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "\n" + path + "\n"))
	mac.Write(b)
	req.Header.Set("x-dply-ts", ts)
	req.Header.Set("x-dply-sig", hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 15 * time.Minute}).Do(req)
	if err != nil {
		h.dropAddr(w, addr)
		return nil, err
	}
	defer res.Body.Close()
	if res.Header.Get("X-Dply-Pod") != nonce {
		h.dropAddr(w, addr)
		return nil, errWrongPod
	}
	out, _ := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("worker %s: %s answered %d: %.200s", w.Name, path, res.StatusCode, out)
	}
	return out, nil
}

// Consumers lists every queue subscription of the deployed workers (queues.Host).
func (h *Host) Consumers() []queues.Consumer {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []queues.Consumer
	for _, w := range h.workers {
		for _, c := range w.Cfg.QueueConsumers {
			out = append(out, queues.Consumer{Tenant: w.Tenant, Queue: c.Queue, Worker: w.Name, MaxBatchSize: c.MaxBatchSize,
				MaxBatchTimeout: c.MaxBatchTimeout, MaxRetries: c.MaxRetries, DeadLetterQueue: c.DeadLetterQueue, RetryDelay: c.RetryDelay})
		}
	}
	return out
}

// DeliverQueue runs the consumer worker's queue() handler on a batch (queues.Host).
func (h *Host) DeliverQueue(c queues.Consumer, msgs []queues.Msg) (queues.Result, error) {
	var res queues.Result
	h.mu.Lock()
	w := h.workers[c.Worker]
	h.mu.Unlock()
	if w == nil {
		return res, fmt.Errorf("worker %s is gone", c.Worker)
	}
	type jm struct {
		ID          string `json:"id"`
		Timestamp   int64  `json:"timestamp"`
		ContentType string `json:"contentType"`
		Body        string `json:"body"`
		Attempts    int    `json:"attempts"`
	}
	batch := make([]jm, len(msgs))
	for i, m := range msgs {
		batch[i] = jm{m.ID, m.Timestamp, m.ContentType, base64.StdEncoding.EncodeToString(m.Body), m.Attempts}
	}
	out, err := h.Internal(w, "/__dply/queue", map[string]any{"queue": c.Queue, "messages": batch})
	if err != nil {
		return res, err
	}
	return res, json.Unmarshal(out, &res)
}

// runCrons fires each worker's cron triggers once per UTC minute, waking the worker for
// its scheduled() handler. A minute the host was down for is not made up.
func (h *Host) runCrons(now time.Time) {
	min := now.Unix() / 60
	h.mu.Lock()
	if min == h.cronMin {
		h.mu.Unlock()
		return
	}
	h.cronMin = min
	var ws []*Worker
	for _, w := range h.workers {
		if len(w.Cfg.Crons) > 0 {
			ws = append(ws, w)
		}
	}
	h.mu.Unlock()
	at := time.Unix(min*60, 0)
	for _, w := range ws {
		for _, expr := range w.Cfg.Crons {
			if s, err := cron.Parse(expr); err == nil && s.Match(at) {
				go func() {
					if _, err := h.Internal(w, "/__dply/scheduled", map[string]any{"cron": expr, "time": at.UnixMilli()}); err != nil {
						log.Printf("worker %s: cron %q: %v", w.Name, expr, err)
					}
				}()
			}
		}
	}
}

// Owns reports whether the tenant owns the worker.
func (h *Host) Owns(tenant, name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.workers[name]
	return w != nil && w.Tenant == tenant
}

// Restart puts a worker to sleep so its next wake picks up changed secrets.
func (h *Host) Restart(name string) {
	h.mu.Lock()
	w := h.workers[name]
	h.mu.Unlock()
	if w != nil {
		h.stop(w)
	}
}

// Binding is one entry of a worker's bindings listing.
type Binding struct {
	Type     string `json:"type"` // var, secret, kv, r2, d1, queue_producer, queue_consumer, durable_object, version_metadata, cron
	Name     string `json:"name"` // the env name (queue name for consumers, the expression for crons)
	Resource string `json:"resource,omitempty"`
}

// Info describes a deployed worker.
type Info struct {
	Name     string    `json:"name"`
	Awake    bool      `json:"awake"`
	Version  Version   `json:"version"`
	Bindings []Binding `json:"bindings"`
}

func (h *Host) describe(w *Worker, secretNames []string) Info {
	c := w.Cfg
	b := []Binding{}
	var vars []string
	for k := range c.Vars {
		vars = append(vars, k)
	}
	sort.Strings(vars)
	for _, k := range vars {
		b = append(b, Binding{Type: "var", Name: k})
	}
	for _, k := range secretNames {
		b = append(b, Binding{Type: "secret", Name: k})
	}
	for _, x := range c.KV {
		b = append(b, Binding{"kv", x.Binding, x.ID})
	}
	for _, x := range c.R2 {
		b = append(b, Binding{"r2", x.Binding, x.Bucket})
	}
	for _, x := range c.D1 {
		b = append(b, Binding{"d1", x.Binding, x.ID})
	}
	for _, x := range c.QueueProducers {
		b = append(b, Binding{"queue_producer", x.Binding, x.Queue})
	}
	for _, x := range c.QueueConsumers {
		b = append(b, Binding{Type: "queue_consumer", Name: x.Queue})
	}
	for _, d := range c.DO {
		for _, n := range d.Bindings {
			b = append(b, Binding{"durable_object", n, d.Class})
		}
	}
	for _, x := range c.Services {
		b = append(b, Binding{"service", x.Binding, x.Service})
	}
	for _, x := range c.Dispatch {
		b = append(b, Binding{"dispatch_namespace", x.Binding, x.Namespace})
	}
	for _, x := range c.TailConsumers {
		b = append(b, Binding{"tail_consumer", x, ""})
	}
	for _, x := range c.SecretsStore {
		b = append(b, Binding{"secrets_store_secret", x.Binding, x.Store + "/" + x.Name})
	}
	for _, x := range c.Unsupported {
		b = append(b, Binding{"unsupported", x.Binding, x.Kind})
	}
	for _, x := range c.WorkerLoaders {
		b = append(b, Binding{Type: "worker_loader", Name: x})
	}
	for _, x := range c.UnsafeEval {
		b = append(b, Binding{Type: "unsafe_eval", Name: x})
	}
	for _, x := range c.Analytics {
		b = append(b, Binding{"analytics_engine", x.Binding, x.Dataset})
	}
	if c.Browser != "" {
		b = append(b, Binding{Type: "browser", Name: c.Browser})
	}
	for _, x := range c.SendEmail {
		b = append(b, Binding{Type: "send_email", Name: x.Name})
	}
	if c.AI != "" {
		b = append(b, Binding{Type: "ai", Name: c.AI})
	}
	for _, x := range c.Workflows {
		b = append(b, Binding{"workflow", x.Binding, x.Name})
	}
	for _, x := range c.RateLimits {
		b = append(b, Binding{"ratelimit", x.Name, x.Namespace})
	}
	for _, x := range c.Hyperdrive {
		b = append(b, Binding{"hyperdrive", x.Binding, x.ID})
	}
	if c.Assets != nil && c.Assets.Binding != "" {
		b = append(b, Binding{Type: "assets", Name: c.Assets.Binding})
	}
	if c.VersionBinding != "" {
		b = append(b, Binding{Type: "version_metadata", Name: c.VersionBinding})
	}
	for _, x := range c.Crons {
		b = append(b, Binding{Type: "cron", Name: x})
	}
	w.mu.Lock()
	awake := w.addr != ""
	w.mu.Unlock()
	return Info{Name: w.Name, Awake: awake, Version: w.Version, Bindings: b}
}

// List returns the tenant's workers by name. Secrets, when given, adds their names.
func (h *Host) List(tenant string, secrets *Secrets) []Info {
	h.mu.Lock()
	var ws []*Worker
	for _, w := range h.workers {
		if w.Tenant == tenant {
			ws = append(ws, w)
		}
	}
	h.mu.Unlock()
	sort.Slice(ws, func(i, j int) bool { return ws[i].Name < ws[j].Name })
	out := make([]Info, len(ws))
	for i, w := range ws {
		out[i] = h.describe(w, secretNames(secrets, w.Name))
	}
	return out
}

// Get returns one of the tenant's workers; ok is false for unknown names and other tenants' workers.
func (h *Host) Get(tenant, name string, secrets *Secrets) (Info, bool) {
	h.mu.Lock()
	w := h.workers[name]
	h.mu.Unlock()
	if w == nil || w.Tenant != tenant {
		return Info{}, false
	}
	return h.describe(w, secretNames(secrets, name)), true
}

func secretNames(s *Secrets, worker string) []string {
	if s == nil {
		return nil
	}
	n, _ := s.Names(worker)
	return n
}

// Delete stops a worker and removes its code, Durable Object storage, alarms and secrets.
func (h *Host) Delete(tenant, name string) bool {
	h.deployMu.Lock()
	defer h.deployMu.Unlock()
	h.mu.Lock()
	w := h.workers[name]
	if w == nil || w.Tenant != tenant {
		h.mu.Unlock()
		return false
	}
	delete(h.workers, name)
	h.mu.Unlock()
	h.stop(w)
	if f, ok := h.Driver.(interface{ Forget(*Worker) }); ok { // a driver keeping storage outside DataDir
		f.Forget(w)
	}
	os.RemoveAll(w.DataDir)
	os.RemoveAll(w.Dir)
	return true
}

// Logs returns the last n bytes of the worker's log (workerd's output, console.log included).
func (h *Host) Logs(tenant, name string, n int64) ([]byte, bool) {
	h.mu.Lock()
	w := h.workers[name]
	h.mu.Unlock()
	if w == nil || w.Tenant != tenant {
		return nil, false
	}
	b := []byte{}
	for _, name := range []string{"worker.log.1", "worker.log"} { // .1: the half TrimLog rolled aside
		if f, err := os.Open(filepath.Join(w.Dir, name)); err == nil {
			st, _ := f.Stat()
			off := max(st.Size()-n, 0)
			c := make([]byte, st.Size()-off)
			f.ReadAt(c, off)
			f.Close()
			b = append(b, c...)
		}
	}
	b = b[max(int64(len(b))-n, 0):]
	if ll, ok := h.Driver.(LiveLogger); ok {
		b = append(b, ll.LiveLog(w, n)...)
		b = b[max(int64(len(b))-n, 0):]
	}
	return b, true
}

// LiveLogger is a Driver whose running workers write somewhere other than worker.log (a pod's
// log): Logs appends LiveLog's last n bytes to what worker.log holds.
// ponytail: LogPath (following) still sees only worker.log.
type LiveLogger interface {
	LiveLog(w *Worker, n int64) []byte
}

// LogPath is the worker's log file (the one Logs reads), for following it.
func (h *Host) LogPath(tenant, name string) (string, bool) {
	h.mu.Lock()
	w := h.workers[name]
	h.mu.Unlock()
	if w == nil || w.Tenant != tenant {
		return "", false
	}
	return filepath.Join(w.Dir, "worker.log"), true
}

// ServiceHandler is the gateway service behind a services binding (X-Service-Target names
// the callee): POST /__rpc runs a method on the callee (waking it), anything else is a
// fetch to it. The callee must belong to the caller's tenant.
func (h *Host) ServiceHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		target := r.Header.Get("X-Service-Target")
		h.mu.Lock()
		w := h.workers[target]
		h.mu.Unlock()
		if !ok || w == nil || w.Tenant != tenant {
			http.Error(rw, "no such service", http.StatusNotFound)
			return
		}
		if r.URL.Path == "/__rpc" && r.Method == "POST" {
			body, _ := io.ReadAll(io.LimitReader(r.Body, 32<<20))
			// Only method and args come from the caller; the entrypoint and props are the binding's
			// config, injected by workerd as X-Service-Cfg (absent for a dispatch binding: none).
			var call struct {
				Method json.RawMessage `json:"method"`
				Args   json.RawMessage `json:"args"`
			}
			if json.Unmarshal(body, &call) != nil {
				http.Error(rw, "bad request", http.StatusBadRequest)
				return
			}
			var cfg struct {
				Entrypoint string          `json:"entrypoint,omitempty"`
				Props      json.RawMessage `json:"props,omitempty"`
			}
			if raw, err := base64.StdEncoding.DecodeString(r.Header.Get("X-Service-Cfg")); err == nil {
				json.Unmarshal(raw, &cfg)
			}
			if string(cfg.Props) == "null" {
				cfg.Props = nil
			}
			out, err := h.Internal(w, "/__dply/rpc", map[string]any{"entrypoint": cfg.Entrypoint, "props": cfg.Props, "method": call.Method, "args": call.Args})
			rw.Header().Set("Content-Type", "application/json")
			if err != nil {
				msg, _ := json.Marshal(map[string]any{"error": map[string]any{"$": "error", "name": "Error", "message": "service " + target + ": " + err.Error()}})
				rw.Write(msg)
				return
			}
			rw.Write(out)
			return
		}
		for _, k := range []string{"Authorization", "X-Binding", "X-Service-Target", "X-Service-Cfg"} {
			r.Header.Del(k)
		}
		r.Header.Set("X-Worker", target)
		h.ServeHTTP(rw, r)
	})
}

// RunWorkflow runs one drive of a workflow instance in its worker, waking the worker if it
// sleeps (workflows.Runner).
func (h *Host) RunWorkflow(in workflows.Instance) error {
	h.mu.Lock()
	w := h.workers[in.Worker]
	h.mu.Unlock()
	if w == nil || w.Tenant != in.Tenant {
		return fmt.Errorf("worker %s is gone", in.Worker)
	}
	_, err := h.Internal(w, "/__dply/workflow", map[string]string{"workflow": in.Workflow, "id": in.ID, "class": in.Class})
	return err
}

// storeKey is the Secrets "worker" key of one org's secrets store.
func storeKey(tenant, store string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + store))
	return "_store-" + hex.EncodeToString(sum[:]) // "_" is outside validName, so no worker can be named this
}

// PutStoreSecret, DeleteStoreSecret and StoreSecretNames manage an org's secrets store (shared
// by that org's workers); values are encrypted like worker secrets.
func (h *Host) PutStoreSecret(tenant, store, name, value string) error {
	if h.Secrets == nil {
		return errors.New("secrets stores are not configured")
	}
	return h.Secrets.Put(storeKey(tenant, store), name, value)
}

func (h *Host) DeleteStoreSecret(tenant, store, name string) error {
	if h.Secrets == nil {
		return errors.New("secrets stores are not configured")
	}
	return h.Secrets.Delete(storeKey(tenant, store), name)
}

func (h *Host) StoreSecretNames(tenant, store string) ([]string, error) {
	if h.Secrets == nil {
		return nil, errors.New("secrets stores are not configured")
	}
	return h.Secrets.Names(storeKey(tenant, store))
}

// SecretsStoreHandler is the gateway service behind a secrets_store_secrets binding:
// GET /get answers the secret named by the injected X-Store and X-Secret-Name, for the caller's tenant.
func (h *Host) SecretsStoreHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if !ok || h.Secrets == nil || r.URL.Path != "/get" {
			http.Error(rw, "unauthorized", http.StatusUnauthorized)
			return
		}
		v, found := h.Secrets.All(storeKey(tenant, r.Header.Get("X-Store")))[r.Header.Get("X-Secret-Name")]
		if !found {
			http.Error(rw, "not found", http.StatusNotFound)
			return
		}
		rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
		rw.Write([]byte(v))
	})
}

// TailHandler is the gateway service behind tail_consumers: a worker posts one tail event per
// invocation; the host passes it to the tail() handler of each consumer worker of the same
// tenant (waking it), in the background so the producer never waits. Tail events never loop:
// the delivery itself is not traced as an invocation of the consumer's fetch.
func (h *Host) TailHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if !ok || r.URL.Path != "/event" || r.Method != "POST" {
			http.Error(rw, "unauthorized", http.StatusUnauthorized)
			return
		}
		var ev map[string]any
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&ev) != nil {
			http.Error(rw, "bad request", http.StatusBadRequest)
			return
		}
		ev["scriptName"] = r.Header.Get("X-Worker-Name")
		for _, name := range strings.Split(r.Header.Get("X-Consumers"), ",") {
			h.mu.Lock()
			w := h.workers[strings.TrimSpace(name)]
			h.mu.Unlock()
			if w == nil || w.Tenant != tenant || w.Name == r.Header.Get("X-Worker-Name") {
				continue // unknown, another tenant's, or itself
			}
			go func() {
				if _, err := h.Internal(w, "/__dply/tail", map[string]any{"events": []any{ev}}); err != nil {
					log.Printf("tail: delivery to %s failed: %v", w.Name, err)
				}
			}()
		}
		rw.WriteHeader(http.StatusNoContent)
	})
}

var dispatchName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,40}[a-z0-9])?$`)

// DispatchHandler is the gateway service behind a dispatch_namespaces binding. The injected
// X-Namespace and the caller's X-Dispatch-Name give the target worker "<namespace>--<name>",
// which must belong to the caller's tenant; a missing one answers 404 with X-Dispatch-Missing so
// the stub throws "Worker not found." The rest is a service binding call.
func (h *Host) DispatchHandler() http.Handler {
	svc := h.ServiceHandler()
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		name := r.Header.Get("X-Dispatch-Name")
		if !ok || !dispatchName.MatchString(name) || strings.Contains(name, "--") {
			http.Error(rw, "unauthorized", http.StatusUnauthorized)
			return
		}
		target := r.Header.Get("X-Namespace") + "--" + name
		if !h.Owns(tenant, target) {
			rw.Header().Set("X-Dispatch-Missing", "1")
			http.Error(rw, "Worker not found.", http.StatusNotFound)
			return
		}
		r.Header.Del("X-Dispatch-Name")
		r.Header.Del("X-Namespace")
		r.Header.Del("X-Service-Cfg") // a dispatch binding has none; the caller must not supply one
		r.Header.Set("X-Service-Target", target)
		svc.ServeHTTP(rw, r)
	})
}

// Shutdown puts every worker to sleep (stops its process or pod). Call it when the host exits,
// or its workerd processes keep running.
func (h *Host) Shutdown() {
	h.mu.Lock()
	ws := make([]*Worker, 0, len(h.workers))
	for _, w := range h.workers {
		ws = append(ws, w)
	}
	h.mu.Unlock()
	var wg sync.WaitGroup // in parallel: a driver's Stop may wait for the pod to flush its state
	for _, w := range ws {
		wg.Add(1)
		go func() { defer wg.Done(); h.stop(w) }()
	}
	wg.Wait()
}
