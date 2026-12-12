package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dply-io/workerkit/config"
)

// deployBody builds the PUT /workers/{name} body for a project: its wrangler file, the already
// bundled script that `main` points at, and the [assets] directory when there is one.
func deployBody(cfgFile string) (name string, body map[string]any, err error) {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return "", nil, err
	}
	dir := filepath.Dir(cfgFile)
	text, err := os.ReadFile(cfgFile)
	if err != nil {
		return "", nil, err
	}
	body = map[string]any{"wrangler": string(text), "script": ""}
	if filepath.Base(cfgFile) != "wrangler.toml" {
		body["wrangler_file"] = filepath.Base(cfgFile)
	}
	if cfg.Main != "" {
		s, err := os.ReadFile(filepath.Join(dir, cfg.Main))
		if err != nil {
			return "", nil, fmt.Errorf("%w (main must be the bundled module: run `npx wrangler deploy --dry-run --outdir dist` and point main at dist/index.js)", err)
		}
		body["script"] = string(s)
		if mods := readWasm(filepath.Join(dir, filepath.Dir(cfg.Main))); len(mods) > 0 {
			enc := map[string]string{}
			for f, b := range mods {
				enc[f] = base64.StdEncoding.EncodeToString(b)
			}
			body["modules"] = enc
		}
	}
	if cfg.Assets != nil && cfg.Assets.Directory != "" {
		files, err := readAssets(filepath.Join(dir, cfg.Assets.Directory))
		if err != nil {
			return "", nil, err
		}
		enc := map[string]string{}
		for p, b := range files {
			enc[p] = base64.StdEncoding.EncodeToString(b)
		}
		body["assets"] = enc
	}
	return cfg.Name, body, nil
}

// deploy sends a project, or a bundled example, to dply base: workerkit deploy [DIR] [--name N] [--example E].
// The token comes from DPLY_TOKEN (Settings, API tokens), the API from DPLY_BASE.
func deploy(args []string) {
	fs := flag.NewFlagSet("deploy", flag.ExitOnError)
	base := fs.String("base", envOr("DPLY_BASE", "https://base.dply.io/api"), "dply base API URL (env DPLY_BASE)")
	name := fs.String("name", "", "worker name (default: name in the wrangler file)")
	example := fs.String("example", "", "deploy a bundled example instead of a directory")
	dir := "."
	if i := positional(args); i >= 0 {
		dir, args = args[i], append(append([]string{}, args[:i]...), args[i+1:]...)
	}
	fs.Parse(args)
	tok := os.Getenv("DPLY_TOKEN")
	if tok == "" {
		fatal("set DPLY_TOKEN to an API token (dashboard: Settings, API tokens)")
	}
	var body map[string]any
	if *example != "" {
		if *name == "" {
			*name = *example
		}
		body = map[string]any{"example": *example}
	} else {
		cfgFile := dir
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			cfgFile = findConfig(dir)
		}
		if cfgFile == "" {
			fatal("no wrangler.toml, wrangler.json or wrangler.jsonc in " + dir)
		}
		n, b, err := deployBody(cfgFile)
		if err != nil {
			fatal(err.Error())
		}
		body = b
		if *name == "" {
			*name = n
		}
	}
	out, err := putWorker(http.DefaultClient, *base, tok, *name, body)
	if err != nil {
		fatal(err.Error())
	}
	fmt.Println(out)
}

func putWorker(c *http.Client, base, tok, name string, body map[string]any) (string, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("PUT", strings.TrimSuffix(base, "/")+"/workers/"+name, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	cl := *c
	cl.Timeout = 2 * time.Minute
	res, err := cl.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		return "", fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func fatal(m string) {
	fmt.Fprintln(os.Stderr, "workerkit deploy:", m)
	os.Exit(1)
}

// readWasm returns the precompiled .wasm files in dir (next to the worker's main script) by file name:
// the script imports them (`import mod from "./go.wasm"`) and workerd cannot compile wasm at runtime.
func readWasm(dir string) map[string][]byte {
	files, _ := filepath.Glob(filepath.Join(dir, "*.wasm"))
	out := map[string][]byte{}
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil {
			out[filepath.Base(f)] = b
		}
	}
	return out
}
