# go-wasm-worker

A Go program running inside a Worker. The Go code is compiled to WebAssembly (WASI reactor, standard Go toolchain, no TinyGo), and a small JavaScript shim loads it and calls it on each request. Send it some text and it answers with the SHA-256, word count and the three most common words, computed by Go.

## Prerequisites

Go 1.24 or newer (for `go:wasmexport`) and a `workerd` binary in `WORKERD_BIN`. `run.sh` starts bare workerd; `workerkit serve` and `deploy` can now load a precompiled `.wasm` next to `main` too (see [go-kv](../go-kv), which also does I/O).

## Run

```
cd workers/examples/go-wasm-worker
PORT=8095 sh run.sh &          # PORT defaults to 18095
python3 - <<'PY'
import urllib.request as u
print(u.urlopen(u.Request("http://127.0.0.1:8095/", data=b'{"text":"the cat and the hat and the bat"}', method="POST")).read().decode())
PY
```

Or `wget -qO- --post-data '{"text":"a b a"}' http://127.0.0.1:8095/`. A GET answers with a one-line hint.

## Output (real run)

```
Listening on http://127.0.0.1:18720
{"runtime":"go/wasip1","sha256":"2c3804809e38c905fe852e10434800faf4c6b47f1d4faed9982687ee6187b294","top":["the","and","bat"],"words":8}
```

## Deploy

Needs a wrangler.toml and a bundled shim to deploy; [go-kv](../go-kv) shows the layout. See [docs/workers/sdk-go.md](../../../docs/workers/sdk-go.md).

## Not covered

Concurrency inside the wasm module (one call at a time), and any I/O from Go: the shim gives it a clock and random bytes only.
