# workflow-demo

A Workflow you can watch. Start an order and the workflow prices it, charges a card (the first two attempts fail on purpose and are retried automatically), sleeps three seconds while the bank settles, then waits up to a minute for an approval event before shipping. Finished steps are remembered, so after a restart they never run twice. The page shows the steps, Approve and Reject buttons, and how many times each step's code really ran.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

Workflows (`WorkflowEntrypoint`, `step.do` with retries, `step.sleep`, `step.waitForEvent`, `NonRetryableError`) bound as `ORDER`, plus a KV namespace `LOG` used as a shared run counter. Plain JS (`src/index.js`); the page is `public/index.html`.

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/workflow-demo
# then open http://workflow-demo.localhost:8787/   (or send the header  X-Worker: workflow-demo  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/workflow-demo
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `GET /start`
```
-> {"id":"demo-1797034358010"}
```
- `GET /status?id=demo-1797034358010`
```
-> {"status":"waiting"}   (later {"status":"complete","output":{...}})
```
- `GET /approve?id=demo-1797034358010`
```
-> sent   (add &no to reject)
```
- `GET /log`
```
-> {"ran:charge":"3","ran:price":"1","ran:ship":"1"}
```

## Not covered

The step counters are global to the worker's KV, not per order (the page subtracts the value at start). Approval is recorded as "tom" by the worker. No listing of past instances.
