# go-cache-api

The Cache API from Go: match, put (after the response, with WaitUntil), delete, default and named caches. Same API as [cache-api](../cache-api), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

`caches.default`, `caches.open`.

## Build and run locally

```
workers/examples/go-cache-api/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-cache-api
```

Then `GET /slow?n=1 twice (x-source: origin, then cache) ; DELETE /slow?n=1` with the header `X-Worker: go-cache-api` (or the host name `go-cache-api.localhost`).

## Deploy it

```
workers/examples/go-cache-api/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-cache-api
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

None.
