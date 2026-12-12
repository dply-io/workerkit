# go-cron-ticker

A Cron Trigger handler in Go: every minute and every two. Same API as [cron-ticker](../cron-ticker), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

cron triggers, KV `TICKS`.

## Build and run locally

```
workers/examples/go-cron-ticker/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-cron-ticker
```

Then `GET /` with the header `X-Worker: go-cron-ticker` (or the host name `go-cron-ticker.localhost`).

## Deploy it

```
workers/examples/go-cron-ticker/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-cron-ticker
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Runs at minute boundaries: wait up to a minute (scripts/try-cron.sh shows how), then GET /.
