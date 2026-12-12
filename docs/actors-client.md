# The client

`@workerkit/actors/client` talks to a worker that called `setup()`. It is plain ESM with no dependencies, built on the global `fetch` and `WebSocket`, so it works in Node 22 or later, in browsers and in other workers.

```js
import { createClient } from "@workerkit/actors/client";

const client = createClient("http://actors-guide.localhost:18731");
```

`createClient(url, options)`:

| Option | Meaning |
|---|---|
| `fetch` | a `fetch` to use instead of the global one (tests, service bindings) |
| `WebSocket` | a WebSocket class instead of the global one |
| `token` | sent as `Authorization: Bearer <token>` on REST calls and as `?token=` on the WebSocket, which cannot carry headers. Use it when a gateway or a guard in front of the worker checks a token ([production checklist](actors-production.md)) |

`url` is the worker's address. A trailing slash is ignored, `http` becomes `ws` for sockets. With TypeScript, `createClient<typeof app.use>(url)` types every action (`index.d.ts`); without it, any name is accepted.

## Getting an actor

`client.<name>` is the actor type, named as in `setup({ use: { counter } })`. On it:

| Call | Meaning |
|---|---|
| `getOrCreate(key, { input })` | a handle to the actor; it is created by the first call that reaches it |
| `get(key)` | a handle for an actor that must already exist: an action or `send` on one that was never created fails with `actor_not_found` |
| `create(key, { input })` | the same as `getOrCreate` (an existing actor is returned as is: its `onCreate` already ran) |

`key` is a string, an array of strings, or omitted (the empty key). A string `"a"` and `["a"]` are the same actor; numbers are turned into strings. None of these calls touches the network: the handle is cheap, make as many as you like.

```js
const counter = client.counter.getOrCreate(["c-1"], { input: { start: 10 } });
```

`input` only matters on the call that creates the actor ([actors-state.md](actors-state.md#state)).

## Calling actions

Any property of a handle is an action. Arguments and results are JSON; the call is a `POST` and returns a promise.

```js
await counter.increment();        // 11
await counter.increment(5);       // 16
await counter.get();              // { count: 16, calls: 2 }
await counter.action("increment", 1); // the same, by name (use it for names that clash with handle members)
```

Over HTTP the same call is:

```
POST /actors/counter/%5B%22c-1%22%5D/action/increment
{"args":[5],"input":{"start":10},"create":true}

200 {"ok":true,"value":16}
```

Failures reject with an `ActorError` (`code`, `message`, `metadata`):

```js
import { ActorError } from "@workerkit/actors/client";
try { await counter.decrement(100); }
catch (e) { if (e instanceof ActorError && e.code === "below_zero") console.log(e.metadata); } // { count: 16 }
```

A response that is not the actor protocol (an HTML page, a 502 from a proxy) rejects with code `bad_response` and the HTTP status. The codes are listed in [actors-reference.md](actors-reference.md).

Handles are not thenables: `await client.counter.getOrCreate("a")` returns the handle itself.

## Connections

`handle.connect(params)` opens a WebSocket (see [actors-realtime.md](actors-realtime.md)) and returns a connection with the same action methods plus:

| Member | Meaning |
|---|---|
| `on(event, callback)` | subscribe; returns an unsubscribe function. Re-subscribed after reconnects |
| `onOpen(callback)`, `onClose(callback)` | connection state; both return a function that removes the callback |
| `action(name, ...args)` | call an action over the socket |
| `close()` | close for good; stops reconnecting and rejects pending calls with `connection_closed` |

```js
const conn = client.room.getOrCreate(["lobby"]).connect({ token: "letmein", name: "ann" });
conn.on("message", (m) => console.log(m.from, m.text));
await new Promise((open) => conn.onOpen(open));
await conn.say("hello"); // an action over the socket
conn.close();
```

- Calls made before the socket opens wait for it.
- If the socket drops, calls in flight reject with `connection_lost`; the client reconnects with a delay of 250 ms doubling up to 10 s, re-sends its subscriptions, and runs `onOpen` again.
- `params` go in the URL query string (`params=<json>`).

**A refused connection is retried forever.** If `onBeforeConnect` throws, or a token guard answers 401, the socket never opens and the client keeps retrying; `onOpen` never fires, `onClose` fires on each attempt, and calls like `conn.say(...)` wait for an open that does not come (they did not settle in 5 seconds in the check). Treat "no `onOpen` within a few seconds" as a refusal, and call `conn.close()`. See [troubleshooting](actors-troubleshooting.md).

**`.connect()` creates the actor**, even on a handle from `get()`.

## Queues

```js
await handle.send("resize", { file: "a.png" });                    // returns when the message is stored
await handle.send("resize", { file: "a.png" }, { wait: 2000 });    // returns what the actor passed to complete()
```

A `wait` that expires rejects with `timeout`. See [actors-queues.md](actors-queues.md).

## Raw HTTP and other clients

Nothing needs the client: the protocol is plain HTTP and WebSocket frames, documented on [actors-realtime.md](actors-realtime.md), [actors-queues.md](actors-queues.md) and [actors-architecture.md](actors-architecture.md). From any language, `POST /actors/{name}/{key}/action/{action}` with `{"args": [...]}` is an action call; the key is `encodeURIComponent(JSON.stringify(["c-1"]))`.

If your worker has its own routes, call the actors from inside the worker with the client's `fetch` option, or directly through the Durable Object binding.
