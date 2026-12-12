# go-ratelimit-api

A rate limit binding from Go: 3 requests per key per minute, then 429. Same API as [ratelimit-api](../ratelimit-api), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

rate limit `LIMITER`.

## Build and run locally

```
workers/examples/go-ratelimit-api/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-ratelimit-api
```

Then `GET /?key=a four times` with the header `X-Worker: go-ratelimit-api` (or the host name `go-ratelimit-api.localhost`).

## Deploy it

```
workers/examples/go-ratelimit-api/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-ratelimit-api
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

None.
