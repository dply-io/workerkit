# rust-tail-producer

Tail Workers, the producer, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`tail_consumers` to `tail-consumer`: the JS example in examples/tail/consumer, or the Rust one in examples/rust-tail-consumer (run either with this).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-tail-producer      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-tail-producer
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /x, then GET the consumer: its event has `rust producer saw /x`
```

## Notes

A Rust worker can be traced like any other. It can also be the consumer: see rust-tail-consumer.
