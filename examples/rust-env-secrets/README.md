# rust-env-secrets

Variables, secrets and version metadata, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`[vars]`, a secret from `.dev.vars` (`API_KEY=...`), `[version_metadata]`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-env-secrets      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-env-secrets
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET / -> {"greeting":"hello","features":["a","b"],"apiKeyLength":null,"version":{...}}
```

## Notes

Typed: `env.var`, `env.secret`, `WorkerVersionMetadata` (`env.get_binding`). The secret is reported by length only.
