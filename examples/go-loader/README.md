# go-loader

Worker Loader from Go: run code that arrives at runtime in its own isolate, with no network. Same API as [loader-and-stubs](../loader-and-stubs), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

Worker Loader `LOADER`.

## Build and run locally

```
workers/examples/go-loader/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-loader
```

Then `GET /run?x=21  ->  42` with the header `X-Worker: go-loader` (or the host name `go-loader.localhost`).

## Deploy it

```
workers/examples/go-loader/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-loader
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

`GET /hello` answers `hello from a sandbox` from a loaded script, and `GET /net` loads one that calls `fetch()` and answers `blocked: ...`: the loader-sandbox demo. The scripts are fixed.

## Notes

None.
