# go-secrets-store

A Secrets Store secret from Go, never returned: its length and a SHA-256 fingerprint. Same API as [secrets-store](../secrets-store), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

secret `STRIPE_KEY`.

## Build and run locally

```
workers/examples/go-secrets-store/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-secrets-store
```

Then `GET /` with the header `X-Worker: go-secrets-store` (or the host name `go-secrets-store.localhost`).

## Deploy it

```
workers/examples/go-secrets-store/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-secrets-store
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Put `SECRETS_STORE__prod__stripe_key=...` in `.dev.vars` for a local run.
