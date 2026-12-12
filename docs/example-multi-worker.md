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

## How the pieces connect

```
browser -> mw-api  --RPC (STORE)-----------> mw-store   results()
                   --queue (TASKS)---------> mw-store   consumer writes task:N = 2N to KV
                   --workflow (ORDER)------> step, sleep, step
                                               \--named entrypoint (MAILER) -> mw-notify   Mailer.send(to, subject)
```

- `mw-api` holds the service bindings, the queue producer and the workflow, and serves the demo page from `[assets]`.
- `mw-store` is the queue consumer and answers `results()` by RPC. The task `{"n":4}` becomes `task:4` = `8` in KV.
- `mw-notify` exports a `Mailer` entrypoint. `mw-api` binds to it by name and passes `props`, which the entrypoint reads from `ctx.props.from`.

The entry worker's bindings look like this:

```toml
name = "mw-api"

[[services]]
binding = "STORE"
service = "mw-store"

[[services]]
binding = "MAILER"
service = "mw-notify"
entrypoint = "Mailer"
props = { from = "orders@example.com" }

[[queues.producers]]
binding = "TASKS"
queue = "mw-tasks"

[[workflows]]
name = "mw-order"
binding = "ORDER"
class_name = "Order"
```

## Run it

```
workerkit serve examples/multi-worker
# open http://mw-api.localhost:8787/, or send  X-Worker: mw-api  to http://127.0.0.1:8787/
```

Use `serve` and not `dev`: the folder holds several workers and all of them must start. You need a `workerd` binary (`WORKERD_BIN`, or `workerd` on `PATH`).

To deploy a copy to dply base: `DPLY_TOKEN=<api token> workerkit deploy --example multi-worker --name my-multi-worker`. A multi-worker example deploys with `--example`. See [deploy.md](deploy.md).

## What to notice

- **Workers are separate deploys.** Each has its own code, bindings and sleep timer. `mw-store` can be asleep while `mw-api` answers.
- **A message wakes the consumer.** Queued tasks wake `mw-store` even when nobody called it.
- **The workflow outlives the request.** `POST /order` returns an id at once, and `GET /order?id=` shows `complete` after the sleep step.
- **Props carry config.** `MAILER`'s `from` address is set in the binding, not in `mw-notify`.

Related pages: [service-bindings.md](service-bindings.md), [queues.md](queues.md), [workflows.md](workflows.md), [dispatch-namespaces.md](dispatch-namespaces.md). The live copy is `mw-api` on the [demos page](https://base.dply.io/demos).
