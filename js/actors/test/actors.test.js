import { test, mock } from "node:test";
import assert from "node:assert/strict";
import { actor, setup, UserError, nextCron, readOnlySql } from "../index.js";
import { createClient, ActorError } from "../client.js";
import { FakeNamespace, fakeWebSocketClass, isUpgrade } from "../testing/fake-do.js";

const K = (name, key = ["a"]) => name + "\u0000" + JSON.stringify(key);
const path = (name, key, rest) => `http://w/actors/${name}/${encodeURIComponent(JSON.stringify(key))}/${rest}`;

function boot(use, extra = {}) {
  const app = setup({ use, ...extra });
  const env = { ACTORS_INSPECT_TOKEN: "s3cret" };
  const ns = new FakeNamespace(app.Actor, env);
  env.ACTORS = ns;
  const call = async (name, key, action, ...args) => (await app.fetch(new Request(path(name, key, `action/${action}`), { method: "POST", body: JSON.stringify({ args }) }), env)).json();
  const ws = async (name, key, params) => {
    const u = path(name, key, "connect") + (params === undefined ? "" : `?params=${encodeURIComponent(JSON.stringify(params))}`);
    const res = await app.fetch(new Request(u, { headers: { Upgrade: "websocket" } }), env);
    assert.ok(isUpgrade(res), "expected an upgrade, got " + res.status);
    const got = [];
    res.webSocket.onmessage = (e) => got.push(JSON.parse(e.data));
    return { sock: res.webSocket, got, send: (o) => res.webSocket.send(JSON.stringify(o)) };
  };
  return { app, env, ns, call, ws, id: (n, k) => ns.idFromName(K(n, k)) };
}
const flush = () => new Promise((r) => setTimeout(r, 5));

const counter = actor({
  state: { n: 0 },
  actions: {
    inc: (c, by = 1) => (c.state.n += by),
    boom: () => { throw new Error("secret detail"); },
    nope: () => { throw new UserError("not allowed", { code: "denied" }); },
    __hidden: () => "x",
  },
});

test("an action round trip through app.fetch, and other paths fall through", async () => {
  const t = boot({ counter }, { fetch: () => new Response("hi") });
  assert.deepEqual(await t.call("counter", ["a"], "inc", 2), { ok: true, value: 2 });
  assert.deepEqual(await t.call("counter", ["a"], "inc"), { ok: true, value: 3 });
  assert.equal(await (await t.app.fetch(new Request("http://w/other"), t.env)).text(), "hi");
  assert.equal((await t.app.fetch(new Request("http://w/actors/nope/%5B%5D/action/x", { method: "POST" }), t.env)).status, 404);
  assert.equal((await t.call("counter", ["a"], "__hidden")).error.code, "forbidden");
  assert.equal((await t.call("counter", ["a"], "missing")).error.code, "action_not_found");
});

test("get on an actor that was never created answers actor_not_found", async () => {
  const t = boot({ counter });
  const r = await t.app.fetch(new Request(path("counter", ["z"], "action/inc"), { method: "POST", body: JSON.stringify({ args: [], create: false }) }), t.env);
  assert.equal(r.status, 404);
  assert.equal((await r.json()).error.code, "actor_not_found");
});

test("UserError reaches the caller with its code; other errors do not leak", async () => {
  const t = boot({ counter });
  const origErr = console.error; console.error = () => {};
  try {
    assert.deepEqual((await t.call("counter", ["a"], "nope")).error, { code: "denied", message: "not allowed" });
    const e = (await t.call("counter", ["a"], "boom")).error;
    assert.equal(e.code, "internal_error");
    assert.ok(!JSON.stringify(e).includes("secret detail"));
  } finally { console.error = origErr; }
});

test("state, onCreate once, onWake each wake, vars rebuilt: all across hibernate()", async () => {
  const log = [];
  const a = actor({
    createState: (c, input) => ({ n: input?.start ?? 0 }),
    createVars: () => ({ woke: 0 }),
    onCreate: (c, input) => log.push("create"),
    onWake: (c) => { c.vars.woke++; log.push("wake" + c.vars.woke); },
    onSleep: () => log.push("sleep"),
    actions: { inc: (c) => ++c.state.n, vars: (c) => c.vars.woke },
  });
  const t = boot({ a });
  const r = await t.app.fetch(new Request(path("a", ["k"], "action/inc"), { method: "POST", body: JSON.stringify({ args: [], input: { start: 10 } }) }), t.env);
  assert.equal((await r.json()).value, 11);
  await t.ns.hibernate(t.id("a", ["k"]));
  assert.equal((await t.call("a", ["k"], "inc")).value, 12);
  assert.deepEqual(log, ["create", "wake1", "sleep", "wake1"]);
});

test("broadcast reaches subscribed sockets only; conn.send reaches one; attachments survive hibernation", async () => {
  const room = actor({
    connState: { who: null },
    onConnect: (c, conn) => { conn.state.who = conn.params.name; },
    actions: {
      say: (c, text) => c.broadcast("msg", c.conn.state.who, text),
      whisper: (c) => c.conn.send("private", "psst"),
      who: (c) => c.conn.state.who,
    },
  });
  const t = boot({ room });
  const a = await t.ws("room", ["r"], { name: "ann" });
  const b = await t.ws("room", ["r"], { name: "bob" });
  await flush();
  assert.equal(a.got[0].t, "init");
  a.send({ t: "sub", event: "msg" });
  await t.ns.idle();
  await t.ns.hibernate(t.id("room", ["r"])); // instance gone; sockets + attachments stay
  b.send({ t: "action", id: 1, name: "say", args: ["hello"] });
  await t.ns.idle(); await flush();
  assert.deepEqual(a.got.filter((m) => m.t === "event"), [{ t: "event", event: "msg", args: ["bob", "hello"] }]);
  assert.deepEqual(b.got.filter((m) => m.t === "event"), []); // bob never subscribed
  assert.deepEqual(b.got.find((m) => m.t === "result"), { t: "result", id: 1, ok: true, value: null });
  a.send({ t: "action", id: 2, name: "whisper", args: [] });
  a.send({ t: "action", id: 3, name: "who", args: [] });
  await t.ns.idle(); await flush();
  assert.ok(a.got.some((m) => m.event === "private"));
  assert.equal(a.got.find((m) => m.id === 3).value, "ann"); // conn state came back from the attachment
  a.send({ t: "unsub", event: "msg" });
  await t.ns.idle();
  assert.deepEqual(t.ns.sockets(t.id("room", ["r"])).map((s) => s.deserializeAttachment().subs), [[], []]);
});

test("onBeforeConnect can refuse; onDisconnect runs when the client closes", async () => {
  const seen = [];
  const r = actor({ onBeforeConnect: (c, p) => { if (!p?.ok) throw new UserError("no", { code: "no" }); }, onDisconnect: (c, conn) => seen.push(conn.id) });
  const t = boot({ r });
  const res = await t.app.fetch(new Request(path("r", ["x"], "connect"), { headers: { Upgrade: "websocket" } }), t.env);
  assert.equal(res.status, 403);
  const s = await t.ws("r", ["x"], { ok: true });
  await flush();
  s.sock.close();
  await t.ns.idle();
  assert.equal(seen.length, 1);
});

test("schedule.after multiplexes timers on one alarm and fires the right action", async () => {
  mock.timers.enable({ apis: ["Date"], now: 1_000_000 });
  try {
    const a = actor({
      state: { fired: [] },
      actions: {
        arm: (c) => { c.schedule.after(5000, "mark", "late"); c.schedule.after(1000, "mark", "soon"); const id = c.schedule.after(2000, "mark", "cancelled"); c.schedule.cancel(id); },
        mark: (c, x) => c.state.fired.push(x),
        fired: (c) => c.state.fired,
      },
    });
    const t = boot({ a });
    const id = t.id("a", ["a"]);
    await t.call("a", ["a"], "arm");
    assert.equal(t.ns.alarm(id), 1_001_000); // earliest wins
    await t.ns.fireAlarm(id); // nothing due yet at this clock? soon is: time has not moved, so nothing fires
    assert.deepEqual((await t.call("a", ["a"], "fired")).value, []);
    mock.timers.setTime(1_001_500);
    await t.ns.fireAlarm(id);
    assert.deepEqual((await t.call("a", ["a"], "fired")).value, ["soon"]);
    assert.equal(t.ns.alarm(id), 1_005_000); // re-armed for the next timer
    await t.ns.hibernate(id);
    mock.timers.setTime(1_006_000);
    await t.ns.fireAlarm(id);
    assert.deepEqual((await t.call("a", ["a"], "fired")).value, ["soon", "late"]);
    assert.equal(t.ns.alarm(id), null);
  } finally { mock.timers.reset(); }
});

test("cron.every repeats and is not duplicated by re-registering", async () => {
  mock.timers.enable({ apis: ["Date"], now: 0 });
  try {
    const a = actor({ state: { ticks: 0 }, onWake: (c) => c.cron.every(60_000, "tick"), actions: { tick: (c) => c.state.ticks++, ticks: (c) => c.state.ticks } });
    const t = boot({ a });
    const id = t.id("a", ["a"]);
    await t.call("a", ["a"], "ticks");
    await t.ns.hibernate(id);
    await t.call("a", ["a"], "ticks"); // wakes again, registers again
    assert.equal(t.ns.storage(id).sql.exec("SELECT COUNT(*) AS n FROM _wk_timers").one().n, 1);
    for (let i = 1; i <= 3; i++) { mock.timers.setTime(i * 60_000); await t.ns.fireAlarm(id); }
    assert.equal((await t.call("a", ["a"], "ticks")).value, 3);
    assert.equal(t.ns.alarm(id), 4 * 60_000);
  } finally { mock.timers.reset(); }
});

test("cron expressions", () => {
  const at = (s) => Date.parse(s);
  assert.equal(nextCron("*/15 * * * *", at("2026-01-01T10:07:00Z")), at("2026-01-01T10:15:00Z"));
  assert.equal(nextCron("0 9 * * 1", at("2026-01-01T10:00:00Z")), at("2026-01-05T09:00:00Z")); // next Monday
  assert.equal(nextCron("30 2 1 * *", at("2026-01-15T00:00:00Z")), at("2026-02-01T02:30:00Z"));
  assert.equal(nextCron("0 0 29 2 *", at("2026-01-01T00:00:00Z")), at("2028-02-29T00:00:00Z"));
  assert.equal(nextCron("0 0 * * 7", at("2026-01-01T00:00:00Z")), at("2026-01-04T00:00:00Z")); // 7 = Sunday
  assert.throws(() => nextCron("* * * *"));
  assert.throws(() => nextCron("61 * * * *"));
});

test("c.cron.set schedules the next match", async () => {
  mock.timers.enable({ apis: ["Date"], now: Date.parse("2026-01-01T10:07:30Z") });
  try {
    const a = actor({ actions: { go: (c) => c.cron.set("*/5 * * * *", "noop"), noop: () => {} } });
    const t = boot({ a });
    await t.call("a", ["a"], "go");
    assert.equal(t.ns.alarm(t.id("a", ["a"])), Date.parse("2026-01-01T10:10:00Z"));
  } finally { mock.timers.reset(); }
});

test("a queue with wait: the consumer completes and the sender gets the value", async () => {
  const q = actor({
    actions: { drain: (c) => c.queue.next("jobs", { count: 10 }).length },
    onQueue: (c, name) => { const m = c.queue.next(name); if (m) m.complete({ doubled: m.body.n * 2 }); },
  });
  const t = boot({ q });
  const send = async (body) => (await t.app.fetch(new Request(path("q", ["a"], "queue/jobs"), { method: "POST", body: JSON.stringify(body) }), t.env)).json();
  assert.deepEqual(await send({ body: { n: 4 }, wait: 1000 }), { ok: true, value: { doubled: 8 } });
  assert.deepEqual(await send({ body: { n: 1 } }), { ok: true, value: null });
});

test("a queue wait times out when nobody consumes", async () => {
  const q = actor({ actions: { depth: (c) => c.queue.next("jobs", { count: 10 }).length } });
  const t = boot({ q });
  const r = await t.app.fetch(new Request(path("q", ["a"], "queue/jobs"), { method: "POST", body: JSON.stringify({ body: 1, wait: 20 }) }), t.env);
  assert.equal((await r.json()).error.code, "timeout");
  assert.equal((await t.call("q", ["a"], "depth")).value, 1); // still queued, oldest first
});

test("c.db and onMigrate, onRequest, and destroy", async () => {
  const a = actor({
    onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, v TEXT)"),
    onRequest: (c, req) => new Response("req " + new URL(req.url).pathname + " " + req.method),
    actions: {
      add: (c, v) => c.db.execute("INSERT INTO t (v) VALUES (?) RETURNING id", v)[0].id,
      all: (c) => c.db.execute("SELECT * FROM t"),
      bye: (c) => c.destroy(),
    },
  });
  const t = boot({ a });
  assert.equal((await t.call("a", ["a"], "add", "x")).value, 1);
  assert.deepEqual((await t.call("a", ["a"], "all")).value, [{ id: 1, v: "x" }]);
  assert.equal(await (await t.app.fetch(new Request(path("a", ["a"], "request/deep/path?x=1"), { method: "PUT", body: "z" }), t.env)).text(), "req /deep/path PUT");
  await t.call("a", ["a"], "bye");
  assert.deepEqual((await t.call("a", ["a"], "all")).value, []); // reborn empty
});

const insp = (t, p, init = {}, token = "s3cret") => t.app.fetch(new Request("http://w/actors/_inspect/" + p, { ...init, headers: token ? { authorization: "Bearer " + token } : {} }), t.env);

test("inspector: 401 without or with a wrong token, and without the env var", async () => {
  const t = boot({ counter });
  assert.equal((await insp(t, "actors", {}, null)).status, 401);
  assert.equal((await insp(t, "actors", {}, "nope")).status, 401);
  assert.equal((await insp(t, "actors", {}, "s3cret-and-more")).status, 401);
  delete t.env.ACTORS_INSPECT_TOKEN;
  assert.equal((await insp(t, "actors", {}, "anything")).status, 401);
  assert.equal((await insp(t, "actors", {}, "")).status, 401);
});

test("inspector lists actors, shows state, tables, and refuses writes", async () => {
  const a = actor({
    onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, v TEXT)"),
    state: { n: 1 },
    actions: { add: (c, v) => { c.db.execute("INSERT INTO t (v) VALUES (?)", v); c.schedule.after(9999, "add", "later"); }, gone: (c) => c.destroy() },
  });
  const t = boot({ a });
  await t.call("a", ["one"], "add", "x");
  await t.call("a", ["two"], "add", "y");
  const list = await (await insp(t, "actors")).json();
  assert.deepEqual(list.actors.map((x) => [x.name, x.key]), [["a", ["one"]], ["a", ["two"]]]);
  await t.call("a", ["two"], "gone");
  assert.equal((await (await insp(t, "actors")).json()).actors.length, 1);
  const enc = encodeURIComponent(JSON.stringify(["one"]));
  const st = await (await insp(t, `a/${enc}/state`)).json();
  assert.equal(st.state.n, 1);
  assert.equal(st.timers[0].action, "add");
  assert.deepEqual(st.queues, {});
  assert.deepEqual(st.connections, []);
  assert.deepEqual((await (await insp(t, `a/${enc}/db/tables`)).json()).tables, ["t"]);
  const q = (sql) => insp(t, `a/${enc}/db/query`, { method: "POST", body: JSON.stringify({ sql }) });
  assert.deepEqual((await (await q("SELECT v FROM t")).json()).rows, [{ v: "x" }]);
  assert.equal((await q("PRAGMA table_info(t)")).status, 200);
  for (const bad of ["DELETE FROM t", "SELECT * FROM _wk_meta", "select * from _WK_timers", "INSERT INTO t (v) VALUES ('z')", "SELECT 1; DROP TABLE t", "WITH x AS (SELECT 1) DELETE FROM t", "PRAGMA writable_schema=1", "DROP TABLE t"]) {
    assert.equal((await q(bad)).status, 400, bad);
  }
  // a comment marker inside a string must not hide a second statement
  for (const bad of ["SELECT '--'; DELETE FROM t", "SELECT '/*'; DELETE FROM t; SELECT '*/'", "SELECT 1) ; DELETE FROM t; --", "SELECT 'x"]) {
    assert.equal((await q(bad)).status, 400, bad);
  }
  assert.equal((await q("SELECT 1 AS n FROM t) UNION SELECT 2 AS n FROM (SELECT 1")).status, 200); // still only reads
  assert.equal(readOnlySql("select 1 -- trailing").error, undefined);
  assert.equal(readOnlySql("SELECT ';' AS s").error, undefined);
  assert.deepEqual((await (await q("SELECT COUNT(*) AS n FROM t")).json()).rows, [{ n: 1 }]);
});

test("inspector workflow route: null without the table, status and history with it, 404 for a missing actor", async () => {
  const a = actor({ onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS _wk_wf_run (id INTEGER PRIMARY KEY, status TEXT, last TEXT, history TEXT)"), actions: { run: (c) => c.sql.exec("INSERT INTO _wk_wf_run VALUES (1, 'running', '', ?)", JSON.stringify({ status: "running", steps: [{ name: "a" }] })) } });
  const plain = actor({ actions: { hi: () => 1 } });
  const t = boot({ a, plain });
  const enc = (k) => encodeURIComponent(JSON.stringify([k]));
  await t.call("a", ["w"], "run");
  await t.call("plain", ["p"], "hi");
  assert.deepEqual(await (await insp(t, `a/${enc("w")}/workflow`)).json(), { workflow: { status: "running", history: { status: "running", steps: [{ name: "a" }] } } });
  assert.deepEqual(await (await insp(t, `plain/${enc("p")}/workflow`)).json(), { workflow: null });
  assert.equal((await insp(t, `plain/${enc("nope")}/workflow`)).status, 404);
  assert.equal((await insp(t, `a/${enc("w")}/workflow`, {}, null)).status, 401);
});

test("the client, with app.fetch as its fetch: actions, handles, errors, queues", async () => {
  const room = actor({ state: { n: 0 }, onQueue: (c, n) => c.queue.next(n).complete("done"), actions: { inc: (c, by) => (c.state.n += by), nope: () => { throw new UserError("no", { code: "no_way" }); } } });
  const t = boot({ room });
  const client = createClient("http://w", { fetch: (u, init) => t.app.fetch(new Request(u, init), t.env) });
  const h = client.room.getOrCreate("a");
  assert.equal(await h.inc(2), 2);
  assert.equal(await client.room.getOrCreate(["a"]).inc(3), 5); // string key and array key are the same actor
  assert.equal(await h.send("jobs", { x: 1 }, { wait: 500 }), "done");
  await assert.rejects(h.nope(), (e) => e instanceof ActorError && e.code === "no_way");
  await assert.rejects(client.room.get("fresh").inc(1), (e) => e.code === "actor_not_found");
  assert.equal(await client.room.get("a").inc(1), 6);
  await assert.rejects(client.room.get("fresh").send("jobs", 1), (e) => e.code === "actor_not_found"); // get() never creates, not even by send
  assert.equal(await client.room.get("a").send("jobs", 1, { wait: 500 }), "done");
  assert.equal(await h.then, undefined); // handles are not thenables
});

test("the client's connect: events, actions over the socket, unsubscribe, reconnect", async () => {
  const room = actor({
    actions: { say: (c, t) => c.broadcast("msg", t), fail: () => { throw new UserError("bad", { code: "bad" }); } },
  });
  const t = boot({ room });
  const f = (u, init) => t.app.fetch(new Request(u, init), t.env);
  const client = createClient("http://w", { fetch: f, WebSocket: fakeWebSocketClass(f) });
  const h = client.room.getOrCreate(["lobby"]);
  const conn = h.connect({ name: "x" });
  const got = [];
  const off = conn.on("msg", (m) => got.push(m));
  assert.equal(await conn.say("one"), null);
  await flush();
  assert.deepEqual(got, ["one"]);
  await assert.rejects(conn.fail(), (e) => e.code === "bad");
  off();
  await conn.say("two");
  await flush();
  assert.deepEqual(got, ["one"]);
  // drop the socket from the server side; the client reconnects and re-subscribes
  conn.on("msg", (m) => got.push(m));
  await flush();
  const id = t.id("room", ["lobby"]);
  for (const s of t.ns.sockets(id)) s.close(1012, "restart");
  await new Promise((r) => setTimeout(r, 400));
  await conn.say("three");
  await flush();
  assert.deepEqual(got, ["one", "three"]);
  conn.close();
  await assert.rejects(conn.say("x"), (e) => e.code === "connection_closed");
});

test("Object.prototype names are never actions or actors", async () => {
  const t = boot({ a: actor({ actions: { ok: () => 1 } }) });
  for (const name of ["constructor", "toString", "hasOwnProperty", "valueOf"]) {
    const r = await t.call("a", ["k"], name);
    assert.equal(r.ok, false, name);
    assert.equal(r.error.code, "action_not_found", name);
    assert.equal((await t.call(name, ["k"], "ok")).error.code, "not_found", name);
  }
});

test("actions named like client methods are refused at definition", () => {
  for (const a of ["send", "connect", "close", "on", "toString"]) assert.throws(() => actor({ actions: { [a]: () => 1 } }), /reserved/, a);
  assert.doesNotThrow(() => actor({ actions: { say: () => 1 } }));
});

test("env is on c but never serializes with it", async () => {
  let seen;
  const t = boot({ a: actor({ actions: { peek: (c) => { seen = c.env; return JSON.stringify(c).includes("s3cret"); } } }) });
  const r = await t.call("a", ["k"], "peek");
  assert.equal(r.value, false);
  assert.ok(seen);
});

test("the client's token: Bearer on REST calls, ?token= on the WebSocket", async () => {
  const seen = [];
  const room = actor({ actions: { ping: () => "pong" } });
  const t = boot({ room });
  const f = (u, init) => { const r = new Request(u, init); seen.push([r.url, r.headers.get("authorization")]); return t.app.fetch(r, t.env); };
  const client = createClient("http://w", { fetch: f, WebSocket: fakeWebSocketClass(f), token: "tok/1" });
  const h = client.room.getOrCreate("x");
  assert.equal(await h.ping(), "pong");
  assert.equal(seen[0][1], "Bearer tok/1");
  const conn = h.connect({ a: 1 });
  assert.equal(await conn.ping(), "pong");
  const ws = seen.find(([u]) => u.includes("/connect"))[0];
  assert.equal(new URL(ws).searchParams.get("token"), "tok/1");
  assert.deepEqual(JSON.parse(new URL(ws).searchParams.get("params")), { a: 1 });
  conn.close();
});
