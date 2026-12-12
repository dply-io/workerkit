# Troubleshooting actors

Read the worker log first: `workerkit logs APP` (or `tail APP`). `c.log` lines are prefixed `[actor name/key]`, and errors thrown by an action are logged there even though the caller only sees `Internal error`.

## Calls and routing

**`500 no_binding`**: the worker has no Durable Object binding named `ACTORS`. Add the `[[durable_objects.bindings]]` block (name `ACTORS`, class `Actor`), or pass `setup({ binding: "NAME" })`.

**`unknown actor "x"` in the log, or `404 not_found` "no actor"**: the name in the URL or client call is not a key of `setup({ use })`. Names are case sensitive.

**`bad_key`**: the key must be a JSON array of strings, URL encoded: `%5B%22lobby%22%5D`, not `lobby`. The client does this for you.

**The class is not exported**: the worker module must `export const Actor = app.Actor` (the name must match `class_name` in `wrangler.toml`) and the class must be in `new_sqlite_classes` of a migration: `storage.sql` is undefined otherwise.

**My `fetch` never sees `/actors/...`**: by design, everything under `/actors/` goes to the actor router. Your `setup({ fetch })` handles other paths. To put code in front of the router, wrap `app.fetch` ([production checklist](actors-production.md)).

**`action_not_found` for an action that exists**: actions starting with `__` are never callable from outside; names are exact. Check `actions` is the property name (not `action`).

**An action name is refused when the actor is defined**: `name`, `key`, `action`, `send`, `connect`, `on`, `onOpen`, `onClose`, `close`, `then` and `Object.prototype` names are reserved for the client.

**`actor_not_found` right after creating it**: `get()` never creates; use `getOrCreate`. Also the actor may have been destroyed with `c.destroy()`.

**`get()` then `.connect()` created the actor anyway**: `.connect()` ignores the "must exist" rule. Check with an action first, or with the inspector.

## State

**State did not change / did not save**: mutate `c.state` inside an action, hook or timer. Changes after an action has returned are saved only when something else runs. State must be JSON: a `Map`, `Set` or class instance does not survive; a `Date` comes back as a string.

**`c.vars` is empty after a while**: it is rebuilt every wake (see [actors-state.md](actors-state.md#vars)). Keep anything that must last in `c.state` or SQLite.

**`onSleep` does not run**: not on `workerkit serve` (see [actors-state.md](actors-state.md#lifecycle)). Do not depend on it.

**`input` ignored**: only the call that creates the actor passes it to `createState`/`onCreate`. If a `.connect()` or `.send()` created the actor first, there was no input. Call an action with `getOrCreate(key, { input })` first.

## Connections and events

**A client misses the first event**: it broadcast before the subscription reached the actor. Wait for `conn.onOpen`, then subscribe, or send the initial data as the result of an action.

**`onOpen` never fires, calls on a connection hang**: the connection is being refused (`onBeforeConnect` threw, or a token guard answered 401) and the client retries forever. Check the actor's log and call `conn.close()`. Test the upgrade directly: a plain `GET .../connect` without an upgrade answers `426`; a refused upgrade answers `403`.

**`c.conns` or `c.conn` is empty**: `c.conn` is only set for actions called over a socket; `c.conns` lists sockets open right now.

## Timers

**A timer did not fire at the exact time**: alarms have about one second of precision on `workerkit serve`. If the time is far off, check the worker log for `timer <action> failed`: a timer that throws is dropped, not retried.

**`cron.every` seems to run late or never**: every wake re-registers it in `onWake`, which restarts the interval. Register it once (in `onCreate`), or use a shorter interval than the actor's idle time.

**A cron expression throws**: five fields, UTC, numbers only (no `MON`, `@daily`). `c.cron.set("0 3 * * *", ...)` is 03:00 UTC.

## SQLite

**`no such table` on the first call after a deploy**: create tables in `onMigrate(c)`, not lazily in an action. It runs on every wake before any action.

**The inspector refuses my query**: one statement, `SELECT`/`WITH` only, and it may not mention `_wk_` (even inside a string). See [actors-inspector.md](actors-inspector.md).

## Workflows

**A step ran twice**: step bodies are at-least-once. Make them idempotent ([actors-workflows.md](actors-workflows.md)).

**Status `blocked`**: the code asks for a different step name or type than the history recorded at that place, for example after renaming a step while a run was in flight. Put the old code back, or use `ctx.getVersion` / `ctx.removed` for the change; the run resumes.

**`result()` has no `value`**: the run is not completed, check `status`. A failed run has `error`.

**A `send(..., {wait})` to a workflow times out**: the workflow has to call `message.complete(value)` for the sender to hear back, and only in the run that took the message.

**The workflow does not move after a restart**: it resumes when the actor wakes, a timer is due or a message arrives. Wake it with any action (`status()`).

## Streams

**`404 stream not found` on append/read**: the stream was never created (`PUT`, or the `create` action), or its TTL ran out. When the first call to a stream actor is `.connect()`, there is no `input` to create it.

**A long-poll returns `204` quickly**: that is the timeout (`longPollMs`) with nothing new; poll again from the same offset.

**An SSE response ends after a minute (or `sseMs`)**: by design; reconnect from the last `streamNextOffset`.

## Local runs

**`address already in use`** when starting `workerkit serve`: another program holds 8787 (`--listen`) or 9100 (`--gateway`); pass other addresses.

**`no such worker` / the name does not resolve**: apps answer at `NAME.localhost:<port>`. A client without `*.localhost` resolution can send `X-Worker: NAME` instead.

**`admin socket path ... is too long`**: use a shorter `--state` directory.
