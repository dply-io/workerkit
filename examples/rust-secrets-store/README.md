# rust-secrets-store

Secrets Store, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Secrets Store binding `STRIPE_KEY`. Locally put `SECRETS_STORE__prod__stripe_key=...` in `.dev.vars`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-secrets-store      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-secrets-store
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET / -> {"binding":"STRIPE_KEY","length":14,"hash_prefix":"58a5e18e"}
```

## Notes

Typed: `env.secret_store`, `get`. The SHA-256 uses `crypto.subtle` through js-sys.
