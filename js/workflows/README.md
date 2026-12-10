# @workerkit/workflows

Durable workflows on workerkit actors (Apache-2.0, no dependencies). A workflow is an actor: finished
steps are stored once, and after a crash, sleep or deploy the function re-runs, replays finished entries
from history and continues at the first unfinished one.

```js
import { actor, setup } from "@workerkit/actors";
import { workflow, Loop, FatalError } from "@workerkit/workflows";

const order = workflow(async (ctx, input) => {
  const charge = await ctx.step({
    name: "charge", run: () => chargeCard(input), rollback: (_s, out) => refund(out.id),
    maxRetries: 5, retryBackoffBase: 200, timeout: 10_000,
  });
  await ctx.sleep("settle", 60_000);
  const approval = await ctx.queue.next("approval", { names: ["approve"], timeout: 86_400_000 });
  if (!approval) throw new FatalError("not approved in time"); // rolls the charge back
  return ctx.step("ship", () => ship(charge));
});
export const orders = actor(order); // or whatever actor() takes; `workflow` returns its options object
```

Client: `start(input)` (idempotent: one run per actor key), `status()`, `result()`, `cancel()`,
`history()`; `.send("approve", body)` feeds queues. Each status change broadcasts a `status` event.

## `ctx` API

| | |
|---|---|
| `step(name, fn)` / `step({name, run, maxRetries=3, retryBackoffBase=100, retryBackoffMax=30000, timeout=30000, retryOnTimeout=false, ephemeral, rollback})` | Result stored once (JSON). Failures retry with backoff `base*2^(n-1)`, each retry a timer, not a wait. `FatalError` and (unless `retryOnTimeout`) timeouts fail at once. `run` gets `{name, attempt, signal}` (plus the actor `c` when used through `workflow()`). |
| `tryStep(...)` | Same, returns `{ok, value}` or `{ok:false, failure}` after terminal failure; never throws for it. |
| `try(name, fn)` | A block: a terminal step, join or race failure inside becomes `{ok:false, failure}`. |
| `sleep(name, ms)`, `sleepUntil(name, ts)` | Durable timers. |
| `loop(name, fn)` / `loop({name, state, run(ctx, state), historyEvery=1, historyKeep=1})` | Return `Loop.break(v)` to leave, `Loop.continue(state)` or nothing to go on. Old iterations are pruned from history (pruned steps can't be rolled back). |
| `join(name, {a: fn, b: fn})` | All branches, results by key. Fails if a branch fails terminally. |
| `race(name, [{name, run}])` | `{winner, value}`; losers are cancelled at their next `ctx` call. |
| `queue.next(name, {names, count, timeout})`, `queue.nextBatch(...)` | Wait for messages (`names` defaults to `[name]`). `next` gives one message, `undefined` on timeout; `nextBatch` an array. `msg.complete(v)` answers a waiting sender. |
| `getVersion(changeId, max)`, `removed(name, type)` | Versioning: runs that already passed the point get `1`; new runs get `max`. `removed` retires deleted code. |
| `rollbackCheckpoint(name)` | On terminal failure, `rollback` handlers of completed steps run in reverse, back to the last checkpoint. |

Errors: `FatalError`, `StepFailedError`, `StepTimeoutError`, `HistoryDivergedError` (a different name or
type at a recorded location: the run is *blocked*, not failed; fix the code and it resumes), `RollbackError`.
`workflow(fn, {onError(c, event)})` observes retries, failures and rollbacks without affecting replay.

Step bodies are at-least-once: a crash after a body runs but before its result is saved runs it again.
Make them idempotent.

## Layers

`engine.js` is a pure replay engine over a host `{load, save, setTimer, clearTimer, takeQueue, now}`
(see `index.d.ts`), tested with an in-memory host and a manual clock (`testing/host.js`). `index.js` is
the thin actor layer: history in `_wk_wf_run`, timers via `c.schedule.at(ts, "__wf_wake", id)`, resume on
`onWake` and `onQueue`.

Not provided: `ctx.cron` (Rivet has `c.cron.every` on the actor, not on the workflow context; use the
actor's own cron to enqueue work).
