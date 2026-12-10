package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dply-io/workerkit/host"
)

// status is what GET /status returns.
type status struct {
	Version string            `json:"version"`
	PID     int               `json:"pid"`
	Listen  string            `json:"listen"`
	Started string            `json:"started"`
	Apps    int               `json:"apps"`
	Awake   int               `json:"awake"`
	Limits  map[string]string `json:"limits"`
}

// adminHandler serves the operator API. /ready is open (the socket is 0600 already); everything
// else needs "Authorization: Bearer <token>" from the token file in the state dir.
func adminHandler(h *host.Host, st *status, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		s := *st
		apps := h.List("local", nil)
		s.Apps = len(apps)
		for _, a := range apps {
			if a.Awake {
				s.Awake++
			}
		}
		writeJSON(w, s)
	})
	mux.HandleFunc("GET /apps", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, h.List("local", h.Secrets)) })
	mux.HandleFunc("GET /apps/{name}/logs", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.ParseInt(r.URL.Query().Get("n"), 10, 64)
		if n <= 0 || n > 1<<20 {
			n = 64 << 10
		}
		b, ok := h.Logs("local", r.PathValue("name"), n)
		if !ok {
			http.Error(w, "no such app", 404)
			return
		}
		w.Write(b)
	})
	mux.HandleFunc("GET /apps/{name}/tail", func(w http.ResponseWriter, r *http.Request) {
		path, ok := h.LogPath("local", r.PathValue("name"))
		if !ok {
			http.Error(w, "no such app", 404)
			return
		}
		tailFile(r.Context(), w, path)
	})
	return auth(token, mux)
}

func auth(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if r.URL.Path != "/ready" && subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

// tailFile streams the last 2 KB of path, then whatever is appended, until the client leaves.
// A log that shrinks (the host truncates it at 10 MB) is read again from the start.
func tailFile(ctx context.Context, w http.ResponseWriter, path string) {
	fl, _ := w.(http.Flusher)
	var off int64 = -1
	buf := make([]byte, 32<<10)
	for {
		if st, err := os.Stat(path); err == nil {
			if off < 0 {
				off = max(st.Size()-2048, 0)
			} else if st.Size() < off {
				off = 0
			}
			if f, err := os.Open(path); err == nil {
				for {
					n, _ := f.ReadAt(buf, off)
					if n == 0 {
						break
					}
					w.Write(buf[:n])
					off += int64(n)
				}
				f.Close()
				if fl != nil {
					fl.Flush()
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func socketPath(state string) string { return filepath.Join(state, "admin.sock") }

// startAdmin writes a fresh token file and serves the operator API on <state>/admin.sock (0600).
func startAdmin(state string, h *host.Host, st *status) error {
	sock := socketPath(state)
	if len(sock) > 100 { // sun_path is 104 bytes on macOS
		return fmt.Errorf("admin socket path %s is too long for a unix socket: use a shorter --state", sock)
	}
	b := make([]byte, 32)
	rand.Read(b)
	token := hex.EncodeToString(b)
	if err := os.WriteFile(filepath.Join(state, "admin.token"), []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	os.Remove(sock) // stale from a crashed run; adminAlive was checked first
	l, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	os.Chmod(sock, 0o600)
	go func() { log.Println(http.Serve(l, adminHandler(h, st, token))) }()
	return nil
}

func adminClient(state string) *http.Client {
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socketPath(state))
	}}}
}

func adminAlive(state string) bool {
	c := adminClient(state)
	c.Timeout = time.Second
	res, err := c.Get("http://admin/ready")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == 200
}

// operator runs status, list, logs and tail against a running serve.
func operator(cmd string, args []string) {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	state := fs.String("state", stateDefault(), "state directory of the running serve (env WORKERKIT_STATE)")
	n := fs.Int("n", 0, "logs: last N bytes (default 64 KiB)")
	app, rest := "", args // the app name may sit anywhere among the flags
	if i := positional(args); i >= 0 {
		app, rest = args[i], append(append([]string{}, args[:i]...), args[i+1:]...)
	}
	fs.Parse(rest)
	path := map[string]string{"status": "/status", "list": "/apps"}[cmd]
	if cmd == "logs" || cmd == "tail" {
		if app == "" {
			log.Fatalf("usage: workerkit %s APP [--state dir]", cmd)
		}
		path = "/apps/" + app + "/" + cmd
		if cmd == "logs" && *n > 0 {
			path += "?n=" + strconv.Itoa(*n)
		}
	}
	tok, err := os.ReadFile(filepath.Join(*state, "admin.token"))
	if err != nil {
		log.Fatalf("no admin token in %s: is `workerkit serve` running with this --state?", *state)
	}
	req, _ := http.NewRequest("GET", "http://admin"+path, nil)
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	res, err := adminClient(*state).Do(req)
	if err != nil {
		log.Fatalf("cannot reach workerkit in %s: %v", *state, err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		log.Fatalf("%s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	io.Copy(os.Stdout, res.Body)
}

// positional is the index of the first argument that is not a flag or a flag's value, or -1.
func positional(args []string) int {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--state" || a == "-state" || a == "--n" || a == "-n":
			i++
		case !strings.HasPrefix(a, "-"):
			return i
		}
	}
	return -1
}
