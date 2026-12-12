# Events, connections and realtime

An actor can hold WebSocket connections and push events to them. Connections use the Durable Object hibernation API, so a connection's identity, parameters, state and subscriptions are kept with the socket and not in memory. This page uses the `room` actor of `examples/actors-guide`.

```js
const room = actor({
  state: { topic: "general" },
  createConnState: (c, params) => ({ name: params?.name ?? "guest" }),
  onBeforeConnect(c, params) {
    if (params?.token !== "letmein") throw new UserError("bad token", { code: "forbidden" });
  },
  onConnect(c, conn) {
    c.broadcast("joined", conn.state.name, c.conns.length);
    conn.send("welcome", c.state.topic);
  },
  onDisconnect(c, conn) {
    c.broadcast("left", conn.state.name);
  },
  actions: {
    say(c, text) {
      const from = c.conn?.state.name ?? "system";
      c.broadcast("message", { from, text });
      return c.conns.length;
    },
    setName(c, name) {
      if (c.conn) c.conn.state.name = name;
    },
  },
});
```

## Events

An event is a name plus JSON arguments.

- `c.broadcast(event, ...args)` sends the event to every connection that subscribed to `event`.
- `conn.send(event, ...args)` sends it to one connection, subscribed or not (the `welcome` event above).

A client subscribes with `conn.on(event, callback)`, which returns the unsubscribe function:

```js
const conn = client.room.getOrCreate(["lobby"]).connect({ token: "letmein", name: "ann" });
conn.on("message", (m) => console.log(m.from + ": " + m.text));
await new Promise((open) => conn.onOpen(open));
await conn.say("hello");
```

Subscribing is a message to the actor (`{t:"sub", event}`), so an event broadcast before the subscription arrives is missed. Wait for `onOpen` (the client re-subscribes by itself after every reconnect) before relying on the first event. Events are fire-and-forget: there is no replay. If a client needs history, keep it in [SQLite](actors-sqlite.md) or a [stream](actors-streams.md) and fetch it on connect.

Broadcasting also works from timers, workflows and `onRequest`; any code with the context can call it.

## Connecting

```
GET /actors/room/%5B%22lobby%22%5D/connect?params=%7B%22token%22%3A%22letmein%22%7D   (Upgrade: websocket)
```

`params` is any JSON the client wants the actor to see. In order, the actor runs:

1. `onBeforeConnect(c, params)`: throw to refuse. A refused request is answered with an HTTP error and no socket is opened.
2. `createConnState(c, params)` (or a copy of the `connState` option): the connection's own state, for example who it is.
3. `onConnect(c, conn)`: the socket is open. `conn.id`, `conn.params`, `conn.state` and `conn.subs` are available; `c.conns` lists every open connection.

When a client goes away `onDisconnect(c, conn)` runs.

A connection's state is `conn.state`; change it with `conn.state.name = "anna"` (the `setName` action) and it is saved with the socket. Inside an action that was called over a connection, `c.conn` is that connection; for a call over HTTP `c.conn` is undefined, so `say` falls back to `"system"`.

### Authorizing a connection

`onBeforeConnect` is the place to check a token passed in `params`. Throwing a `UserError` refuses the connection (the sample throws code `forbidden`). `params` travel in the URL's query string, so they can show up in logs: send short-lived tokens, not passwords. A browser WebSocket cannot set headers.

## Actions over a connection

A connected client calls actions over the same socket (`await conn.say("hello")`). Errors come back as the same `{code, message, metadata}` as over HTTP. See [actors-client.md](actors-client.md).

## Wire protocol

JSON text frames, if you want to speak to an actor without the client.

| Direction | Frame |
|---|---|
| server to client, on open | `{"t":"init","connId":"..."}` |
| client to server | `{"t":"action","id":1,"name":"say","args":["hi"]}` |
| server to client | `{"t":"result","id":1,"ok":true,"value":...}` or `{"t":"result","id":1,"ok":false,"error":{"code","message"}}` |
| client to server | `{"t":"sub","event":"message"}` and `{"t":"unsub","event":"message"}` |
| server to client | `{"t":"event","event":"message","args":[...]}` |

## Hibernation

A connected socket does not keep an actor in memory. Between messages the Durable Object can be evicted; the next message loads it again, runs `onWake`, and calls the handler with the connection rebuilt from its attachment (id, params, state, subscriptions). `c.vars` is empty after such a wake: rebuild anything you need in `onWake`.

What was checked, and where:

- Connection state, subscriptions and events across an eviction: covered by the library's tests with a fake Durable Object that evicts the instance (`js/actors/test/actors.test.js`).
- On `workerkit serve` a worker with an open WebSocket is never stopped for being idle (the open socket counts as an in-flight request, see [durable-objects.md](durable-objects.md)), so the host does not hibernate it. On Cloudflare the platform does.

## Limits and notes

- Frames are text. Binary messages are decoded as UTF-8 text and parsed as JSON; a frame that does not parse is ignored.
- A socket that fails is treated as a close: `onDisconnect` runs.
- Closing: `conn.close(code, reason)` from the actor, `conn.close()` from the client.
