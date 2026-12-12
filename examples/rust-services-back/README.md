# rust-services-back

Service bindings, the callee, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Nothing; worker name `rs-svc-back`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-services-back      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-services-back
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
(called by rust-services-front)
```

## Notes

`fetch` is `#[event(fetch)]`; RPC methods are plain `#[wasm_bindgen]` functions (`add`, `boom`): worker-build adds every export to the generated WorkerEntrypoint. No named entrypoints or props.
