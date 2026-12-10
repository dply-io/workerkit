# workerkit JS libraries

Open source (Apache-2.0), plain ESM + `.d.ts`, no build step and no dependencies. They run on
Durable Objects, so the same code runs on workerkit, on dply base and on Cloudflare.

| Package | Dir | What |
|---|---|---|
| `@workerkit/actors` | `actors/` | Stateful actors: state, actions, events, connections, SQLite, schedules, queues. Client in `actors/client.js`. |
| `@workerkit/workflows` | `workflows/` | Durable workflows (steps, sleeps, retries, queue waits, join/race, versioning). A workflow is an actor. |
| `@workerkit/streams` | `streams/` | Append-only streams with offsets, replay and live tail (Durable Streams HTTP protocol). A stream is an actor. |

Tests: `node --test "workers/js/*/test/*.test.js"` (Node ≥ 22, uses `node:sqlite` for the fake Durable Object in
`actors/testing/`). Real workerd: the `actors-*` examples in `workers/examples`, run by
`go test ./examples -run Live`.

## The contract every package builds on

**One Durable Object class hosts every actor.** A worker exports it once, whatever actors it has,
so wrangler.toml never changes as actors are added:

```js
import { actor, setup } from "@workerkit/actors";
const chat = actor({ state: { messages: [] }, actions: { send: (c, text) => { /* … */ } } });
const app = setup({ use: { chat } });
export const Actor = app.Actor; // the DO class
export default app;             // { fetch }: routes /actors/… , anything else → 404 (or opts.fetch)
```

```toml
name = "actors-chat"
main = "src/index.js"
compatibility_date = "2025-01-01"

[[durable_objects.bindings]]
name = "ACTORS"
class_name = "Actor"

[[migrations]]
tag = "v1"
new_sqlite_classes = ["Actor"]
```

The binding name defaults to `ACTORS` (`setup({ binding })` changes it). One DO instance per
`(actor name, key)`: `idFromName(name + "\u0000" + JSON.stringify(key))`, key always an array of
strings.

**Routes** (all under the worker's own URL, `key` = `encodeURIComponent(JSON.stringify(keyArray))`):

| Method + path | Does |
|---|---|
| `POST /actors/{name}/{key}/action/{action}` body `{args: [...], input?, create?: bool}` | Calls an action, answers `{ok: true, value}` or `{ok: false, error: {code, message}}`. `create: false` (client `get`) answers 404 `actor_not_found` if it was never created. |
| `GET /actors/{name}/{key}/connect?params=<json>` (WebSocket) | A connection: see the wire protocol below. |
| `POST /actors/{name}/{key}/queue/{queue}` body `{body, wait?: ms}` | Enqueues a message; with `wait`, answers once it is consumed (`{ok, value}`) or times out (`{ok: false, error: {code: "timeout"}}`). |
| `ANY /actors/{name}/{key}/request/{rest}` | Raw HTTP to the actor's `onRequest(c, request)`. |
| `/actors/_inspect/…` | Inspector, `Authorization: Bearer <env.ACTORS_INSPECT_TOKEN>`; refused (401) without the env var set. `GET {name}/{key}/workflow` returns `{workflow: {status, history}}`, or `{workflow: null}` when the actor keeps no workflow run. |

The router reaches the DO with `stub.fetch` (not RPC), passing the actor name and key in
`x-wk-actor` / `x-wk-key` headers, so it works on any workerd compatibility date.

**WebSocket wire protocol** (JSON text frames):
client → `{t: "action", id, name, args}`, `{t: "sub", event}`, `{t: "unsub", event}`;
server → `{t: "init", connId}`, `{t: "result", id, ok, value | error}`, `{t: "event", event, args}`.
Connections use the hibernation API (`ctx.acceptWebSocket`); a connection's params, state and
subscriptions live in its attachment, so they survive the actor sleeping.

**The alarm belongs to the actors runtime.** A DO has one alarm. `c.schedule.after(ms, action,
...args)`, `c.schedule.at(ts, action, ...args)`, `c.cron.every(ms, action)` and
`c.cron.set(expr, action)` all write rows to the `_wk_timers` table, and the runtime sets the alarm
to the earliest. Nothing else may call `storage.setAlarm`. Packages built on actors (workflows,
streams) schedule through `c.schedule`, using internal actions whose names start with `__`
(never callable from outside).

**Storage.** `c.state` is persisted (JSON) after every action, hook and timer if it changed.
`c.vars` is ephemeral. `c.sql` is the raw `ctx.storage.sql`; `c.db.execute(sql, ...binds)` returns
rows as objects; the actor's `onMigrate(c)` runs on every wake before `onWake`. Tables starting with
`_wk_` are the runtime's own.

**Queues.** `c.queue.next(name, {count?})` takes messages (oldest first) without waiting; a
message's `complete(value)` answers a waiting sender. The actor's `onQueue(c, name)` hook runs after
each enqueue; workflows use it to resume a workflow waiting on that queue.

**Lifecycle.** `onCreate(c, input)` once ever; `onWake(c)` on every start of the instance (first
request after sleep); `onSleep(c)` best effort; `onDestroy(c)` on `c.destroy()`, which clears the
actor's storage. `onBeforeConnect(c, params)` may throw to refuse; `onConnect(c, conn)`,
`onDisconnect(c, conn)`. `c.broadcast(event, ...args)` sends to every connection subscribed to it;
`conn.send(event, ...args)` to one.
