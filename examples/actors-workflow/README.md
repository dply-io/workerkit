# actors-workflow

An order as a durable workflow. Start an order and the workflow reserves the item, sleeps while payment settles, then waits for a person to approve before shipping. Each finished step is saved, so a restart never repeats work. The page shows the steps ticking over and an Approve button when it is waiting for you. Beside it, a second actor keeps an append-only event log (a Durable Streams endpoint) that the page writes to and reads back live.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

`@workerkit/actors` + `@workerkit/workflows` (`ctx.step`, `ctx.sleep`, `ctx.queue.next`) and `@workerkit/streams` (a Durable Streams server in an actor). Bundle with `node workers/js/bundle.mjs actors-workflow`. The worker also has `GET /wait?ms=` (used by the live test to wait without a client timer).

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/actors-workflow
# then open http://actors-workflow.localhost:8787/   (or send the header  X-Worker: actors-workflow  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/actors-workflow
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `POST /actors/order/%5B%22o1%22%5D/action/start`
```
{"args":[{"item":"book"}]}
-> {"ok":true,"value":{"status":"waiting","waits":[{"timer":1797034346087,"id":"settle"}]}}
```
- `POST /actors/order/%5B%22o1%22%5D/action/status`
```
{"args":[]}
-> {"ok":true,"value":{"status":"waiting","waits":[{"queue":["approve"]},{"timer":1797034946094,"id":"approve"}]}}
```
- `POST /actors/order/%5B%22o1%22%5D/queue/approve`
```
{"body":{"by":"ann"}}
-> {"ok":true,"value":null}
```
- `POST /actors/order/%5B%22o1%22%5D/action/result`
```
{"args":[]}
-> {"ok":true,"value":{"status":"completed","value":{"shipped":"book","by":"ann"}}}
```
- `POST /actors/log/%5B%22o1%22%5D/action/create`
```
{"args":[]}
-> {"ok":true,"value":true}   (create the stream once, before appending)
```
- `POST /actors/log/%5B%22o1%22%5D/request/`
```
(Content-Type: text/plain)  order started\n
-> 204 No Content, header Stream-Next-Offset: 0000000000000001
```
- `GET /actors/log/%5B%22o1%22%5D/request/?offset=-1`
```
-> 200 text/plain: order started
```

## Not covered

The page polls once a second rather than long-polling the stream; there is no cancel or reject path (an order not approved within 10 minutes is cancelled by the workflow).
