# tail

A tail worker. `tail-producer` logs and answers requests; after each invocation the host hands a tail event (outcome, request, status, console logs, exceptions) to `tail-consumer`'s `tail()` handler, which stores it in KV. The page makes good and failing requests and lists the events.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `tail_consumers = [{ service = "tail-consumer" }]` on the producer
- `tail()` and KV on the consumer
- a service binding `CONSUMER` on the producer, so `GET /events` can show what the consumer recorded
- `[assets]` on `tail-producer` for the page

## Run it locally

```
workerkit serve workers/examples/tail
```
(`serve`, not `dev`: the folder holds several workers and all of them start.) Open http://tail-producer.localhost:8787/ , the entry worker. Without a browser, send `X-Worker: tail-producer` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example tail --name my-tail
```

Or deploy your own copy with `workerkit deploy workers/examples/tail` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request on `tail-producer` | What it does |
|---|---|
| `GET /hello` | logs two lines, answers `ok` |
| `GET /boom` | throws; answers 500 and the event records the exception |
| `GET /events` | the consumer's recorded events (this call is itself tailed; the page hides those) |

```
GET /events
-> [{"script":"tail-producer","outcome":"ok","url":"http://.../hello","status":200,"logs":["log: handling /hello","warn: a warning {\"path\":\"/hello\"}"],"exceptions":[]}]
```

## Not covered

Live tail streams (`streaming_tail_consumers`) and sampling. Delivery is best effort. See [docs/workers/tail-workers.md](../../../docs/workers/tail-workers.md).
