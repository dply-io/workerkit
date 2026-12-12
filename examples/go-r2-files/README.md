# go-r2-files

An R2 bucket from Go: put, get with Range, head, delete, list with prefix and delimiter, multipart upload. Same API as [r2-files](../r2-files), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

R2 bucket `FILES`.

## Build and run locally

```
workers/examples/go-r2-files/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-r2-files
```

Then `PUT /f/demo/a.txt -d hello ; GET /f/demo/a.txt ; GET /list?prefix=demo/` with the header `X-Worker: go-r2-files` (or the host name `go-r2-files.localhost`).

## Deploy it

```
workers/examples/go-r2-files/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-r2-files
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Needs an S3 endpoint: `R2_S3_ENDPOINT`, `R2_S3_BUCKET`, `R2_S3_ACCESS_KEY`, `R2_S3_SECRET_KEY` (see scripts/try-r2.sh; MinIO works). Bodies are buffered in memory.
