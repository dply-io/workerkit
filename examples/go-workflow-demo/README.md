# go-workflow-demo

Workflows from Go: create a run, read its status, send it an event. Same API as [workflow-demo](../workflow-demo), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

workflow `ORDER`, KV `LOG`.

## Build and run locally

```
workers/examples/go-workflow-demo/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-workflow-demo
```

Then `GET /start ; GET /status?id=... ; GET /approve?id=...` with the header `X-Worker: go-workflow-demo` (or the host name `go-workflow-demo.localhost`).

## Deploy it

```
workers/examples/go-workflow-demo/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-workflow-demo
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

The `OrderFlow` class is JavaScript (`glue/workflow.js`, the same class as workflow-demo): a WorkflowEntrypoint cannot be defined in Go.
