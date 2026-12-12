# Cron Triggers

```toml
[triggers]
crons = ["*/5 * * * *", "0 9 * * MON-FRI"]
```

Five fields, UTC: `*`, `?`, lists, ranges, steps, month and weekday names, weekday 7 = Sunday. When both day fields are restricted either may match, as in Vixie cron. Expressions are validated at deploy.

At each matching minute the host wakes the worker (if it sleeps) and runs its `scheduled(event, env, ctx)` handler: `event.cron` is the expression that matched and `event.scheduledTime` the minute. Several expressions matching one minute each run once. The worker sleeps again after the idle time.

Differences: a minute the host was down is not made up (cron is at-most-once per minute here; a missed run is logged by the absence of a record, not retried); Cloudflare's `L`, `W`, `#` extensions are not accepted; the handler runs through the worker's entry shim, which is why `scheduled()` works at all in workerd (see queues.md).

Sample: `examples/cron-ticker`, `sh scripts/try-cron.sh` (waits for the next minute). Tests: `go test ./cron`.

## Using it from a worker

```js
export default {
  async scheduled(event, env, ctx) {
    // event.cron is the expression that matched, event.scheduledTime the minute (ms)
    await env.TICKS.put(`${event.cron}@${new Date(event.scheduledTime).toISOString()}`, "ran");
  },
  async fetch(req, env) {
    const { keys } = await env.TICKS.list();
    return Response.json(keys.map((k) => k.name));
  },
};
```

That is the `cron-ticker` example: every run writes a key to KV, and `GET /` lists them.

## Writing expressions

Five fields: minute, hour, day of month, month, day of week. All times are UTC.

| Expression | Runs |
|---|---|
| `* * * * *` | every minute |
| `*/5 * * * *` | every 5 minutes |
| `0 9 * * MON-FRI` | 09:00 UTC on weekdays |
| `30 2 1 * *` | 02:30 on the first of each month |
| `0 0 * * 7` | midnight on Sunday (7 is Sunday) |

Lists (`1,15`), ranges (`1-5`), steps (`*/10`) and month and weekday names are accepted. When both day fields are restricted, a minute that matches either runs, as in Vixie cron. A bad expression is refused when you deploy, not at run time.

Several expressions can match the same minute. Each runs once, and `event.cron` tells you which.

## What to know

- **The worker sleeps between runs.** The host checks each minute, wakes the worker if needed, runs `scheduled()` and lets it sleep again after the idle time. On the hosted service a sleeping worker costs no compute.
- **At most once per minute.** If the host was down for a minute, that run is not made up. Make a job safe to skip: have it process "everything since the last run", not "this minute".
- **Keep it short.** `scheduled()` runs under the same limits as `fetch()`. For long work, send a message to a queue from `scheduled()` or start a workflow. See [queues.md](queues.md) and [workflows.md](workflows.md).
- **No `L`, `W` or `#`.** Cloudflare's extensions are not accepted.
- **Test it by hand.** `sh scripts/try-cron.sh` waits for the next real minute and shows the run.

## Try it

`sh scripts/try-cron.sh` starts `cron-ticker`, waits for the next minute and shows the tick. The hosted copy is on the [demos page](https://base.dply.io/demos). Related: [kv.md](kv.md), [queues.md](queues.md).
