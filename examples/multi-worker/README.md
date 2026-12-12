# multi-worker

Three workers that work together: `mw-api` (the page) calls `mw-store` over RPC, queues tasks that `mw-store` consumes, and runs an order workflow whose last step calls a named entrypoint of `mw-notify`.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- service bindings: `STORE` (default entrypoint) and `MAILER` (named entrypoint `Mailer` with `props`)
- a queue (`TASKS` producer in `mw-api`, consumer in `mw-store`) and KV
- a Workflow (`Order`: step, sleep, step)
- `[assets]` on `mw-api` for the page

## Run it locally

```
workerkit serve workers/examples/multi-worker
```
(`serve`, not `dev`: the folder holds several workers and all of them start.) Open http://mw-api.localhost:8787/ , the entry worker. Without a browser, send `X-Worker: mw-api` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example multi-worker --name my-multi-worker
```

Or deploy your own copy with `workerkit deploy workers/examples/multi-worker` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | What it does |
|---|---|
| `POST /task` with `{"n":4}` | queues a task, `queued`; `mw-store` writes `task:4` = 8 |
| `GET /results` | `{"task:4":"8"}`, via `STORE.results()` |
| `POST /order` | starts the workflow: `{"id":"..."}` |
| `GET /order?id=...` | status; when `complete`, `output.mail` is `mail from orders@example.com to ann@example.com: order ...: $15` |

## Not covered

A Durable Object or Workflow class living in a different worker than its binding (`script_name`) is not supported. Dispatch namespaces have their own example (`dispatch`).
