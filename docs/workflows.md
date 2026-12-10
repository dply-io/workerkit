# Workflows

```toml
[[workflows]]
name = "order-flow"        # the workflow's name
binding = "ORDER"
class_name = "OrderFlow"   # a WorkflowEntrypoint exported by this worker
```

```js
import { WorkflowEntrypoint } from "cloudflare:workers";
import { NonRetryableError } from "cloudflare:workflows";

export class OrderFlow extends WorkflowEntrypoint {
  async run(event, step) {                       // event: { payload, timestamp, instanceId }
    const total = await step.do("price", async () => compute(event.payload));
    await step.do("charge", { retries: { limit: 3, delay: "1 second", backoff: "exponential" }, timeout: "30 seconds" }, async (ctx) => charge(total, ctx.attempt));
    await step.sleep("settle", "1 day");          // also sleepUntil(name, date)
    const ok = await step.waitForEvent("approval", { type: "approval", timeout: "7 days" });
    return { total };
  }
}
```

Binding: `create({id?, params?})`, `createBatch([...])`, `get(id)`; an instance has `id`, `status()` (`{status, error?, output?}`; status is `queued`, `running`, `waiting`, `paused`, `complete`, `errored` or `terminated`), `pause()`, `resume()`, `terminate()`, `restart()` and `sendEvent({type, payload})`.

Durability: step results, sleeps, retry counts and queued events are stored; the workflow function is replayed from the top on every resume, and a step that already finished returns its stored value instead of running. Step names must be unique and stable. A step runs at least once (a crash between the work and the save runs it again). Errors: a step is retried (defaults: 5 retries, 10 s, exponential, 10 minute timeout per attempt) unless it throws `NonRetryableError`; after the last attempt the error is thrown into the workflow, which may catch it or fail. A step result is limited to 1 MiB, params to 1 MiB.

Sleeping costs nothing: a sleep, a long retry delay (over 5 s) or a wait for an event ends the run, the worker may go to sleep, and the engine wakes it when the time comes or an event arrives. Values may be anything the RPC encoding carries (see service-bindings.md: JSON plus `Date`, bytes, `Map`, `Set`, `bigint`, `undefined`).

Backing: state per instance in Valkey (a JSON record and a schedule sorted set), memory without `VALKEY_ADDR`. One engine replica drives the schedule (read-modify-write is serialized in-process; multiple replicas need a lock, W6). The class runs inside your worker through its wrapper (`/__dply/workflow`, reachable only through the entry worker).

Differences: no per-instance concurrency limits or `instance.id` listing/queries yet; `waitForEvent` timeouts throw a plain `Error`; a run that never reports back (worker crashed) is driven again after 15 minutes at the latest, or in 5 seconds when the call itself fails, and the instance errors after five such failures; `script_name` (a workflow class in another worker) is refused.

Sample: `examples/workflow-demo`, `sh scripts/try-workflows.sh` (retries, a 3 s sleep while the worker sleeps, an approval event; the log shows each step ran once, the retried one three times). Tests: `go test ./workflows` (memory; `VALKEY_ADDR` adds Valkey).
