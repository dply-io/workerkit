# services

Two workers calling each other through service bindings. `svc-front` (the page) calls `svc-back` by plain `fetch`, by RPC method calls (numbers, dates, bytes, maps), through a named entrypoint that receives props from front's config, and shows an error thrown across the binding.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[[services]]` bindings `BACK` (default entrypoint) and `GREETER` (entrypoint `Greeter`, `props`)
- `WorkerEntrypoint` RPC and `ctx.exports`
- `[assets]` on `svc-front` for the page

## Run it locally

```
workerkit serve workers/examples/services
```
(`serve`, not `dev`: the folder holds several workers and all of them start.) Open http://svc-front.localhost:8787/ , the entry worker. Without a browser, send `X-Worker: svc-front` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example services --name my-services
```

Or deploy your own copy with `workerkit deploy workers/examples/services` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

All `GET` on `svc-front`:

| Path | What it does |
|---|---|
| `/fetch` | `BACK.fetch()`: `back says hi to /some/path` |
| `/add` | RPC `BACK.add(2, 40)`: `{"sum":42}` |
| `/types` | RPC with a Date, bytes and `undefined`: `{"weekday":2,"length":3,"nothing":true,"map":[["k",1]]}` |
| `/greet` | named entrypoint with props: `bonjour, tom` |
| `/exports` | `ctx.exports.Local`: `local entrypoint says hi to tom` |
| `/boom` | back throws: `caught: boom from svc-back` |

## Not covered

Cross-account bindings and bindings to Durable Object classes in another worker ([docs/workers/compare.md](../../../docs/workers/compare.md)).
