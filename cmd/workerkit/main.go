// Command workerkit runs a worker directory locally: the wake-on-request host plus the
// binding gateway, backed by memory or Valkey.
//
//	workerkit serve TARGET [--listen 127.0.0.1:8787] [--state DIR] [--wall-ms N] [--memory-mb N]
//	workerkit dev [TARGET]                               (serve + watch: reload on edit; state in ./.workerkit)
//	workerkit status | list | logs APP | tail APP        (talk to a running serve over its admin socket)
//	workerkit deploy [DIR] [--name N] [--example E]      (send a project to dply base; env DPLY_TOKEN, DPLY_BASE)
//
// TARGET is a project directory, a wrangler.toml/.json/.jsonc file, or a folder of projects.
// Every app answers at NAME.localhost:<port> (the wrangler name). Needs the workerd binary (WORKERD_BIN, default "workerd" on PATH).
// VALKEY_ADDR (and VALKEY_PASSWORD) switch KV from memory to Valkey.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/dply-io/workerkit/config"
	"github.com/dply-io/workerkit/gateway"
	"github.com/dply-io/workerkit/host"
)

var version = "dev" // set by the Makefile: -ldflags "-X main.version=..."

func main() {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		serve(os.Args[2:], false)
	case "dev":
		serve(os.Args[2:], true)
	case "status", "list", "logs", "tail":
		operator(cmd, os.Args[2:])
	case "deploy":
		deploy(os.Args[2:])
	case "version", "--version":
		fmt.Println("workerkit", version)
	default:
		log.Fatal("usage: workerkit dev [TARGET]   (serve + reload on change, state in ./.workerkit)\n       workerkit serve TARGET [--listen addr] [--state dir] [--wall-ms N] [--memory-mb N]\n       workerkit status | list | logs APP | tail APP [--state dir]\n       workerkit deploy [DIR] [--name N] [--example E]   (env DPLY_TOKEN)")
	}
}

func serve(args []string, dev bool) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	var dirs []string
	fs.Func("dir", "legacy: a project directory (repeat for several); same as TARGET", func(v string) error { dirs = append(dirs, v); return nil })
	listen := fs.String("listen", "127.0.0.1:8787", "listen address for requests")
	fs.StringVar(listen, "addr", "127.0.0.1:8787", "alias of --listen")
	stateDflt := stateDefault()
	if dev {
		stateDflt = ".workerkit" // beside the project: git-ignore it
	}
	state := fs.String("state", stateDflt, "state directory: apps, Durable Object data, admin socket and token (env WORKERKIT_STATE)")
	gw := fs.String("gateway", "127.0.0.1:9100", "listen address for the binding gateway")
	idle := fs.Duration("idle", 10*time.Second, "sleep a worker after this long idle")
	wallMS := fs.Int("wall-ms", 0, "ENFORCED: answer 504 when a request takes longer than this (0 = no limit)")
	memMB := fs.Int("memory-mb", 0, "ENFORCED, coarsely: stop an app whose workerd process passes this resident size, checked every second (0 = no limit)")
	cpuMS := fs.Int("cpu-ms", 0, "NOT ENFORCED: workerd has no per-request CPU limit locally; a non-zero value only prints a warning")
	fs.Parse(args)
	if fs.NArg() > 0 { // flags may follow the TARGET
		dirs = append(dirs, fs.Arg(0))
		fs.Parse(fs.Args()[1:])
	}
	if len(dirs) == 0 {
		dirs = []string{"."}
	}
	if *cpuMS > 0 {
		log.Printf("warning: --cpu-ms %d is not enforced (workerd has no per-request CPU limit locally)", *cpuMS)
	}
	var cfgFiles []string
	for _, d := range dirs {
		fsx, err := resolveTarget(d)
		if err != nil {
			log.Fatal(err)
		}
		cfgFiles = append(cfgFiles, fsx...)
	}
	root := filepath.Join(*state, "root")
	if err := os.MkdirAll(root, 0o700); err != nil {
		log.Fatal(err)
	}
	if err := os.Chmod(*state, 0o700); err != nil {
		log.Fatal(err)
	}
	if adminAlive(*state) {
		log.Fatalf("a workerkit is already serving with state %s", *state)
	}
	bin := os.Getenv("WORKERD_BIN")
	if bin == "" {
		bin = "workerd"
	}
	secrets := map[string]map[string]string{} // by worker name, from .dev.vars
	h := host.New(&host.Process{Bin: bin, DevMode: true, MemoryMB: *memMB, Secrets: func(w *host.Worker) map[string]string { return secrets[w.Name] }}, root, *gw, ".localhost", *idle)
	h.Wall = time.Duration(*wallMS) * time.Millisecond
	h.OnWake = func(name string, d time.Duration) {
		log.Printf("worker %s: woke in %s", name, d.Round(time.Millisecond))
	}

	if key, err := host.LoadOrCreateKey(root); err == nil {
		h.Secrets, _ = host.NewSecrets(root, key) // secrets stores, filled from .dev.vars (SECRETS_STORE__<store>__<name>)
	}
	l, err := net.Listen("tcp", *gw)
	if err != nil {
		log.Fatal(err)
	}
	go http.Serve(l, gateway.FromEnv(h))

	names := map[string]bool{}
	for _, cfgFile := range cfgFiles {
		name := loadApp(h, cfgFile, secrets)
		if names[name] {
			log.Fatalf("two apps are named %q", name)
		}
		names[name] = true
		log.Printf("%s asleep; GET http://%s.localhost%s/", name, name, portOf(*listen))
	}
	for _, in := range h.List("local", nil) { // apps left in the state dir by an earlier run
		if !names[in.Name] {
			h.Delete("local", in.Name)
		}
	}
	if dev {
		go watch(h, cfgFiles, secrets)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { // stop the workerd processes with the host
		<-sig
		h.Shutdown()
		os.Remove(filepath.Join(*state, "admin.sock"))
		os.Exit(0)
	}()
	front := http.Handler(h)
	if as := gateway.AnalyticsFromEnv(); as != nil { // development convenience: query the local tenant's datasets
		front = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/_dev/analytics/sql" {
				h.ServeHTTP(w, r)
				return
			}
			b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
			out, err := as.Query("local", string(b), 0)
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				w.WriteHeader(400)
				out = map[string]any{"error": err.Error()}
			}
			json.NewEncoder(w).Encode(out)
		})
	}
	pub, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	st := &status{Version: version, PID: os.Getpid(), Listen: *listen, Started: time.Now().UTC().Format(time.RFC3339),
		Limits: map[string]string{
			"wall_ms":   limitText(*wallMS, "enforced"),
			"memory_mb": limitText(*memMB, "enforced, polled each second"),
			"cpu_ms":    limitText(*cpuMS, "not enforced"),
		}}
	if err := startAdmin(*state, h, st); err != nil { // after Listen: /ready answers 200 only once we accept
		log.Fatal(err)
	}
	log.Printf("workerkit %s serving %d app(s) on %s; state %s", version, len(names), *listen, *state)
	log.Fatal(http.Serve(pub, front))
}

func limitText(v int, how string) string {
	if v == 0 {
		return "none"
	}
	return fmt.Sprintf("%d, %s", v, how)
}

func portOf(addr string) string {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[i:]
	}
	return ""
}

func stateDefault() string {
	if v := os.Getenv("WORKERKIT_STATE"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "workerkit")
}

// resolveTarget turns a TARGET into wrangler config files: the file itself, the config in a
// project directory, or the config of every immediate subdirectory that has one.
func resolveTarget(target string) ([]string, error) {
	st, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return []string{target}, nil
	}
	if f := findConfig(target); f != "" {
		return []string{f}, nil
	}
	ents, _ := os.ReadDir(target)
	var out []string
	for _, e := range ents {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
			if f := findConfig(filepath.Join(target, e.Name())); f != "" {
				out = append(out, f)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no wrangler.toml, wrangler.json or wrangler.jsonc in %s or its subfolders", target)
	}
	return out, nil
}

func findConfig(dir string) string {
	for _, n := range []string{"wrangler.toml", "wrangler.json", "wrangler.jsonc"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			return filepath.Join(dir, n)
		}
	}
	return ""
}

// loadApp is tryLoadApp that exits on an error (at startup).
func loadApp(h *host.Host, cfgFile string, secrets map[string]map[string]string) string {
	name, err := tryLoadApp(h, cfgFile, secrets)
	if err != nil {
		log.Fatal(err)
	}
	return name
}

// watch redeploys an app when its config, script, .dev.vars or assets change (polling; mtime and size).
// A broken edit is logged and the running version stays.
func watch(h *host.Host, cfgFiles []string, secrets map[string]map[string]string) {
	seen := map[string]string{}
	for _, f := range cfgFiles {
		seen[f] = fingerprint(f)
	}
	for range time.Tick(500 * time.Millisecond) {
		for _, f := range cfgFiles {
			if fp := fingerprint(f); fp != seen[f] {
				seen[f] = fp
				if name, err := tryLoadApp(h, f, secrets); err != nil {
					log.Printf("reload %s failed: %v (still running the previous version)", f, err)
				} else {
					log.Printf("reloaded %s", name)
				}
			}
		}
	}
}

// fingerprint is the mtimes and sizes of everything tryLoadApp reads for a project.
func fingerprint(cfgFile string) string {
	dir := filepath.Dir(cfgFile)
	paths := []string{cfgFile, filepath.Join(dir, ".dev.vars")}
	if cfg, err := config.Load(cfgFile); err == nil {
		if cfg.Main != "" {
			paths = append(paths, filepath.Join(dir, cfg.Main))
		}
		if cfg.Assets != nil && cfg.Assets.Directory != "" {
			root := filepath.Join(dir, cfg.Assets.Directory)
			filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
				if err == nil && p != root && hiddenAsset(d.Name()) {
					return skip(d)
				}
				if err == nil && !d.IsDir() {
					paths = append(paths, p)
				}
				return nil
			})
		}
	}
	var b strings.Builder
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", p, st.ModTime().UnixNano(), st.Size())
		}
	}
	return b.String()
}

// tryLoadApp deploys one project (script, assets, .dev.vars) into the host and returns its name.
func tryLoadApp(h *host.Host, cfgFile string, secrets map[string]map[string]string) (string, error) {
	dir := filepath.Dir(cfgFile)
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return "", err
	}
	var script []byte
	if cfg.Main != "" {
		if script, err = os.ReadFile(filepath.Join(dir, cfg.Main)); err != nil {
			return "", err
		}
	}
	var assets map[string][]byte
	if cfg.Assets != nil && cfg.Assets.Directory != "" {
		if assets, err = readAssets(filepath.Join(dir, cfg.Assets.Directory)); err != nil {
			return "", err
		}
	}
	modules := readWasm(filepath.Join(dir, filepath.Dir(cfg.Main)))
	cfgText, _ := os.ReadFile(cfgFile)
	secrets[cfg.Name] = devVars(filepath.Join(dir, ".dev.vars"))
	for k, v := range secrets[cfg.Name] {
		if rest, ok := strings.CutPrefix(k, "SECRETS_STORE__"); ok {
			if st, name, ok := strings.Cut(rest, "__"); ok && h.Secrets != nil {
				h.PutStoreSecret("local", st, name, v)
			}
			delete(secrets[cfg.Name], k) // store entries are not env vars
		}
	}
	for _, hd := range cfg.Hyperdrive { // wrangler's variable for local runs
		if v := os.Getenv("CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_" + hd.Binding); v != "" {
			if secrets[cfg.Name] == nil {
				secrets[cfg.Name] = map[string]string{}
			}
			secrets[cfg.Name]["__hd_"+hd.Binding] = v
		}
	}
	if err := h.DeployModules("local", cfg.Name, cfgText, filepath.Base(cfgFile), script, assets, modules); err != nil {
		return "", err
	}
	return cfg.Name, nil
}

// devVars reads wrangler's .dev.vars (KEY=VALUE per line, # comments) as the worker's secrets.
func devVars(path string) map[string]string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if k, v, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out
}

// hiddenAsset reports dot-files and dot-dirs (.dev.vars, .env, .git, the
// .workerkit dev state) that must never be served or uploaded as assets.
// .well-known stays public.
func hiddenAsset(name string) bool {
	return strings.HasPrefix(name, ".") && name != ".well-known"
}

func skip(d os.DirEntry) error {
	if d.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

// readAssets loads every file under dir as request path -> content,
// leaving out hidden files (see hiddenAsset).
func readAssets(dir string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && p != dir && hiddenAsset(d.Name()) {
			return skip(d)
		}
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		out["/"+filepath.ToSlash(rel)] = b
		return err
	})
	return out, err
}
