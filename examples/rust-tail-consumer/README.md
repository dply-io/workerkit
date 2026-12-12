# rust-tail-consumer

A Tail Worker written in Rust (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`tail()`: an exported `#[wasm_bindgen] pub fn tail(events: JsValue)`. workers-rs has no `#[event(tail)]`, but worker-build installs every exported function on the default entrypoint, so this one is the tail handler.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-tail-consumer
workerkit dev workers/examples/rust-tail-producer workers/examples/rust-tail-consumer
```

## Try it

```
GET /x on rust-tail-producer, then GET / here: the event has script rs-tail-producer and `rust producer saw /x`
```

## Notes

The events are kept in the isolate's memory: an exported function has no access to bindings, so there is no KV write like the JS consumer's.
