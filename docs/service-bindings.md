# Service bindings

```toml
[[services]]
binding = "BACK"
service = "svc-back"            # another worker of the same tenant, by deployed name
entrypoint = "Greeter"          # optional: a named WorkerEntrypoint class
props = { greeting = "bonjour" } # optional: becomes this.ctx.props in that entrypoint
```

`env.BACK.fetch(...)` calls the other worker's `fetch`; any other property is an RPC method of its (named) `WorkerEntrypoint`, with arguments and results passed by value. The callee wakes if it sleeps and the caller stays awake while it waits. `ctx.exports.Name` (your own entrypoints) works too. `ctx.props` carries the `props` of the binding that made the call.

Values that cross a binding: everything JSON can carry plus `undefined`, `Date`, `Uint8Array`/`ArrayBuffer` (arrive as `Uint8Array`), `Map`, `Set`, `bigint` and `Error` (arrive as `Error` with name and message). Errors thrown by the callee are thrown by the call.

Isolation: a binding reaches only workers of the caller's own tenant; a name that belongs to another tenant answers as if it did not exist. The callee's internal RPC route `/__dply/rpc` is unreachable from outside (the entry worker checks the host's per-start secret).

How it works: every worker's main module is a generated wrapper (`workerd.WrapperJS`) in front of yours, re-exporting your exports and routing `/__dply/rpc` to the entrypoint method. A services binding is a wrapped binding whose stub forwards through the gateway to the host, which wakes the callee and calls it.

Differences from Cloudflare: no streams, functions, `RpcTarget` objects or stubs as arguments or results (a clear error is thrown); property reads on a stub are not supported, only method calls; a named entrypoint's `fetch` cannot be called; bindings between tenants and to workers in other accounts do not exist; there is no recursion limit beyond workerd's own subrequest limit.

Sample: `examples/services/{front,back}`, `sh scripts/try-services.sh`. Tests: `WORKERD_BIN=... go test ./gateway` (fetch, RPC, props, errors, cross-tenant refusal, the internal route).
