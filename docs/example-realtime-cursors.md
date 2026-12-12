# Example: realtime-cursors

Multiplayer cursors. One `room` actor per key; each WebSocket connection has its own state (name, x, y) kept in its attachment, and `move(x, y)` broadcasts the `cursors` event to every connection. `examples/realtime-cursors`.

```
workerkit dev examples/realtime-cursors     # open http://realtime-cursors.localhost:8787/ in two tabs
```

```js
const room = client.room.getOrCreate(["lobby"]);
const conn = room.connect({ name: "ann" });
conn.on("cursors", (all) => console.log(all));   // { connId: { name, x, y } }
await conn.move(10, 20);
```

The page loads the client from the worker's own `/client.js`. Checked by `node scripts/conformance.mjs realtime-cursors` (two connections; one sees the other's move).

The example serves a designed demo page at `/` (`public/index.html`, a static asset) that lets you use it and shows each raw request and response; see its `README.md`.

## The whole worker

The room is one actor. Each WebSocket connection gets its own state, created by `createConnState`, and `onConnect` and `onDisconnect` tell everyone who is in the room:

```js
import { actor, setup } from "@workerkit/actors";

const room = actor({
  createConnState: (c, params) => ({ name: String(params?.name ?? "anon").slice(0, 24), x: 0, y: 0 }),
  onConnect: (c) => c.broadcast("cursors", cursors(c)),
  onDisconnect: (c, conn) => c.broadcast("cursors", cursors(c, conn)),
  actions: {
    move: (c, x, y) => {
      c.conn.state = { ...c.conn.state, x: Number(x) || 0, y: Number(y) || 0 };
      c.broadcast("cursors", cursors(c));
    },
    cursors: (c) => cursors(c),
  },
});
const cursors = (c, gone) => Object.fromEntries(c.conns.filter((k) => k.id !== gone?.id).map((k) => [k.id, k.state]));
```

`wrangler.toml` is the same as [example-hello-actor.md](example-hello-actor.md): one `Actor` class in `new_sqlite_classes`, and `[assets]` for the page.

## The wire format

The client is a thin layer over one WebSocket per connection. The page loads it from the worker's own `/client.js`.

```
WebSocket /actors/room/%5B%22lobby%22%5D/connect?params=%7B%22name%22%3A%22ann%22%7D

client -> {"t":"action","id":1,"name":"move","args":[0.4,0.6]}
server -> {"t":"result","id":1,"ok":true,"value":null}
server -> {"t":"event","event":"cursors","args":[{"<connId>":{"name":"ann","x":0.4,"y":0.6}}]}
```

Positions are sent as fractions of the stage, so different screen sizes line up.

## What to notice

- **Connection state lives in the socket's attachment.** A cursor survives the room sleeping, because the state is saved with the connection, not in memory.
- **`c.broadcast` reaches every connection**, including the sender. One action fans out to the room.
- **The room sleeps when everyone leaves.** An idle room costs nothing on the hosted service, and wakes at the next connection.
- **Rooms are keys.** `getOrCreate(["lobby"])` and `getOrCreate(["team-b"])` are separate rooms with separate cursors.

## Try it

Run it with `workerkit dev examples/realtime-cursors`, open `http://realtime-cursors.localhost:8787/` in two tabs and move the mouse. Or open the hosted copy on the [demos page](https://base.dply.io/demos). The page's Wire panel shows each frame it sends.

## Not covered

No cursor smoothing beyond a CSS transition, and no per-room limits. The example is WebSocket only, so there are no plain HTTP calls to show.

## Next

[actors-realtime.md](actors-realtime.md) covers events, connection state and hibernation in full. [actors-client.md](actors-client.md) is the client reference.
