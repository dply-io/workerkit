# go-env-secrets

Variables, a secret and version metadata from Go. Same API as [env-secrets](../env-secrets), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

vars, secret `API_KEY`, `[version_metadata]`.

## Build and run locally

```
workers/examples/go-env-secrets/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-env-secrets
```

Then `GET /` with the header `X-Worker: go-env-secrets` (or the host name `go-env-secrets.localhost`).

## Deploy it

```
workers/examples/go-env-secrets/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-env-secrets
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Put `API_KEY=...` in `.dev.vars` for a local run.
