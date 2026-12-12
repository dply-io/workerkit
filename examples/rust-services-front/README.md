# rust-services-front

Service bindings, the caller, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Service binding `BACK` to `rs-svc-back`. Run with rust-services-back.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-services-front      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-services-front
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /fetch, GET /add -> {"sum":42.0}, GET /boom -> caught: boom from rs-svc-back
```

## Notes

Typed: `env.service`, `Fetcher::fetch`. RPC has no typed client: the example calls the stub's methods through js-sys.
