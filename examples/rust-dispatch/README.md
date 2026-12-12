# rust-dispatch

Dispatch namespaces, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Dispatch namespace `DISPATCHER` (`customers`). Run with examples/dispatch/acme and bob.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-dispatch      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-dispatch
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /acme/index, GET /bob/pricing
```

## Notes

Typed: `env.dynamic_dispatcher`, `get(name)`, a `Fetcher`.
