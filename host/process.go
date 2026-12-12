package host

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dply-io/workerkit/workerd"
)

// Process runs each worker as a local workerd process. Secrets returns a worker's secret
// text bindings (nil for none); the SaaS plugs its vault in here.
type Process struct {
	Bin     string // workerd binary
	Secrets func(w *Worker) map[string]string
	Meta    func(w *Worker) map[string]string // version metadata
	// DevMode is for the workerkit CLI on a developer machine: wrangler's localConnectionString
	// is used and Hyperdrive may reach loopback. The SaaS host leaves it false: connection
	// strings come only from the stored secret and pass Guard.
	DevMode bool
	Guard   *workerd.HyperdriveGuard // nil = refuse every private address
	// MemoryMB kills a worker whose workerd process holds more resident memory than this
	// (polled every second, so a spike can overshoot; the next request wakes it fresh). 0 = no limit.
	MemoryMB int

	mu    sync.Mutex
	procs map[*Worker]proc
}

type proc struct {
	cmd    *exec.Cmd
	exited chan struct{}
}

// Prepare renders the workerd config for a worker and returns it with every file the worker
// needs next to it (the user's script, the entry and wrapper modules, extension modules), by
// name. listen is the address workerd serves on and dataDir the directory for Durable Object
// storage (empty when the worker has none). The config holds the token and secrets.
func (p *Process) Prepare(w *Worker, gw Gateway, listen, dataDir string) (config string, files map[string][]byte, err error) {
	par := workerd.Params{Config: w.Cfg, Script: w.Script, Listen: listen, Gateway: gw.Addr, Name: w.Name, Token: gw.Token, Internal: gw.Internal, Nonce: gw.Nonce, DataDir: dataDir, LocalOutbound: os.Getenv("WORKERKIT_LOCAL_OUTBOUND") == "1"}
	if p.Secrets != nil {
		par.Secrets = p.Secrets(w)
	}
	par.Hyperdrive, par.Guard = p.hyperdrive(w, par.Secrets)
	if w.Cfg.VersionBinding != "" {
		par.Metadata = map[string]string{"id": w.Version.ID, "tag": "", "timestamp": w.Version.Timestamp}
	}
	if p.Meta != nil {
		par.Metadata = p.Meta(w)
	}
	wasm, _ := filepath.Glob(filepath.Join(w.Dir, "*.wasm")) // precompiled modules the script imports
	for _, f := range wasm {
		par.Wasm = append(par.Wasm, filepath.Base(f))
	}
	script, err := os.ReadFile(filepath.Join(w.Dir, w.Script))
	if err != nil {
		return "", nil, err
	}
	classes := make([]string, len(w.Cfg.DO))
	for i, d := range w.Cfg.DO {
		classes[i] = d.Class
	}
	files = map[string][]byte{
		w.Script:       script,
		"entry.js":     []byte(workerd.EntryJS),
		"dply-wrap.js": []byte(workerd.WrapperJS(classes, len(w.Cfg.TailConsumers) > 0)),
	}
	for name, src := range workerd.ExtensionFiles(w.Cfg) {
		files[name] = []byte(src)
	}
	for _, f := range par.Wasm { // shipped with the rest (a pod gets its files from one Secret, so a big module hits that cap)
		if files[f], err = os.ReadFile(filepath.Join(w.Dir, f)); err != nil {
			return "", nil, err
		}
	}
	return workerd.Render(par), files, nil
}

func (p *Process) Start(w *Worker, gw Gateway) (string, error) {
	port, err := freePort()
	if err != nil {
		return "", err
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	dataDir := ""
	if len(w.Cfg.DO) > 0 {
		if dataDir, err = filepath.Abs(filepath.Join(w.DataDir, "do")); err != nil {
			return "", err
		}
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return "", err
		}
	}
	config, files, err := p.Prepare(w, gw, addr, dataDir)
	if err != nil {
		return "", err
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(w.Dir, name), src, 0o600); err != nil {
			return "", err
		}
	}
	// The config holds the token and secrets: 0600, removed once workerd has read it.
	cfgPath := filepath.Join(w.Dir, "workerd.capnp")
	if err := os.WriteFile(cfgPath, []byte(config), 0o600); err != nil {
		return "", err
	}
	defer os.Remove(cfgPath) // workerd reads the config at startup, and embeds the script
	cmd := exec.Command(p.Bin, "serve", "--experimental", filepath.Base(cfgPath))
	cmd.Dir = w.Dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")} // not the host's environment: it may hold keys
	if st, err := os.Stat(filepath.Join(w.Dir, "worker.log")); err == nil && st.Size() > 10<<20 {
		os.Truncate(filepath.Join(w.Dir, "worker.log"), 0) // ponytail: no rotation; the log restarts at 10 MB
	}
	logf, _ := os.OpenFile(filepath.Join(w.Dir, "worker.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited); logf.Close() }()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		select {
		case <-exited:
			return "", fmt.Errorf("workerd exited: see %s", filepath.Join(w.Dir, "worker.log"))
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 50*time.Millisecond); err == nil {
			c.Close()
			p.mu.Lock()
			if p.procs == nil {
				p.procs = map[*Worker]proc{}
			}
			p.procs[w] = proc{cmd, exited}
			p.mu.Unlock()
			if p.MemoryMB > 0 {
				go watchRSS(w.Name, cmd, exited, p.MemoryMB)
			}
			return addr, nil
		}
	}
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return "", fmt.Errorf("workerd did not listen in 15s")
}

func (p *Process) Stop(w *Worker) {
	p.mu.Lock()
	pr, ok := p.procs[w]
	delete(p.procs, w)
	p.mu.Unlock()
	if !ok {
		return
	}
	cmd := pr.cmd
	syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-pr.exited:
	case <-time.After(2 * time.Second):
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// hyperdrive picks each Hyperdrive binding's connection string and the guard it must pass.
// In DevMode (the CLI) wrangler's localConnectionString counts and nothing is restricted;
// otherwise only the stored secret counts and private addresses are refused unless the
// operator allowed them.
func (p *Process) hyperdrive(w *Worker, secrets map[string]string) (map[string]string, *workerd.HyperdriveGuard) {
	if len(w.Cfg.Hyperdrive) == 0 {
		return nil, nil
	}
	conns := map[string]string{}
	for _, hd := range w.Cfg.Hyperdrive {
		if p.DevMode {
			conns[hd.Binding] = hd.Local
		}
		if v := secrets["__hd_"+hd.Binding]; v != "" {
			conns[hd.Binding] = v
		}
	}
	if p.DevMode {
		return conns, nil
	}
	if p.Guard == nil {
		return conns, &workerd.HyperdriveGuard{}
	}
	return conns, p.Guard
}

// watchRSS kills the worker's process group once its resident set passes limitMB.
func watchRSS(name string, cmd *exec.Cmd, exited <-chan struct{}, limitMB int) {
	for {
		select {
		case <-exited:
			return
		case <-time.After(time.Second):
		}
		out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(cmd.Process.Pid)).Output()
		kb, _ := strconv.Atoi(strings.TrimSpace(string(out)))
		if err == nil && kb/1024 > limitMB {
			log.Printf("worker %s: %d MB resident, over --memory-mb %d: stopped", name, kb/1024, limitMB)
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			return
		}
	}
}
