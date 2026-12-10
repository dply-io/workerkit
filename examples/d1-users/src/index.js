// POST /users {name}  -> insert (run), GET /users -> all, GET /users/<id> -> first, GET /raw,
// POST /batch (two inserts atomically), POST /fail (a batch that rolls back), GET /exec
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("d1-users: an example dply base worker.\n\nPOST /users {name}  -> insert (run), GET /users -> all, GET /users/<id> -> first, GET /raw,\nPOST /batch (two inserts atomically), POST /fail (a batch that rolls back), GET /exec\n");
    const url = new URL(req.url);
    await env.DB.exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)");
    if (url.pathname === "/users" && req.method === "POST") {
      const { name } = await req.json();
      const r = await env.DB.prepare("INSERT INTO users (name) VALUES (?1)").bind(name).run();
      return Response.json({ id: r.meta.last_row_id, changes: r.meta.changes });
    }
    if (url.pathname === "/users") {
      const { results } = await env.DB.prepare("SELECT * FROM users ORDER BY id").all();
      return Response.json(results);
    }
    const one = url.pathname.match(/^\/users\/(\d+)$/);
    if (one) {
      const row = await env.DB.prepare("SELECT * FROM users WHERE id = ?").bind(Number(one[1])).first();
      return row ? Response.json(row) : new Response("not found\n", { status: 404 });
    }
    if (url.pathname === "/raw") {
      return Response.json(await env.DB.prepare("SELECT id, name FROM users ORDER BY id").raw({ columnNames: true }));
    }
    if (url.pathname === "/batch") {
      const s = env.DB.prepare("INSERT INTO users (name) VALUES (?)");
      const res = await env.DB.batch([s.bind("batch-a"), s.bind("batch-b"), env.DB.prepare("SELECT count(*) AS n FROM users")]);
      return Response.json({ count: res[2].results[0].n });
    }
    if (url.pathname === "/fail") {
      try {
        await env.DB.batch([env.DB.prepare("INSERT INTO users (name) VALUES ('ghost')"), env.DB.prepare("INSERT INTO missing VALUES (1)")]);
      } catch (e) {
        const { n } = await env.DB.prepare("SELECT count(*) AS n FROM users WHERE name = 'ghost'").first();
        return Response.json({ error: String(e.message ?? e).slice(0, 80), ghostRows: n });
      }
    }
    return new Response("not found\n", { status: 404 });
  },
};
