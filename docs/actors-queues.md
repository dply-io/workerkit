# Queues and raw HTTP

Two ways into an actor besides actions: a **queue**, where a sender drops a message and the actor takes it when it is ready (optionally replying), and **`onRequest`**, where the actor answers plain HTTP itself. The sample is the `jobs` actor of `examples/actors-guide`.

```js
const jobs = actor({
  onQueue(c, name) {
    if (name !== "resize") return;
    for (const m of c.queue.next("resize", { count: 10 })) m.complete({ done: m.body.file, width: 100 });
  },
  onRequest(c, request) {
    const { pathname } = new URL(request.url);
    if (pathname === "/ping") return Response.json({ actor: c.name, key: c.key, method: request.method });
    return new Response("no such path\n", { status: 404 });
  },
  actions: { pending: (c) => c.sql.exec("SELECT COUNT(*) AS n FROM _wk_queue").one().n },
});
```

## Queues

Each actor has named queues, stored in its own SQLite (`_wk_queue`). A sender puts a message on a queue:

```js
await client.jobs.getOrCreate(["j-1"]).send("resize", { file: "a.png" });
```

or over HTTP, `POST /actors/jobs/{key}/queue/resize` with `{"body": {...}}`. The message body is any JSON.

After the message is stored, the actor's `onQueue(c, name)` hook runs. The actor takes messages with `c.queue.next`:

| Call | Returns |
|---|---|
| `c.queue.next(name)` | the oldest message, or `undefined` if the queue is empty |
| `c.queue.next(name, { count: n })` | an array of up to `n` messages, oldest first |

A message is `{ id, name, body, createdAt, complete(value) }`. Taking a message deletes it from the queue immediately. If the actor fails after taking a message and before finishing the work, the message is gone; do the durable part first, or use a [workflow](actors-workflows.md), which keeps its own history and takes messages with `ctx.queue.next`.

If `onQueue` does not take a message, it stays in the queue until some later `onQueue`, action or timer takes it. The sample leaves messages for any queue but `resize`: `pending` reports them.

### Waiting for a reply

`send(queue, body, { wait: ms })` does not return until the actor calls `message.complete(value)` or `ms` pass. The sample's `complete({ done: m.body.file, width: 100 })` is what the sender gets back:

```js
await jobs.send("resize", { file: "a.png" }, { wait: 2000 }); // { done: "a.png", width: 100 }
```

If nothing completes the message in time the sender gets an `ActorError` with code `timeout` (HTTP 408). The message is still in the queue and may be taken later; completing it then has no effect. If `onQueue` throws, the sender gets the error and the message stays queued.

## Raw HTTP: `onRequest`

`ANY /actors/{name}/{key}/request/{path}` calls the actor's `onRequest(c, request)` and returns the `Response` it gives back. Use it for webhooks, file downloads, server-sent events, or an endpoint a third party calls with a URL you cannot change. The actor sees a request to `http://actor/{path}?{query}` with the original method, headers and body.

```
PUT /actors/jobs/%5B%22j-1%22%5D/request/ping?x=1

200 {"actor":"jobs","key":["j-1"],"method":"PUT"}
```

An actor without `onRequest` answers 404 `not_found`. The [stream](actors-streams.md) library is built on this hook.

`onRequest` gets the same context as an action, and state changes are saved when it returns. Nothing in front of `/actors/...` authenticates the caller: see the [production checklist](actors-production.md).
