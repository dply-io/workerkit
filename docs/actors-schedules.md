# Schedules, cron and alarms

An actor can run its own actions later or on a repeat. All timers of an actor live in one table (`_wk_timers`) and share the Durable Object's single alarm: the runtime sets the alarm to the earliest due time. Do not call `storage.setAlarm` yourself in a worker that uses actors; you would replace the runtime's alarm.

The sample is the `reminders` actor of `examples/actors-guide`.

```js
const reminders = actor({
  state: { fired: [], ticks: 0 },
  onWake: (c) => c.cron.every(1000, "tick"), // re-registering by action name replaces it, so every wake is safe
  actions: {
    remindIn(c, ms, text) { return c.schedule.after(ms, "fire", text); },
    cancel(c, id) { c.schedule.cancel(id); },
    fire(c, text) { c.state.fired.push(text); },
    tick(c) { c.state.ticks++; },
    stopTicks(c) { c.cron.clear("tick"); },
    nightly(c) { c.cron.set("0 3 * * *", "fire", "nightly"); return c.sql.exec("SELECT at FROM _wk_timers WHERE ckey = 'cron:fire'").toArray()[0]?.at ?? null; },
    status: (c) => ({ fired: c.state.fired, ticks: c.state.ticks }),
  },
});
```

## One-shot timers

| Call | Meaning |
|---|---|
| `c.schedule.after(ms, action, ...args)` | run `action(c, ...args)` in `ms` milliseconds |
| `c.schedule.at(timestamp, action, ...args)` | the same at a time (epoch ms, or a `Date`) |
| `c.schedule.cancel(id)` | remove a timer; the id is what `after` and `at` returned |

The action runs as a normal action with the actor's context, and state changes are saved when it ends. An action named like `__tick` is allowed as a timer target and cannot be called from outside. A timer survives the worker sleeping: the host wakes the worker when the alarm is due (see [durable-objects.md](durable-objects.md)).

A one-shot timer is deleted before it runs. If its action throws, the error is logged (`timer <action> failed`) and the timer is not retried. If you need retries, use a [workflow](actors-workflows.md).

## Repeating timers

| Call | Meaning |
|---|---|
| `c.cron.every(ms, action, ...args)` | run every `ms` milliseconds, first run `ms` from now |
| `c.cron.set(expression, action, ...args)` | run on a 5-field cron expression, UTC |
| `c.cron.clear(action)` | stop the repeating timer for that action |

There is one repeating timer per action name: calling `every` or `set` again for the same action replaces the old timer instead of adding a second. That makes it safe to register in `onWake`, as the sample does with `c.cron.every(1000, "tick")`. The cost is that each wake restarts the interval (the next run is `ms` after the wake), so on an actor that wakes often a long interval may never fire. For long intervals register once, in `onCreate`.

`every` runs the next time from when the previous run started, so a missed run (the worker was asleep and the alarm late) is not made up: you get one run, then the interval continues.

### Cron expressions

`minute hour day-of-month month day-of-week`, in UTC. Each field accepts `*`, a number, a range `a-b`, a list `a,b`, and steps `*/n` or `a-b/n` (a bare `a/n` means "from a to the maximum, every n"). Day of week is 0-7 (0 and 7 are Sunday). As in standard cron, when both day-of-month and day-of-week are restricted a day matches if either does. There are no names (`MON`, `JAN`) and no `@daily` shortcuts. A bad expression throws when you call `c.cron.set`.

`nextCron(expression, from)` is exported if you want to compute the next run yourself.

The `nightly` action of the sample registers `0 3 * * *` and returns the time of the next run; on the day of the check it returned 03:00 UTC the next day. That the timer fires at its time is covered by the library's unit tests with a fake clock, not by a live wait.

## Precision

On `workerkit serve` an alarm is delivered within about a second of its time; do not rely on finer timing. A timer that comes due while the worker is stopped wakes the worker (checked on workerkit with a [workflow](actors-workflows.md) sleep of 6 seconds against a 3 second idle timeout). Timers are not exact: after a long outage, overdue timers all run at the next alarm, in time order.

## Looking at timers

The [inspector](actors-inspector.md) lists an actor's pending timers (`id`, `at`, `action`, `args`, `kind`, `every`, `cron`) at `/actors/_inspect/{name}/{key}/state`.
