package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Static assets are served by the host itself, before the worker is considered: a request
// for a file never wakes a sleeping worker. They live in <Dir>/assets, written at deploy
// time. A request with no matching file goes to the worker, or answers 404 for a worker
// that is assets only (no main).

const (
	maxAssetFiles = 20000
	maxAssetSize  = 25 << 20
)

// writeAssets stores uploaded files (request path -> content) under dir. Paths are
// sanitized: nothing may escape dir.
func writeAssets(dir string, files map[string][]byte) error {
	if len(files) > maxAssetFiles {
		return fmt.Errorf("too many assets (%d, limit %d)", len(files), maxAssetFiles)
	}
	for p, data := range files {
		clean := path.Clean("/" + p)
		if clean == "/" || strings.Contains(p, "\x00") || strings.Contains(p, "..") {
			return fmt.Errorf("bad asset path %q", p)
		}
		if len(data) > maxAssetSize {
			return fmt.Errorf("asset %s is larger than 25 MiB", p)
		}
		dst := filepath.Join(dir, filepath.FromSlash(clean))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func (w *Worker) assetDir() string { return filepath.Join(w.Dir, "assets") }

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// assetFor maps a request path to a file under root according to html_handling.
// redirect is set when the canonical URL differs from the requested one.
func assetFor(root, reqPath, mode string) (file, redirect string) {
	if mode == "" {
		mode = "auto-trailing-slash"
	}
	p := path.Clean("/" + reqPath)
	slash := strings.HasSuffix(reqPath, "/") && p != "/"
	at := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	if base := path.Base(p); strings.HasPrefix(base, "_") && (base == "_headers" || base == "_redirects") {
		return "", ""
	}
	if mode == "none" {
		if !slash && p != "/" && isFile(at(p)) {
			return at(p), ""
		}
		return "", ""
	}
	index := at(path.Join(p, "index.html"))
	switch {
	case p == "/":
		if isFile(index) {
			return index, ""
		}
	case slash: // /dir/
		if isFile(index) {
			if mode == "drop-trailing-slash" {
				return "", p
			}
			return index, ""
		}
		if isFile(at(p + ".html")) {
			if mode == "force-trailing-slash" {
				return at(p + ".html"), ""
			}
			return "", p
		}
	default: // /name
		if isFile(at(p)) {
			return at(p), ""
		}
		if isFile(at(p + ".html")) {
			if mode == "force-trailing-slash" {
				return "", p + "/"
			}
			return at(p + ".html"), ""
		}
		if isFile(index) {
			if mode == "drop-trailing-slash" {
				return index, ""
			}
			return "", p + "/"
		}
	}
	return "", ""
}

// serveAsset answers r from the worker's assets and reports whether it did. With
// notFound set, a miss is answered per not_found_handling (the ASSETS binding does that;
// the front door leaves misses to the worker unless the worker has no code of its own).
func (h *Host) serveAsset(w *Worker, rw http.ResponseWriter, r *http.Request, notFound bool) bool {
	a := w.Cfg.Assets
	root := w.assetDir()
	if r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	if to, status, ok := matchRedirect(root, r.URL.Path); ok {
		http.Redirect(rw, r, to, status)
		return true
	}
	file, redirect := assetFor(root, r.URL.Path, a.HTML)
	status := 200
	if file == "" && redirect == "" {
		switch a.NotFound {
		case "single-page-application":
			if wantsHTML(r) {
				file = filepath.Join(root, "index.html")
			}
		case "404-page":
			for d := path.Dir(path.Clean("/" + r.URL.Path)); ; d = path.Dir(d) {
				if f := filepath.Join(root, filepath.FromSlash(d), "404.html"); isFile(f) {
					file, status = f, 404
					break
				}
				if d == "/" {
					break
				}
			}
			if file == "" {
				http.NotFound(rw, r) // 404-page mode answers misses itself even without a 404.html
				return true
			}
		}
		if file == "" || !isFile(file) {
			if notFound || w.Cfg.Main == "" { // the binding, or a worker without code, answers 404
				http.NotFound(rw, r)
				return true
			}
			return false // the worker's turn
		}
	}
	if redirect != "" {
		if r.URL.RawQuery != "" {
			redirect += "?" + r.URL.RawQuery
		}
		http.Redirect(rw, r, redirect, http.StatusTemporaryRedirect)
		return true
	}
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	sum := sha256.New()
	io.Copy(sum, f)
	f.Seek(0, 0)
	etag := `"` + hex.EncodeToString(sum.Sum(nil)[:8]) + `"`
	hd := rw.Header()
	hd.Set("ETag", etag)
	hd.Set("Cache-Control", "public, max-age=0, must-revalidate")
	if ct := mime.TypeByExtension(filepath.Ext(file)); ct != "" {
		hd.Set("Content-Type", ct)
	}
	applyHeaders(root, r.URL.Path, hd)
	if status != 200 {
		rw.WriteHeader(status)
		if r.Method != "HEAD" {
			io.Copy(rw, f)
		}
		return true
	}
	http.ServeContent(rw, r, "", time.Time{}, f)
	return true
}

func wantsHTML(r *http.Request) bool {
	return r.Header.Get("Sec-Fetch-Mode") == "navigate" || strings.Contains(r.Header.Get("Accept"), "text/html")
}

// applyHeaders adds the headers of a matching _headers file ("/path/*" lines followed by
// indented "Name: value" lines).
func applyHeaders(root, reqPath string, hd http.Header) {
	b, err := os.ReadFile(filepath.Join(root, "_headers"))
	if err != nil {
		return
	}
	match := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			match = globMatch(strings.TrimSpace(line), reqPath)
			continue
		}
		if k, v, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && match {
			hd.Set(strings.TrimSpace(k), strings.TrimSpace(v)) // ponytail: one value per name, a later line wins
		}
	}
}

// matchRedirect reads _redirects: "from to [status]", from may end in * (the rest is :splat in to).
func matchRedirect(root, reqPath string) (to string, status int, ok bool) {
	b, err := os.ReadFile(filepath.Join(root, "_redirects"))
	if err != nil {
		return "", 0, false
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if !globMatch(f[0], reqPath) {
			continue
		}
		to = f[1]
		if strings.HasSuffix(f[0], "*") {
			to = strings.ReplaceAll(to, ":splat", strings.TrimPrefix(reqPath, strings.TrimSuffix(f[0], "*")))
		}
		status = 302
		if len(f) > 2 {
			fmt.Sscanf(f[2], "%d", &status)
		}
		if status != 200 && (status < 300 || status > 399) {
			continue
		}
		if u, err := url.Parse(to); err != nil || (u.Host != "" && u.Scheme == "") {
			continue
		}
		return to, status, true
	}
	return "", 0, false
}

// globMatch matches a _headers/_redirects pattern: * matches anything (also slashes), nothing else is special.
func globMatch(pat, s string) bool {
	if i := strings.Index(pat, "*"); i >= 0 {
		return strings.HasPrefix(s, pat[:i]) && strings.HasSuffix(s, pat[i+1:]) && len(s) >= len(pat)-1
	}
	return pat == s
}

// AssetsHandler is the gateway service behind env.ASSETS (X-Worker-Name is the calling
// worker, injected by workerd): it answers from the worker's own assets, with
// not_found_handling applied.
func (h *Host) AssetsHandler() http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		h.mu.Lock()
		w := h.workers[r.Header.Get("X-Worker-Name")]
		h.mu.Unlock()
		if !ok || w == nil || w.Tenant != tenant || w.Cfg.Assets == nil {
			http.Error(rw, "no assets", http.StatusNotFound)
			return
		}
		if !h.serveAsset(w, rw, r, true) {
			http.NotFound(rw, r)
		}
	})
}
