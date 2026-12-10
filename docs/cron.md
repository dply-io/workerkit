# Cron Triggers

```toml
[triggers]
crons = ["*/5 * * * *", "0 9 * * MON-FRI"]
```

Five fields, UTC: `*`, `?`, lists, ranges, steps, month and weekday names, weekday 7 = Sunday. When both day fields are restricted either may match, as in Vixie cron. Expressions are validated at deploy.

At each matching minute the host wakes the worker (if it sleeps) and runs its `scheduled(event, env, ctx)` handler: `event.cron` is the expression that matched and `event.scheduledTime` the minute. Several expressions matching one minute each run once. The worker sleeps again after the idle time.

Differences: a minute the host was down is not made up (cron is at-most-once per minute here; a missed run is logged by the absence of a record, not retried); Cloudflare's `L`, `W`, `#` extensions are not accepted; the handler runs through the worker's entry shim, which is why `scheduled()` works at all in workerd (see queues.md).

Sample: `examples/cron-ticker`, `sh scripts/try-cron.sh` (waits for the next minute). Tests: `go test ./cron`.
