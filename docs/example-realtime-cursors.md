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
