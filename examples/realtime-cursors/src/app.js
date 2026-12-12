// Multiplayer cursors: one actor per room; every connection moves its own cursor and hears the others.
// Bundle with: node workers/js/bundle.mjs realtime-cursors   (writes src/index.js, which is what deploys)
//   GET /            -> the page (public/index.html): open it in two tabs and move the mouse; it uses the client at /client.js
//   room.connect({name}).move(x, y)   -> everyone connected gets a "cursors" event with {connId: {name, x, y}}
// A connection's state lives in its attachment, so a cursor survives the room sleeping.
import { actor, setup } from "@workerkit/actors";
import clientSource from "@workerkit/actors/client?text";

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


const app = setup({
  use: { room },
  fetch(request) {
    const { pathname } = new URL(request.url);
    if (pathname === "/client.js") return new Response(clientSource, { headers: { "content-type": "text/javascript; charset=utf-8" } });
    return new Response("not found\n", { status: 404 });
  },
});

export const Actor = app.Actor;
export default app;
