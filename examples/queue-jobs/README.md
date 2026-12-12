# queue-jobs

A queue producer and consumer in one worker. `POST /send` puts a job on the `jobs` queue; the consumer takes jobs in batches of up to 2 and writes what it did to a KV log. A job marked `fail` is retried once and then lands on the `dead` queue, which the same worker also consumes. The page shows the log filling up live.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[[queues.producers]]` (`JOBS`) and two `[[queues.consumers]]`: `jobs` (`max_batch_size`, `max_retries`, `dead_letter_queue`) and `dead`
- `[[kv_namespaces]]` (`LOG`) for the record
- `[assets]`: the demo page, `public/index.html`

## Run it locally

```
workerkit dev workers/examples/queue-jobs
```
Open http://queue-jobs.localhost:8787/ . Without a browser, send `X-Worker: queue-jobs` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example queue-jobs --name my-queue-jobs
```

Or deploy your own copy with `workerkit deploy workers/examples/queue-jobs` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | What it does |
|---|---|
| `POST /send` with `{"n":1}` or `{"n":1,"fail":true}` | queues one job, answers `queued` |
| `POST /batch` | queues jobs 10, 11 and 12 (12 delayed 2 s), answers `queued 3` |
| `GET /log` | what the consumers did, as JSON |

```
POST /send {"n":2,"fail":true}
GET /log
-> {"dead:2":"{\"attempts\":1}","failed-attempt:2:1":"retrying"}
```

## Not covered

Reusing a job number overwrites its log line, and nothing clears the log. Batch sizes and ordering depend on timing.
