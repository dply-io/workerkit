# go-kv

A Worker written in Go. Each request reads a number from a KV namespace, adds one and writes it back, from Go code that simply blocks on the binding (`kv.Get`, `kv.Put`): the SDK in [`sdk/go/worker`](../../sdk/go/worker) awaits the JS promise on a goroutine. Standard Go toolchain, standard library only, no TinyGo.

## Uses

KV namespace `KV`, variable `GREETING`.

## Build and run locally

```
workers/examples/go-kv/build.sh
workerkit dev workers/examples/go-kv            # picks up .dist/go.wasm next to main
wget -qO- --header 'X-Worker: go-kv' http://127.0.0.1:8787/
```

`GET /` counts and answers `hi 3 (from Go)`, `GET /keys` lists the KV keys, `DELETE /` resets, `GET /slow?ms=200` sleeps (timers and context timeouts work, and overlapping requests run in parallel: see the shim).

## Deploy it

```
workers/examples/go-kv/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-kv
```

`workerkit deploy` sends every `*.wasm` next to `main` as a precompiled module. It is not in the built-in example list (`--example`), because that list is embedded in the binary and the wasm is never committed.

## How it works

`GOOS=js GOARCH=wasm` builds `go.wasm`; `build.sh` joins Go's own `wasm_exec.js` (from `$(go env GOROOT)/lib/wasm`, unpatched) and the SDK's `shim.js` into `.dist/worker.js`. workerd will not compile wasm from bytes, so the shim imports `./go.wasm` as a precompiled module; Go starts on the first request and stays resident.

## Measured (M-series Mac, workerd 1.20261203.1)

| | go-kv | kv-counter (JS) |
|---|---|---|
| module | 3.5 MB wasm (1.0 MB gzipped) | 11 KB |
| first request after a cold workerd start | about 60 ms | about 30 ms |
| warm request | 2.5 ms | 1.5 ms |

## Not covered

No cancellation when a client disconnects.
