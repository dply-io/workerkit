// A chat room as an actor (one room per key), with SQLite history, a "message" event and a welcome timer.
// Bundle with: node workers/js/bundle.mjs actors-chat   (writes src/index.js, which is what deploys)
//   GET /                              -> a tiny chat page (uses the client at /client.js)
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

const page = `<!doctype html><meta name=viewport content="width=device-width,initial-scale=1"><title>actors-chat</title>
<style>body{font:16px system-ui;max-width:36rem;margin:2rem auto;padding:0 1rem}#log{border:1px solid #ccc;height:18rem;overflow:auto;padding:.5rem}form{display:flex;gap:.5rem;margin-top:.5rem}input{flex:1;padding:.4rem}</style>
<h1>actors-chat</h1><div id=log></div>
<form id=f><input id=who value=guest size=6><input id=text placeholder="say something" autofocus><button>send</button></form>
<script type=module>
import { createClient } from "/client.js";
const room = createClient(location.origin).chat.getOrCreate(["lobby"]);
const log = document.getElementById("log");
const add = (m) => { const p = document.createElement("div"); p.textContent = m.who + ": " + m.text; log.append(p); log.scrollTop = log.scrollHeight; };
(await room.history()).forEach(add);
room.connect().on("message", add);
f.onsubmit = async (e) => { e.preventDefault(); await room.say(who.value, text.value); text.value = ""; };
</script>`;

const app = setup({
  use: { chat },
  fetch(request) {
    const { pathname } = new URL(request.url);
    if (pathname === "/") return new Response(page, { headers: { "content-type": "text/html; charset=utf-8" } });
    if (pathname === "/client.js") return new Response(clientSource, { headers: { "content-type": "text/javascript; charset=utf-8" } });
    return new Response("not found\n", { status: 404 });
  },
});

export const Actor = app.Actor;
export default app;
