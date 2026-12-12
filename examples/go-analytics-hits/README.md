# go-analytics-hits

Analytics Engine from Go: one data point per request. Same API as [analytics-hits](../analytics-hits), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

Analytics Engine dataset `HITS`.

## Build and run locally

```
workers/examples/go-analytics-hits/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-analytics-hits
```

Then `GET /page/home?from=docs` with the header `X-Worker: go-analytics-hits` (or the host name `go-analytics-hits.localhost`).

## Deploy it

```
workers/examples/go-analytics-hits/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-analytics-hits
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Reading the points back is SQL over the API (scripts/try-analytics.sh).
