# Durable Objects

```toml
[[durable_objects.bindings]]
name = "COUNTER"
class_name = "Counter"

[[migrations]]
tag = "v1"
new_sqlite_classes = ["Counter"]   # SQLite-backed (state.storage.sql); new_classes = key-value storage
```

Everything workerd does for objects works: `idFromName`, `newUniqueId`, `get(id).fetch()`, RPC, `state.storage` (key-value and `sql`), transactions, `blockConcurrencyWhile`, alarms (`setAlarm`, `getAlarm`, `deleteAlarm`, `alarm()`), and WebSockets with the hibernation API (`acceptWebSocket`, `webSocketMessage`, `webSocketClose`).

Pinned owner: a worker runs as one workerd process (one pod), so each object id lives in exactly one place and its requests are serialized there. Not supported yet: classes from another worker (`script_name`), one worker per region.

Storage: workerd's own SQLite files in `<root>/.data/<worker>/do/`, outside the deploy directory, so redeploys keep the data. On Kubernetes this directory is a PVC (W3, with a Spaces mirror on sleep).

Sleep and alarms: an object's data survives the worker sleeping. An alarm set before a worker sleeps wakes it: the host wraps each object class (`workerd.WrapperJS`) to learn alarm times (`setAlarm`, `deleteAlarm`, the start of `alarm()`), keeps them in `<root>/.data/<worker>/alarms.json`, and wakes the worker within about a second of the due time. workerd runs overdue alarms when it starts, so a missed second is not a missed alarm. A worker with an open WebSocket never sleeps (the connection counts as an in-flight request). The wrapper adds a `DPLY_ALARMS` binding to `env`.

Differences: the alarm wake has one-second granularity; the host forgets alarm times if `alarms.json` is lost (the next request to the worker still runs overdue alarms); no `wrangler` migrations beyond listing classes (renames and deletes are not applied).

Sample: `examples/do-counter`, `sh scripts/try-do.sh` (counts across a sleep, an alarm that wakes the sleeping worker, a hibernation WebSocket via `scripts/wsecho.py`). Tests: `go test ./host ./workerd`.

## Facets

A facet is a Durable Object class that runs inside another object with its own SQLite storage: `this.ctx.facets.get("name", () => ({ class: this.ctx.exports.Child }))` returns a stub whose methods are the child's. Both classes go in the migration's `new_sqlite_classes`; the child's data lives in the parent's storage directory and persists across sleeps like any object's. Classes may use the modern `extends DurableObject` style; alarms work the same way (the host wraps `setAlarm`/`deleteAlarm` in place, so the class gets the real state object).

Sample: `examples/do-facets`, `sh scripts/try-facets.sh` (a facet's counter, and an alarm that wakes the sleeping worker).
