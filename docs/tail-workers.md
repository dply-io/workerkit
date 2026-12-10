# Tail Workers

```toml
tail_consumers = [{ service = "log-worker" }]      # in the producer's wrangler.toml
```

```js
// log-worker
export default {
  async tail(events, env, ctx) {
    for (const e of events) { /* e.scriptName, e.outcome, e.event, e.logs, e.exceptions */ }
  },
};
```

After every invocation of the producer (a request, a queue batch, a cron run), the host builds one tail event and hands it to the `tail()` handler of each consumer worker, waking it if it sleeps. The producer never waits for the delivery.

Event: `{scriptName, outcome ("ok" or "exception"), eventTimestamp, event: {request: {url, method}, response: {status}}` (or `{queue, batchSize}`, `{cron, scheduledTime}`), `logs: [{timestamp, level, message: [...]}]` (every `console.*` call of that invocation, kept apart per request), `exceptions: [{timestamp, name, message}]` (the error that escaped the handler), `diagnosticsChannelEvents: [], truncated: false}`.

Rules: a consumer must be a worker of the same tenant (a name of another tenant's worker is ignored); a worker does not receive its own events; delivery is best-effort (a consumer that is down loses the event, with a line in the engine log). Request headers are not included. Console collection uses `AsyncLocalStorage` (the host adds the `nodejs_als` flag when `tail_consumers` is set), so logs from `waitUntil` work that outlives the handler may be missed.

Differences: `streaming_tail_consumers` (live tail streams) is not supported; event sampling and `head_sampling_rate` are ignored; `Trace`'s `cpuTime`/`wallTime` fields are absent.

Sample: `examples/tail/{producer,consumer}`, `sh scripts/try-tail.sh`. Tests: `WORKERD_BIN=... go test ./gateway` (events arrive with logs, outcome and status; another tenant's worker gets none).
