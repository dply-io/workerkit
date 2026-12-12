# dispatch

A platform in miniature. `dispatch-platform` reads the first path segment as a customer name and runs that customer's own worker, through a dispatch namespace. `customers--acme` and `customers--bob` are ordinary workers; an unknown customer gets a 404.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[[dispatch_namespaces]]` (`DISPATCHER`, namespace `customers`): `env.DISPATCHER.get("acme")` reaches the worker `customers--acme`
- `[assets]` on `dispatch-platform` for the page

## Run it locally

```
workerkit serve workers/examples/dispatch
```
(`serve`, not `dev`: the folder holds several workers and all of them start.) Open http://dispatch-platform.localhost:8787/ , the entry worker. Without a browser, send `X-Worker: dispatch-platform` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example dispatch --name my-dispatch
```

Or deploy your own copy with `workerkit deploy workers/examples/dispatch` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | Answer |
|---|---|
| `GET /acme/pricing` | `hello from acme, you asked for /pricing` |
| `GET /bob/x` | `hello from bob, you asked for /x` |
| `GET /nobody/x` | `404 Worker not found.` |

## Not covered

Per-customer limits, tags or outbound rules; this only shows routing by name. See [docs/workers/dispatch-namespaces.md](../../../docs/workers/dispatch-namespaces.md).
