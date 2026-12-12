# Workflows

`@workerkit/workflows` runs a function as a durable workflow: each finished step is stored once, and after a crash, a sleep, a deploy or a worker restart the function runs again from the top, replays what is finished from history and continues at the first unfinished step. A workflow is an actor, so it has a key (one run per actor key), state, an inspector view and everything else on these pages.

This is not the [Cloudflare Workflows binding](workflows.md) (`env.WORKFLOW`); it is a library that runs on actors.

```js
import { actor } from "@workerkit/actors";
import { workflow, FatalError, Loop } from "@workerkit/workflows";
```

`workflow(fn, options)` returns the options object for `actor(...)`. The sample is the `order` actor of `examples/actors-guide`: it retries a flaky step, sleeps, runs two lookups in parallel, races two mirrors, waits for an approval message and returns a result.

```js
const order = actor(workflow(async (ctx, input) => {
  const reserved = await ctx.step({
    name: "reserve",
    run: () => ({ item: input.item, id: "r-1" }),
    rollback: (s, out) => s.log.info("releasing", out.id), // runs, in reverse order, if the run fails terminally
  });
  const quote = await ctx.step({ name: "quote", maxRetries: 3, retryBackoffBase: 20, run: (s) => { if (s.attempt < 3) throw new Error("upstream busy"); return { total: 42, attempts: s.attempt }; } });
  await ctx.sleep("settle", 300);
  const both = await ctx.join("lookups", {
    tax: async (b) => b.step("tax", () => 0.2),
    stock: async (b) => b.step("stock", () => 7),
  });
  const first = await ctx.race("fastest", [
    { name: "mirror-a", run: async (b) => { await b.sleep("a", 50); return "a"; } },
    { name: "mirror-b", run: async (b) => { await b.sleep("b", 5000); return "b"; } },
  ]);
  const approval = await ctx.queue.next("approve", { timeout: 60_000 });
  if (!approval) throw new FatalError("not approved in time");
  approval.complete({ accepted: true }); // answers a sender that used send(..., { wait })
  const v = await ctx.getVersion("add-receipt", 2);
  return ctx.step("ship", () => ({ shipped: reserved.item, total: quote.total, attempts: quote.attempts, ...both, winner: first.winner, by: approval.body?.by ?? null, version: v }));
}, { onError: (c, e) => c.log.warn("workflow event", e.type, e.step ?? "") }));
```

## Using a workflow

The actor gets these actions:

| Action | Returns |
|---|---|
| `start(input)` | begins the run and returns the status; calling it again returns the existing run (the actor key is the run's identity) |
| `status()` | `{status, waits?, error?}`: `none`, `waiting`, `completed`, `failed`, `cancelled` or `blocked` |
| `result()` | the status plus `value` once completed |
| `cancel()` | stops the run, clears its timers; status `cancelled` |
| `history()` | the recorded entries in order: key, type, name, status, attempts, value or error |

```js
const order = client.order.getOrCreate(["o-1"]);
await order.start({ item: "book" });   // {"status":"waiting","waits":[{"timer":...,"id":"quote"}]}
await order.send("approve", { by: "ann" }, { wait: 5000 }); // {"accepted":true}, the workflow's reply
await order.result();
```

The run of the sample ended with:

```
{"status":"completed","value":{"shipped":"book","total":42,"attempts":3,"tax":0.2,"stock":7,"winner":"mirror-a","by":"ann","version":2}}
```

`waits` says what the run is waiting for: `{timer, id}` (a sleep or a retry delay, with the step's name) and `{queue: [names]}`. Every change of status is also broadcast to connected clients as a `status` event, so a UI can follow a run with `conn.on("status", ...)`. A connection that is open during a run sees one `status` event per change; `waiting` repeats while the list of waits changes.

A run is resumed by: a timer coming due, a message put on a queue it waits on (`order.send("approve", body)`), and the actor waking (crash recovery). To prove the first: a workflow that sleeps 6 seconds on `workerkit serve --idle 3s` completed after the worker had been stopped in between (`{"sleptMs":6007}`).

Extra actions, state and hooks can be added to the options you pass to `workflow(fn, { actions: {...}, onWake, ... })`; the library's own actions win on name clashes.

## The context

| Call | What it does |
|---|---|
| `ctx.step(name, fn)` or `ctx.step({name, run, ...options})` | runs `fn` once and stores the JSON result |
| `ctx.tryStep(...)` | the same, but returns `{ok, value}` or `{ok:false, failure}` instead of throwing after the last retry |
| `ctx.try(name, fn)` | wraps a block: a terminal step, join or race failure inside becomes `{ok:false, failure}` |
| `ctx.sleep(name, ms)`, `ctx.sleepUntil(name, timestamp)` | durable timers |
| `ctx.queue.next(name, {names, timeout})`, `ctx.queue.nextBatch(...)` | wait for a message on the actor's [queues](actors-queues.md); `undefined` on timeout |
| `ctx.loop(...)` | a loop whose iterations are recorded |
| `ctx.join(name, {a: fn, b: fn})` | run branches together, results by key |
| `ctx.race(name, [{name, run}])` | first to finish wins: `{winner, value}` |
| `ctx.getVersion(changeId, max)`, `ctx.removed(name, type)` | change the code of a running workflow safely |
| `ctx.rollbackCheckpoint(name)` | limit how far back rollbacks go |

Every entry (step, sleep, queue wait, loop, join, race) needs a **name**, and the name is its identity in the history. Inside a loop, join or race, names are scoped to the iteration or branch.

### Steps and retries

A step body runs at least once: if the worker dies after the body ran but before its result was saved, the body runs again. Make the side effects of a step idempotent (pass an idempotency key to the API you call).

| Option | Default | Meaning |
|---|---|---|
| `maxRetries` | 3 | retries after the first attempt |
| `retryBackoffBase` | 100 ms | the delay before retry `n` is `base * 2^(n-1)` |
| `retryBackoffMax` | 30000 ms | cap on that delay |
| `timeout` | 30000 ms | per attempt, 0 for none; a timeout is final unless `retryOnTimeout` is true |
| `ephemeral` | false | do not store the result; the body runs again on every replay |
| `rollback` | none | `(step, output)` called, in reverse order, if the run fails for good |

The step function gets `{name, attempt, signal}`, and also the actor context's members: `s.log.info(...)` works inside a step and a rollback. The `quote` step of the sample fails on its first two attempts (`s.attempt < 3`) and succeeds on the third; the result shows `"attempts":3`. The delay between attempts is a timer, so a long backoff does not hold the actor in memory.

`FatalError` stops retrying at once. When a step fails for good, the run fails with a `StepFailedError`:

```js
const doomed = actor(workflow(async (ctx) => {
  await ctx.step({ name: "charge", run: () => ({ id: "ch_1" }), rollback: (s, out) => s.log.info("refunding", out.id) });
  await ctx.step({ name: "ship", maxRetries: 0, run: () => { throw new FatalError("out of stock"); } });
}));
```

```
{"status":"failed","error":{"name":"StepFailedError","message":"step \"ship\" failed: out of stock"}}
```

`ship` throws `FatalError`; before the run is marked failed the `charge` step's `rollback` ran (the worker log shows `refunding ch_1`), and its history entry says `"rolledBack":true`. Rollbacks run in reverse order of completion. Steps that were pruned from a loop's history cannot be rolled back.

`workflow(fn, { onError(c, event) })` is called for each failed attempt, rollback and final failure, for logging; it never changes the run. `defaults` sets `maxRetries`, `retryBackoffBase`, `retryBackoffMax`, `timeout` and `retryOnTimeout` for every step.

### Sleeping and waiting

`ctx.sleep("settle", 300)` waits 300 ms durably: the function is not running meanwhile and the actor can be evicted. A sleep or a wait appears in `waits` of the status.

`ctx.queue.next("approve", { timeout: 60_000 })` returns the next message put on the actor's `approve` queue, or `undefined` after the timeout. `names: ["a", "b"]` waits on several queues. A message's `complete(value)` answers a sender that used `send(..., {wait})` (the sample replies `{accepted: true}`). That reply is only possible in the run that took the message; on a replay after a crash the message is already in the history and `complete` does nothing.

### Loops

```js
const poller = actor(workflow(async (ctx) => {
  const n = await ctx.loop({ name: "poll", state: 0, run: async (b, i) => (i >= 2 ? Loop.break(i) : Loop.continue(i + 1)) });
  return n;
}));
```

`Loop.continue(state)` starts the next iteration with new state, `Loop.break(value)` ends the loop with a value, and returning nothing goes on. The run above finished with `{"status":"completed","value":2}`. Old iterations are pruned from the history (`historyEvery` and `historyKeep` set how often and how many iterations are kept); pruned steps can no longer be rolled back.

### Join and race

`join` runs its branches together and returns an object with each branch's result; if a branch fails for good, the join fails. `race` returns `{winner, value}` for the first branch to finish, and the losers are cancelled the next time they touch `ctx`. In the history the race above shows the loser as a sleep left `waiting` while the race itself is `completed`.

Branches get their own `ctx`: use the argument (`b.step(...)`), not the outer one.

### Determinism

On every resume your function runs again from the top, and finished entries return their stored results. So the code between steps must make the same calls in the same order each time: put anything that varies (`Date.now()`, `Math.random()`, a `fetch`) inside a step. If the code asks for a different entry name or type at a position that was already recorded, the run becomes `blocked`: it is neither failed nor lost, and it continues once the code matches the history again. This is checked by the engine's unit tests; it was not provoked on a live worker.

### Changing a running workflow: versions

Runs that are in flight were recorded under the old code. `ctx.getVersion(changeId, max)` returns `1` for a run that already passed that point, and `max` for a run that reaches it for the first time. Branch on it so old runs keep their old path:

```js
  const v = await ctx.getVersion("add-receipt", 2);
  return ctx.step("ship", () => ({ shipped: reserved.item, total: quote.total, attempts: quote.attempts, ...both, winner: first.winner, by: approval.body?.by ?? null, version: v }));
```

Use `ctx.removed(name, type)` in the place of an entry whose code you deleted so old histories still replay.

## Testing

The engine does not need actors: `createEngine(host, fn)` replays a function over a host object with `load`, `save`, `setTimer`, `clearTimer`, `takeQueue` and `now`. The library's tests use an in-memory host with a manual clock (`js/workflows/testing/host.js`) to run a workflow through days of sleeps in milliseconds.

## Inspecting a run

`GET /actors/_inspect/{name}/{key}/workflow` returns the stored status and the full history, with each entry's `deadline` for pending sleeps. See [actors-inspector.md](actors-inspector.md). Note that the inspector shows the stored status (`running` while a run is parked), while `status()` reports `waiting`.
