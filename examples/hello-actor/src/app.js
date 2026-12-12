// The smallest actor (public/index.html is the demo page): one counter-and-greeting-log per name, state in SQLite, called over RPC.
// Bundle with: node workers/js/bundle.mjs hello-actor   (writes src/index.js, which is what deploys)
//   POST /actors/hello/<key>/action/greet {"args":["ann"]}   -> {ok, value: {n, message}}
//   POST /actors/hello/<key>/action/history                  -> the greetings so far
// From code: createClient(url).hello.getOrCreate(["ann"]).greet("ann")   (workers/js/actors/client.js)
import { actor, setup } from "@workerkit/actors";

const hello = actor({
  onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS greetings (id INTEGER PRIMARY KEY, message TEXT)"),
  actions: {
    greet: (c, who = "world") => {
      const message = `hello, ${String(who).slice(0, 40)}`;
      const { id } = c.db.execute("INSERT INTO greetings (message) VALUES (?) RETURNING id", message)[0];
      return { n: id, message };
    },
    history: (c) => c.db.execute("SELECT id, message FROM greetings ORDER BY id"),
  },
});

const app = setup({
  use: { hello },
  fetch: (request) => new URL(request.url).pathname === "/" ? new Response("hello-actor: see the comments in app.js\n") : new Response("not found\n", { status: 404 }),
});

export const Actor = app.Actor;
export default app;
