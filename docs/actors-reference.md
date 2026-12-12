# Reference: limits and errors

## Error codes

Actions, queues, connections and the inspector answer errors as JSON:

```
{"ok":false,"error":{"code":"below_zero","message":"count would go below zero","metadata":{"count":0}}}
```

`metadata` is present only when the actor's `UserError` set it. The client turns this into an `ActorError` with the same `code`, `message` and `metadata`.

| code | HTTP | When |
|---|---|---|
| your own code (default `user_error`) | 400 | a `UserError` thrown by your code |
| `internal_error` | 500 | anything else thrown; the message is always `Internal error` and the details go to the worker log |
| `action_not_found` | 404 | no such action on that actor |
| `actor_not_found` | 404 | `get()` or the inspector on an actor that was never created, or was destroyed |
| `not_found` | 404 | unknown actor type (`no actor "x"`), unknown route, or `request/` on an actor without `onRequest` |
| `forbidden` | 403 | an action whose name starts with `__`; a refused connection (`onBeforeConnect` threw) |
| `unauthorized` | 401 | the inspector without the right token |
| `timeout` | 408 | a queue `send` with `wait` that nobody completed in time |
| `bad_key` | 400 | the key in the URL is not a JSON array of strings |
| `bad_params` | 400 | `params` on a connection is not JSON |
| `upgrade_required` | 426 | `connect` without a WebSocket upgrade |
| `method_not_allowed` | 405 | inspector `db/query` with the wrong method |
| `refused` | 400 | the inspector would not run that SQL |
| `no_binding` | 500 | the worker has no Durable Object binding with the expected name (`ACTORS` unless `setup({ binding })` changed it) |

Codes that exist only in the client: `bad_response` (the answer was not the actor protocol), `connection_lost` (the socket dropped with a call in flight), `connection_closed` (the connection was closed by `close()`).

A `UserError` can use any code, but these have fixed HTTP statuses: `user_error` 400, `internal_error` 500, `actor_not_found` 404, `action_not_found` 404, `timeout` 408, `forbidden` 403, `unauthorized` 401. Other codes answer 400. A refused connection answers 403 for any `UserError` and 500 otherwise.

Stream endpoints do not use this body: they answer plain text with the HTTP status. See [actors-streams.md](actors-streams.md).

## Limits

What the libraries enforce:

| What | Limit |
|---|---|
| Actor key | a JSON array of strings, URL encoded in the path |
| State, action arguments and results, events, queue bodies | JSON only |
| Action names | not `__*` from outside; not the client's reserved names (see [actors-state.md](actors-state.md#actions)) |
| Table names | `_wk_*` belong to the runtime |
| Stream record | 1 MiB (1,048,576 bytes) |
| Stream page | `pageSize` records, default 100 |
| Stream `Stream-TTL` | a non-negative integer, seconds |
| Inspector query | one statement, 1000 rows |
| Step retries | `maxRetries` default 3, delay `100 ms * 2^(n-1)` capped at 30 s, per-attempt timeout 30 s |
| Client reconnect | 250 ms doubling to 10 s |
| WebSocket frames | JSON text |
| Alarm precision on `workerkit serve` | about 1 second |

What comes from the platform, not from these libraries: per-object storage and memory, CPU time per request, and request body sizes are those of Durable Objects and of workerd; see [durable-objects.md](durable-objects.md) and the per-app limits in [COMPATIBILITY.md](COMPATIBILITY.md#per-app-limits) (`--wall-ms` and `--memory-mb` are enforced by `workerkit serve`, `--cpu-ms` is not).

## Reserved names

- Tables: `_wk_meta`, `_wk_timers`, `_wk_queue`, `_wk_wf_run`, `_wk_wf_timer`, `_wk_stream_meta`, `_wk_stream_records`, `_wk_stream_producers`.
- Actor type `_index`: the runtime's registry of actors (listed by the inspector).
- Workflow action `__wf_wake`.
- Routes: everything under `/actors/` belongs to the actor router; your own `fetch` (the `setup({ fetch })` option) only sees other paths.
- Headers between the router and the object: `x-wk-actor`, `x-wk-key`, `x-wk-internal`.
