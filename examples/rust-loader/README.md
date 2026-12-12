# rust-loader

Worker Loader, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`[[worker_loaders]]` binding `LOADER`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-loader      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-loader
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /?x=21 -> 42
```

`GET /hello` answers `hello from a sandbox` from a loaded script, and `GET /net` loads one that calls `fetch()` and answers `blocked: ...`: the loader-sandbox demo. The scripts are fixed.

## Notes

No typed API; the binding is driven through js-sys (`get(id, () => options)`, `getEntrypoint().fetch`).
