# Example: multi-worker

Three workers deployed together (`workerkit serve examples/multi-worker`, entry `mw-api`):

- `mw-api`: HTTP entry, and a demo page at `/` (queue a task, place an order, watch both finish; see `examples/multi-worker/README.md`). Service binding `STORE` (default entrypoint of `mw-store`, RPC), service binding `MAILER` (named entrypoint `Mailer` of `mw-notify`, with props), queue producer `TASKS`, and the Workflow `Order`.
- `mw-store`: consumes the queue `mw-tasks` (writes `task:N` = 2N to KV) and answers `results()` over RPC.
- `mw-notify`: `Mailer.send(to, subject)`, using `ctx.props.from`.

```
POST /task {"n":4}   then   GET /results        -> {"task:4":"8"}
POST /order          then   GET /order?id=...    -> status complete, output.mail = "mail from orders@example.com to ann@example.com: ..."
```

Not covered: a Durable Object or Workflow class living in a different worker than its binding (`script_name`), which workerkit does not support ([compare.md](compare.md)). Dispatch namespaces have their own example (`dispatch`). Checked by `node scripts/conformance.mjs multi-worker`.
