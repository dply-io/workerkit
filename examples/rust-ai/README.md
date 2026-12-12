# rust-ai

Workers AI, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`[ai]` binding `AI`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-ai      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-ai
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /chat?q=hi, GET /embed?q=a,b
```

## Notes

Typed: `env.ai`, `Ai::run`. Locally the host needs `AI_BASE_URL` (an OpenAI-compatible server; verified here against a stand-in), plus `AI_EMBEDDING_MODEL` for embeddings. `Ai::run_bytes` streams binary output.
