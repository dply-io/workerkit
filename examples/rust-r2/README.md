# rust-r2

R2, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

R2 bucket `FILES`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-r2      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-r2
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
PUT /f/<key> (body), GET/HEAD/DELETE /f/<key>, GET /list?prefix=&delimiter=&cursor=
```

## Notes

Typed: `env.bucket`, `put().http_metadata().custom_metadata()`, `get()`, `head`, `list()`. Needs an S3 endpoint locally (`R2_S3_*`, docs/workers/r2.md); verified here against MinIO. Multipart upload has typed calls too (`create_multipart_upload`) but is not exercised.
