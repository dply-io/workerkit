# The inspector

A read-only HTTP view into your actors: which exist, their state, their connections, timers and queues, their tables and (read-only) SQL, and the history of a workflow run. It is part of `setup()`; it is off until you give the worker a token.

## Turn it on

Set `ACTORS_INSPECT_TOKEN` in the worker's environment. For local runs put it in `.dev.vars` next to `wrangler.toml` (the guide example does: `ACTORS_INSPECT_TOKEN=dev-inspect-token`); for anything real set it as a secret ([production checklist](actors-production.md)). Every request sends it as a bearer token:

```
Authorization: Bearer dev-inspect-token
```

Without the environment variable every inspector route answers `401`, as does a missing or wrong token. The comparison is constant-time.

## Routes

All are under `/actors/_inspect/`. `{key}` is the actor key as in the other routes: a JSON array of strings, URL encoded.

| Request | Answer |
|---|---|
| `GET /actors/_inspect/actors` | `{"actors":[{"name","key","created"}, ...]}`, every actor created and not destroyed, oldest first |
| `GET /actors/_inspect/{name}/{key}/state` | `{"state", "connections", "timers", "queues"}` |
| `GET /actors/_inspect/{name}/{key}/db/tables` | `{"tables":[...]}`, your tables (no `_wk_`, `sqlite_` or `_cf_` tables) |
| `POST /actors/_inspect/{name}/{key}/db/query` with `{"sql": "..."}` | `{"rows":[...]}` |
| `GET /actors/_inspect/{name}/{key}/workflow` | `{"workflow": {"status","history"}}`, or `{"workflow": null}` for an actor with no run |

An unknown actor type is `404 not_found`; an actor that was never created is `404 actor_not_found`; the wrong method on `db/query` is `405`.

### State

```
GET /actors/_inspect/reminders/%5B%22demo%22%5D/state

{"state":{"fired":[],"ticks":0},
 "connections":[],
 "timers":[{"id":1,"at":1797033753878,"action":"tick","args":[],"kind":"every","every":1000,"cron":null},
           {"id":2,"at":1797034352878,"action":"fire","args":["later"],"kind":"once","every":null,"cron":null}],
 "queues":{}}
```

`connections` lists open sockets (`id`, `params`, `subs`); `queues` maps a queue name to how many messages wait in it. `state` is what is stored, read without waking the actor: none of the actor's hooks run.

### SQL

```
POST /actors/_inspect/notes/%5B%22demo%22%5D/db/query     {"sql":"SELECT id, body, tag FROM notes ORDER BY id"}

200 {"rows":[{"id":1,"body":"buy milk","tag":"home"},{"id":2,"body":"ship it","tag":null}]}
```

What is allowed:

- One statement. A `SELECT` or `WITH` query, which is wrapped as a subquery with `LIMIT 1000` (at most 1000 rows come back), or exactly `PRAGMA table_info(<table>)`.
- Nothing that writes: `INSERT`, `UPDATE`, `DELETE`, `DROP`, `ALTER`, `CREATE`, `ATTACH`, `VACUUM`, other pragmas, and so on are refused, as is any text that mentions `_wk_` (the runtime's tables).

A refused statement is `400` with code `refused` and the reason (`only SELECT, WITH and PRAGMA table_info are allowed`, `one statement only`, `_wk_ tables are not readable here`, `read-only`, `unterminated string or comment`).

### Workflow history

The stored status and every entry with its attempts, value or error, and the deadline of a pending sleep:

```
GET /actors/_inspect/napper/%5B%22demo%22%5D/workflow

{"workflow":{"status":"running","history":{"v":1,"status":"running","n":2,"entries":{
  "before":{"type":"step","name":"before","status":"completed","attempts":1,"n":1,"value":1797033752921},
  "nap":{"type":"sleep","name":"nap","status":"waiting","deadline":1797033758921,"n":2}},
  "scopes":{"":[["before","step"],["nap","sleep"]]}}}}
```

The same entries, ordered, come from the actor's `history` action. `status` here is the stored one (`running` while a run is parked); the `status` action reports `waiting`.

## Notes

- It uses the actor's own storage, so it is as accurate as the actor.
- Values in state and rows can be sensitive: the token is the only protection. Do not expose `/actors/_inspect/` on a public hostname without it, and keep it out of the browser.
- There is no UI yet: use any HTTP client, or a few lines of script. A web inspector is not part of workerkit (see [unsupported.md](unsupported.md#actors-features-workerkit-does-not-have)).
