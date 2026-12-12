# go-queue-jobs

A queue producer and consumer (with retries and a dead-letter queue) in one Go worker. Same API as [queue-jobs](../queue-jobs), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

queue producer `JOBS`, consumers, KV `LOG`.

## Build and run locally

```
workers/examples/go-queue-jobs/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-queue-jobs
```

Then `POST /send {"n":1} ; POST /send {"n":2,"fail":true} ; GET /log` with the header `X-Worker: go-queue-jobs` (or the host name `go-queue-jobs.localhost`).

## Deploy it

```
workers/examples/go-queue-jobs/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-queue-jobs
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Uses its own queue names (`go-jobs`, `go-dead`) so it can run beside queue-jobs.
