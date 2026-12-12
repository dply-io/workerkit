// The samples in docs/workers/actors*.md, one actor per page, run by workers/scripts/actors-guide-check.mjs.
// Bundle with: node workers/js/bundle.mjs actors-guide   (writes src/index.js, which is what deploys)
import { actor, setup, UserError } from "@workerkit/actors";
import { workflow, FatalError, Loop } from "@workerkit/workflows";
import { stream } from "@workerkit/streams";

// ---- state, vars, actions, lifecycle (actors-state.md)
const counter = actor({
  state: { count: 0 },
  vars: { calls: 0 },
  createState: (c, input) => ({ count: input?.start ?? 0 }),
  onCreate: (c, input) => c.log.info("created", c.key, input),
  onWake: (c) => { c.vars.wokeAt = Date.now(); },
  onSleep: (c) => c.log.info("going to sleep at", c.state.count),
  actions: {
    increment(c, by = 1) {
      c.vars.calls++;
      c.state.count += by;
      c.broadcast("count", c.state.count);
      return c.state.count;
    },
    decrement(c, by = 1) {
      if (c.state.count - by < 0) throw new UserError("count would go below zero", { code: "below_zero", metadata: { count: c.state.count } });
      c.state.count -= by;
      return c.state.count;
    },
    get: (c) => ({ count: c.state.count, calls: c.vars.calls }),
    broken: () => { throw new Error("database password is hunter2"); },
    reset: (c) => c.destroy(),
  },
});

// ---- connections and events (actors-realtime.md)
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

// ---- schedules (actors-schedules.md)
const reminders = actor({
  state: { fired: [], ticks: 0 },
  onWake: (c) => c.cron.every(1000, "tick"), // re-registering by action name replaces it, so every wake is safe
  actions: {
    remindIn(c, ms, text) { return c.schedule.after(ms, "fire", text); },
    cancel(c, id) { c.schedule.cancel(id); },
    fire(c, text) { c.state.fired.push(text); },
    tick(c) { c.state.ticks++; },
    stopTicks(c) { c.cron.clear("tick"); },
    nightly(c) { c.cron.set("0 3 * * *", "fire", "nightly"); return c.sql.exec("SELECT at FROM _wk_timers WHERE ckey = 'cron:fire'").toArray()[0]?.at ?? null; },
    status: (c) => ({ fired: c.state.fired, ticks: c.state.ticks }),
  },
});

// ---- SQLite (actors-sqlite.md)
const notes = actor({
  onMigrate(c) {
    c.sql.exec("CREATE TABLE IF NOT EXISTS notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL, at INTEGER NOT NULL)");
    const cols = c.db.execute("PRAGMA table_info(notes)").map((r) => r.name); // add a column once, on the next wake
    if (!cols.includes("tag")) c.sql.exec("ALTER TABLE notes ADD COLUMN tag TEXT");
  },
  actions: {
    add: (c, body, tag = null) => c.db.execute("INSERT INTO notes (body, at, tag) VALUES (?, ?, ?) RETURNING id, body, tag", body, Date.now(), tag)[0],
    list: (c, limit = 20) => c.db.execute("SELECT id, body, tag FROM notes ORDER BY id DESC LIMIT ?", limit),
    count: (c) => c.sql.exec("SELECT COUNT(*) AS n FROM notes").one().n,
  },
});

// ---- queues and raw HTTP (actors-queues.md)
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

// ---- workflows (actors-workflows.md)
const order = actor(workflow(async (ctx, input) => {
  const reserved = await ctx.step({
    name: "reserve",
    run: () => ({ item: input.item, id: "r-1" }),
    rollback: (s, out) => s.log.info("releasing", out.id), // runs, in reverse order, if the run fails terminally
  });
  const quote = await ctx.step({ name: "quote", maxRetries: 3, retryBackoffBase: 20, run: (s) => { if (s.attempt < 3) throw new Error("upstream busy"); return { total: 42, attempts: s.attempt }; } });
  await ctx.sleep("settle", 300);
  const both = await ctx.join("lookups", {
    tax: async (b) => b.step("tax", () => 0.2),
    stock: async (b) => b.step("stock", () => 7),
  });
  const first = await ctx.race("fastest", [
    { name: "mirror-a", run: async (b) => { await b.sleep("a", 50); return "a"; } },
    { name: "mirror-b", run: async (b) => { await b.sleep("b", 5000); return "b"; } },
  ]);
  const approval = await ctx.queue.next("approve", { timeout: 60_000 });
  if (!approval) throw new FatalError("not approved in time");
  approval.complete({ accepted: true }); // answers a sender that used send(..., { wait })
  const v = await ctx.getVersion("add-receipt", 2);
  return ctx.step("ship", () => ({ shipped: reserved.item, total: quote.total, attempts: quote.attempts, ...both, winner: first.winner, by: approval.body?.by ?? null, version: v }));
}, { onError: (c, e) => c.log.warn("workflow event", e.type, e.step ?? "") }));

const poller = actor(workflow(async (ctx) => {
  const n = await ctx.loop({ name: "poll", state: 0, run: async (b, i) => (i >= 2 ? Loop.break(i) : Loop.continue(i + 1)) });
  return n;
}));

// sleeps longer than the host's idle timeout: the worker is stopped meanwhile and the alarm wakes it
const napper = actor(workflow(async (ctx) => {
  const before = await ctx.step("before", () => Date.now());
  await ctx.sleep("nap", 6000);
  return ctx.step("after", () => ({ sleptMs: Date.now() - before }));
}));

const doomed = actor(workflow(async (ctx) => {
  await ctx.step({ name: "charge", run: () => ({ id: "ch_1" }), rollback: (s, out) => s.log.info("refunding", out.id) });
  await ctx.step({ name: "ship", maxRetries: 0, run: () => { throw new FatalError("out of stock"); } });
}));

// ---- streams (actors-streams.md)
const events = actor(stream({ contentType: "application/json", longPollMs: 5000, sseMs: 3000 }));

const app = setup({
  use: { counter, room, reminders, notes, jobs, order, poller, napper, doomed, events },
  fetch(request) {
    if (new URL(request.url).pathname === "/") return new Response("actors-guide\n");
    return new Response("not found\n", { status: 404 });
  },
});

// ---- production (actors-production.md): /actors/... is open to anyone unless the worker closes it, as here
const enc = new TextEncoder();
const same = (a, b) => a.length === b.length && crypto.subtle.timingSafeEqual(enc.encode(a), enc.encode(b));
const guarded = {
  fetch(request, env, ctx) {
    const url = new URL(request.url);
    const api = url.pathname.startsWith("/actors/") && !url.pathname.startsWith("/actors/_inspect/"); // the inspector has its own token
    if (api) {
      const given = request.headers.get("authorization")?.replace(/^Bearer /, "") ?? url.searchParams.get("token") ?? "";
      if (!env.ACTORS_API_TOKEN || !same(given, env.ACTORS_API_TOKEN)) return new Response("unauthorized\n", { status: 401 }); // closed when no token is set
    }
    return app.fetch(request, env, ctx);
  },
};

export const Actor = app.Actor;
export default guarded;
