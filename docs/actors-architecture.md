# How actors work

A short tour of what the libraries do on top of a Durable Object, for debugging and for anyone speaking the protocol directly. The source is `js/actors/index.js` (about 500 lines).

```
client ──HTTP / WebSocket──▶ worker fetch ──▶ router (app.fetch) ──stub.fetch──▶ Durable Object "Actor"
                                                                                    │
                                                  state · vars · SQLite · timers · queue · connections
```

## One class, many actors

`setup({ use })` returns an object with `Actor`, the one Durable Object class, and `fetch`, the router. The worker exports both:

```js
const app = setup({ use: { counter } });
export const Actor = app.Actor;
export default app;
```

An actor instance is one Durable Object, found by name:

```
idFromName(actorName + "\u0000" + JSON.stringify(key))
```

so `counter` with key `["a"]` and `counter` with key `["b"]` are two objects, each with its own storage, and the same name and key always reach the same one. The binding is `ACTORS` unless `setup({ binding })` says otherwise.

## The router

`app.fetch` handles paths under `/actors/` and hands everything else to the `fetch` you passed to `setup` (or 404). The key in the path is `encodeURIComponent(JSON.stringify(key))`.

| Route | What the router does |
|---|---|
| `POST /actors/{name}/{key}/action/{action}` | body `{args, input?, create?}`; refuses names starting `__`; forwards to the object |
| `GET /actors/{name}/{key}/connect?params=` | forwards the WebSocket upgrade |
| `POST /actors/{name}/{key}/queue/{queue}` | body `{body, wait?, create?}` |
| `ANY /actors/{name}/{key}/request/{rest}` | forwards method, headers and body to `onRequest` |
| `/actors/_inspect/...` | the [inspector](actors-inspector.md), after its token check |

The router reaches the object with `stub.fetch(...)`, not RPC, passing the identity in `x-wk-actor` and `x-wk-key` headers, so it works with any workerd compatibility date. `x-wk-internal` marks calls from the runtime itself (timers, the registry), the only ones allowed to run `__` actions.

## Inside the object

On the first request after the object is loaded, the runtime boots the actor:

1. creates its bookkeeping tables, if missing: `_wk_meta` (identity, state, creation time), `_wk_timers`, `_wk_queue`;
2. loads or builds state (`createState` / `state`) and vars;
3. runs `onMigrate`, then (once in the actor's life) `onCreate` and registers the actor in the `_index` registry, then `onWake`;
4. arms the alarm for the earliest timer.

State is saved as JSON in `_wk_meta` after every action, hook and timer, only if the JSON changed. Calls to one actor are handled by the same object in one place, with the usual Durable Object rules for interleaving at I/O.

### Connections

Sockets are accepted with the hibernation API (`ctx.acceptWebSocket`). A connection's id, params, state and subscriptions are written with `serializeAttachment`, so they are rebuilt from the socket after the object was evicted. The frames are described in [actors-realtime.md](actors-realtime.md). A closed or errored socket runs `onDisconnect`.

### Timers and the alarm

`schedule.*` and `cron.*` insert rows in `_wk_timers`; the runtime sets the object's single alarm to the earliest `at`. The `alarm()` handler runs every due timer in time order as an action (with `__` names allowed), reschedules repeating ones, then re-arms the alarm. A one-shot timer is removed before it runs. Because a Durable Object has one alarm, nothing else may call `setAlarm`: workflows schedule their wake-ups through `c.schedule` with an internal action (`__wf_wake`).

### Queues

`POST .../queue/{name}` inserts into `_wk_queue`, runs `onQueue`, and, for `wait`, holds the response open until `message.complete(value)` or the timeout. `c.queue.next` deletes what it returns.

### Registry

Each creation and each `destroy` calls a special actor, `_index`, with the name and key; the inspector's list is its table. A failure there is logged and does not fail the actor.

## Libraries on top

- **Workflows** keep a run in `_wk_wf_run` (JSON history) and timers in `_wk_wf_timer`, schedule wake-ups with `c.schedule.at(ts, "__wf_wake", id)`, and resume on `onWake` and `onQueue`. The replay engine itself (`engine.js`) knows nothing about actors: it works over a small host object, which is how it is tested with a manual clock.
- **Streams** keep records in `_wk_stream_records` and answer the Durable Streams protocol from `onRequest`; long-poll and SSE hold the response open until an append wakes them, with a timeout.

## Where it runs

`workerkit serve` is a Go host that starts one workerd process per worker, stops it after an idle time and starts it again on the next request; Durable Object files stay in the `--state` directory. An alarm that comes due while the worker is stopped wakes it. See [COMPATIBILITY.md](COMPATIBILITY.md) and [durable-objects.md](durable-objects.md). The actor libraries use no host-specific API.
