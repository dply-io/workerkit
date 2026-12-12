# rust-assets

Static assets, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`[assets]` directory `./public`, binding `ASSETS`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-assets      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-assets
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET / (a file, served without waking the worker), GET /api/hello, GET /from-assets
```

## Notes

Typed: `env.assets`, a `Fetcher`.
