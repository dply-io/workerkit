// A chat room as an actor (one room per key), with SQLite history, a "message" event and a welcome timer.
// Bundle with: node workers/js/bundle.mjs actors-chat   (writes src/index.js, which is what deploys)
//   GET /                              -> the chat page (public/index.html); /client.js is the JS client it uses
//   POST /actors/chat/<key>/action/say  {"args":["ann","hi"]}
import { actor, setup } from "@workerkit/actors";
import clientSource from "@workerkit/actors/client?text";

const post = (c, who, text) => {
  const m = c.db.execute("INSERT INTO messages (who, text, at) VALUES (?, ?, ?) RETURNING id, who, text, at", String(who).slice(0, 40), String(text).slice(0, 500), Date.now())[0];
  c.broadcast("message", m);
  return m;
};

const chat = actor({
  onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS messages (id INTEGER PRIMARY KEY, who TEXT, text TEXT, at INTEGER)"),
  onCreate: (c) => { c.log.info("room created"); c.schedule.after(1000, "welcome"); },
  actions: {
    say: (c, who, text) => post(c, who, text),
    history: (c, limit = 50) => c.db.execute("SELECT id, who, text, at FROM (SELECT * FROM messages ORDER BY id DESC LIMIT ?) ORDER BY id", limit),
    welcome: (c) => post(c, "room", "welcome"),
  },
});


const app = setup({
  use: { chat },
  fetch(request) {
    const { pathname } = new URL(request.url);
    if (pathname === "/client.js") return new Response(clientSource, { headers: { "content-type": "text/javascript; charset=utf-8" } });
    return new Response("not found\n", { status: 404 });
  },
});

export const Actor = app.Actor;
export default app;
