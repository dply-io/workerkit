# go-assets-site

Static assets from Go: the worker answers its own routes and fetches files from its assets binding. Same API as [assets-site](../assets-site), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

`[assets]` with binding `ASSETS`.

## Build and run locally

```
workers/examples/go-assets-site/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-assets-site
```

Then `GET /api/hello ; GET /from-assets ; GET /about` with the header `X-Worker: go-assets-site` (or the host name `go-assets-site.localhost`).

## Deploy it

```
workers/examples/go-assets-site/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-assets-site
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

The files are `examples/assets-site/public`.
