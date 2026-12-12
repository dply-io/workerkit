# Actor state, actions and lifecycle

An actor is defined once with `actor({...})` and instantiated per key. This page covers the definition: state, vars, actions, errors and the lifecycle hooks. The sample below is the `counter` actor of `examples/actors-guide`.

```js
const counter = actor({
  state: { count: 0 },
  vars: { calls: 0 },
  createState: (c, input) => ({ count: input?.start ?? 0 }),
  onCreate: (c, input) => c.log.info("created", c.key, input),
  onWake: (c) => { c.vars.wokeAt = Date.now(); },
  onSleep: (c) => c.log.info("going to sleep at", c.state.count),
  actions: {
    increment(c, by = 1) {
      c.vars.calls++;
      c.state.count += by;
      c.broadcast("count", c.state.count);
      return c.state.count;
    },
    decrement(c, by = 1) {
      if (c.state.count - by < 0) throw new UserError("count would go below zero", { code: "below_zero", metadata: { count: c.state.count } });
      c.state.count -= by;
      return c.state.count;
    },
    get: (c) => ({ count: c.state.count, calls: c.vars.calls }),
    broken: () => { throw new Error("database password is hunter2"); },
    reset: (c) => c.destroy(),
  },
});
```

Overview and quickstart: [actors.md](actors.md).

## Identity

An actor instance is identified by its name (the key in `setup({ use: { counter } })`) and a key, an array of strings. `["visits"]` and `["visits", "2026"]` are different actors; `[]` is a valid key (a singleton). One instance exists per `(name, key)`; all calls to it are routed to the same Durable Object and run in the same place. Inside an action, `c.name` and `c.key` give the identity back.

## State

`c.state` is the actor's persisted data. It must be JSON-serializable.

- The initial value is the `state` option (copied for each new actor), or the result of `createState(c, input)` when you need the creation input or async work.
- The runtime saves `c.state` after every action, hook and timer, if it changed. There is no save call. You can mutate it in place (`c.state.count += by`) or replace it (`c.state = {...}`).
- Only changes made inside an action, hook or timer are saved. A change made later (inside a `setTimeout`, or after an action returned) is saved by the next one that runs, or not at all.
- State is read from storage once per wake and kept in memory while the actor is awake.

`input` is whatever the client passed to `getOrCreate(key, { input })` on the call that created the actor. It reaches `createState` and `onCreate` once; later calls ignore it. `.connect()` and `.send()` do not carry an input, so call an action first when an actor needs one.

```js
const counter = client.counter.getOrCreate(["c-1"], { input: { start: 10 } });
await counter.increment(); // 11
```

## Vars

`c.vars` is scratch space that is not persisted. It starts as a copy of the `vars` option (or `createVars(c)`) every time the actor wakes. Use it for caches, open handles and counters that only matter while the actor is in memory. After the worker has slept, `vars` is back to its initial value while `state` is unchanged (observed on workerkit: `calls` reset to 0, `count` kept).

## Actions

Actions are the actor's public functions. The first argument is the context; the rest come from the caller. Arguments and results must be JSON; `undefined` becomes `null`.

```js
    increment(c, by = 1) {
      c.vars.calls++;
      c.state.count += by;
      c.broadcast("count", c.state.count);
      return c.state.count;
    },
```

Callers get actions as methods on the handle (`await counter.increment(5)`), or by name with `handle.action("increment", 5)`, or over HTTP (see [actors-client.md](actors-client.md)).

Rules:

- A name starting with `__` is private to the runtime and to timers: it cannot be called from outside (HTTP answers 403 `forbidden`).
- These names are reserved by the client and refused when the actor is defined: `name`, `key`, `action`, `send`, `connect`, `on`, `onOpen`, `onClose`, `close`, `then`, and anything on `Object.prototype` (`toString`, `constructor`, ...).
- `c.conn` is set only when the action arrives over a WebSocket connection. See [actors-realtime.md](actors-realtime.md).
- An action can `await` other work. As with any Durable Object, another request to the same actor can start while an action waits on I/O: keep state changes together, and do them after the awaits if they depend on the result. See [durable-objects.md](durable-objects.md).

Other context members: `c.env` (the worker's bindings and secrets; never serialized with `c`), `c.log` (`debug/info/warn/error/log`, prefixed with the actor's name and key), `c.sql` and `c.db` ([SQLite](actors-sqlite.md)), `c.waitUntil(promise)`, `c.schedule` and `c.cron` ([schedules](actors-schedules.md)), `c.queue` ([queues](actors-queues.md)), `c.broadcast` and `c.conns` ([realtime](actors-realtime.md)).

## Errors

Throw `UserError` for a failure the caller should see. Its `code` and optional `metadata` reach the caller; anything else that is thrown is logged and answered as `internal_error` with the fixed message `Internal error`, so details such as a password in an exception message do not leak.

```js
import { UserError } from "@workerkit/actors";
```

The `decrement` action above throws `new UserError("count would go below zero", { code: "below_zero", metadata: { count } })`. A caller sees:

```
400 {"ok":false,"error":{"code":"below_zero","message":"count would go below zero","metadata":{"count":0}}}
```

and, through the client, an `ActorError` with `code`, `message` and `metadata`. The `broken` action (a plain `Error`) answers `500 {"ok":false,"error":{"code":"internal_error","message":"Internal error"}}`; the real message is in the worker log (`workerkit logs APP`). The default code of a `UserError` is `user_error`. The full list of codes and their HTTP statuses is in [actors-reference.md](actors-reference.md).

## Lifecycle

Order on a cold start of an instance:

1. `createState` (first time only) and `createVars`: build the in-memory state.
2. `onMigrate(c)`: every wake. Create or alter SQLite tables here. See [actors-sqlite.md](actors-sqlite.md).
3. `onCreate(c, input)`: once in the life of the actor, after the first `onMigrate`.
4. `onWake(c)`: every wake, including the first.

Other hooks:

| Hook | When |
|---|---|
| `onBeforeConnect(c, params)` | before a WebSocket is accepted; throw to refuse |
| `onConnect(c, conn)` / `onDisconnect(c, conn)` | a connection opened / closed. See [actors-realtime.md](actors-realtime.md) |
| `onQueue(c, name)` | after a message is put on queue `name`. See [actors-queues.md](actors-queues.md) |
| `onRequest(c, request)` | a raw HTTP request to `/actors/{name}/{key}/request/...` |
| `onDestroy(c)` | on `c.destroy()`, before the actor's storage is deleted |
| `onSleep(c)` | see below |

An actor "wakes" when its Durable Object is loaded: on the first request, after the worker slept, after a deploy, and when an alarm is due. An actor "sleeps" when the worker is stopped for being idle; you cannot rely on a hook for that moment (next paragraph).

**`onSleep` does not run on `workerkit serve`.** The host stops an idle worker's process without telling the object, and workerd has no hook for it, so `onSleep` only runs where a host calls `sleep()` on the instance (the fake Durable Object used by the library's tests does). Do not put work there that must happen. State is saved after every action, so nothing is lost by it not running.

## Destroying an actor

`await c.destroy()` runs `onDestroy`, removes the actor from the registry the inspector lists, closes its WebSockets, and deletes all of its storage and its alarm. The `reset` action of the sample does this; afterwards `client.counter.get(key)` fails with `actor_not_found`, and `getOrCreate` starts a fresh actor and runs `onCreate` again.
