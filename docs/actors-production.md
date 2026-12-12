# Production checklist for actors

## 1. Close the front door

The actor router answers any request to `/actors/...` that reaches the worker: nothing in the library authenticates a caller. Anyone who can reach the worker's URL can call any action, put messages on any queue and open any connection (`onBeforeConnect` only sees the `params` you chose to check). The inspector has its own token; the rest does not.

Put a check in front. `setup()` returns an object with `fetch`, so wrap it and make the wrapper your default export. This is the `guarded` handler of `examples/actors-guide`, checked live (401 without the token, and also when the worker has no token configured, so it fails closed; 200 with it, the client's `token` option works over REST and WebSocket, the inspector keeps its own token):

```js
const enc = new TextEncoder();
const same = (a, b) => a.length === b.length && crypto.subtle.timingSafeEqual(enc.encode(a), enc.encode(b));
const guarded = {
  fetch(request, env, ctx) {
    const url = new URL(request.url);
    const api = url.pathname.startsWith("/actors/") && !url.pathname.startsWith("/actors/_inspect/"); // the inspector has its own token
    if (api) {
      const given = request.headers.get("authorization")?.replace(/^Bearer /, "") ?? url.searchParams.get("token") ?? "";
      if (!env.ACTORS_API_TOKEN || !same(given, env.ACTORS_API_TOKEN)) return new Response("unauthorized\n", { status: 401 }); // closed when no token is set
    }
    return app.fetch(request, env, ctx);
  },
};
```

```js
export const Actor = app.Actor;
export default guarded;
```

```js
const client = createClient("https://my-worker.example", { token: "..." });
```

The client sends `Authorization: Bearer <token>` on REST calls and `?token=` on the WebSocket (browsers cannot set headers there). Query strings can end up in logs: prefer a token that expires, minted by your own backend after it authenticates the user, to a long-lived secret in the page. Set `ACTORS_API_TOKEN` as a secret ([env.md](env.md)), not in a committed file. For per-user rules, build `connState` in `createConnState(c, params)` from the verified connect params and check `c.conn.state` inside actions; an action called over HTTP has no caller identity.

## 2. Secrets and the inspector

- Give the worker an `ACTORS_INSPECT_TOKEN` secret to use the [inspector](actors-inspector.md), or leave it unset to keep the inspector off. A committed `.dev.vars` is for local use only; the guide example commits one with a throwaway value.
- Do not put secrets in actor state, events, queue bodies or stream records: they are readable through the inspector, in SQL, and by every client subscribed to the event.
- `c.env` carries your bindings and secrets and is never serialized with `c`.

## 3. Deploys and migrations

- One Durable Object class (`Actor`) hosts everything. The `[[migrations]]` block lists it once with `new_sqlite_classes`; adding actor types needs no new migration. Renaming or removing the class needs a migration step that workerkit does not apply (see [durable-objects.md](durable-objects.md)).
- Schema changes go in `onMigrate`, which runs per actor on its next wake. Old and new code both run against not-yet-migrated actors until each wakes, so write migrations that can be applied on top of any earlier version.
- Redeploying stops the old worker and starts the new one on the next request; actor data is kept. Actors wake again and `onWake` runs.
- Running workflows continue on the new code. Changing a workflow's steps while runs are in flight needs `ctx.getVersion` ([actors-workflows.md](actors-workflows.md)); a mismatch parks the run as `blocked` rather than corrupting it.

## 4. Design for waking up

- Everything in `c.vars` and in module variables is lost when the worker sleeps. Keep durable data in `c.state` or SQLite.
- Register repeating timers once (`onCreate`), or re-register in `onWake` knowing each wake restarts the interval ([actors-schedules.md](actors-schedules.md)).
- A timer that throws is dropped. Where a task must not be lost, use a workflow, which retries.
- Queue messages are deleted when taken. For work that must survive a crash mid-task, record it in SQLite first, or run it as a workflow.
- Workflow steps and queue handlers may run more than once: make their effects idempotent.
- Do not rely on `onSleep`; it does not run on workerkit.
- Choose keys on purpose: each distinct key is its own actor. A key like `[]` or `["global"]` is a single object that serializes every request to it; for hot paths shard it (`["global", shard]`).
- Every actor creation and destroy makes one extra call to the registry actor (`_index`), a single object used by the inspector's list. It is cheap, but it is shared by every actor of the worker: avoid creating actors at very high rates.

## 5. Data, backups, limits

- On `workerkit serve`, actor data is files in the `--state` directory. Back up that directory (stop the server or copy it consistently). Durable Object storage for hosted deployments is handled by that platform.
- Limits come from Durable Objects and from the host flags (`--wall-ms`, `--memory-mb`; `--cpu-ms` is not enforced). See [actors-reference.md](actors-reference.md).
- A worker with an open WebSocket is not stopped for being idle. Clients that never disconnect keep the worker running.

## 6. Observability

- `workerkit logs APP` shows `c.log` output and thrown errors. Use `c.log.info`/`warn`/`error` rather than `console.log`: the actor's name and key are added.
- The [inspector](actors-inspector.md) shows state, timers, queue depth, connections and workflow histories without running any actor code.
- A workflow's `onError(c, event)` option sees every failed attempt; send it to your logs or alerts.
- Add a health route in your own `fetch` (not under `/actors/`) so an uptime check does not need an actor.

## 7. Before you ship

- [ ] Guard in front of `/actors/...`; token not in the repository
- [ ] `ACTORS_INSPECT_TOKEN` set as a secret, or unset
- [ ] `onBeforeConnect` checks who may connect
- [ ] Migrations tolerate both schema versions
- [ ] Steps and timers are idempotent; nothing depends on `onSleep`
- [ ] Hot keys sharded
- [ ] The `--state` directory is backed up
- [ ] Run your own check against a live `workerkit serve` (see `scripts/actors-guide-check.mjs` for a template)
