// Runs the samples in docs/workers/actors*.md against a live workerkit (examples/actors-guide).
//   workerkit serve --listen 127.0.0.1:18731 --state /tmp/wkd --dir workers/examples/actors-guide
//   node workers/scripts/actors-guide-check.mjs [http://actors-guide.localhost:18731]
import assert from "node:assert/strict";
import { createClient, ActorError } from "../js/actors/client.js";
import { openStream } from "../js/streams/client.js";

const base = process.argv[2] ?? "http://actors-guide.localhost:18731";
const TOKEN = "dev-api-token"; // ACTORS_API_TOKEN in examples/actors-guide/.dev.vars
const realFetch = globalThis.fetch;
globalThis.fetch = (u, init = {}) => realFetch(u, { ...init, headers: { authorization: "Bearer " + TOKEN, ...init.headers } });
const client = createClient(base, { token: TOKEN });
const run = Date.now().toString(36);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const ok = (m) => console.log("ok  " + m);
const until = async (f, ms = 8000) => { for (const t = Date.now(); Date.now() - t < ms; await sleep(100)) { const v = await f(); if (v) return v; } throw new Error("timed out: " + f); };
const fails = async (p) => p.then(() => assert.fail("expected an error"), (e) => e);
const url = (name, key, rest) => `${base}/actors/${name}/${encodeURIComponent(JSON.stringify(key))}/${rest}`;
setTimeout(() => { console.error("FAIL: timed out"); process.exit(1); }, 90000).unref();

// the guard in front of /actors/...
{
  const u = url("counter", ["guard"], "action/get");
  const st = async (h) => (await realFetch(u, { method: "POST", body: '{"args":[]}', headers: h })).status;
  assert.deepEqual([await st({}), await st({ authorization: "Bearer wrong" }), await st({ authorization: "Bearer " + TOKEN })], [401, 401, 200]);
  const insp = (t) => realFetch(`${base}/actors/_inspect/actors`, { headers: { authorization: "Bearer " + t } }).then((r) => r.status);
  assert.deepEqual([await insp(TOKEN), await insp("dev-inspect-token")], [401, 200]);
  ok("API token guard: 401 without it, inspector has its own token");
}

// the client snippets of actors-client.md, actors-state.md, actors-queues.md and actors-realtime.md, as written there
{
  await client.counter.getOrCreate(["c-1"]).reset();
  const counter = client.counter.getOrCreate(["c-1"], { input: { start: 10 } });
  assert.equal(await counter.increment(), 11);
  assert.equal(await counter.increment(5), 16);
  assert.deepEqual(await counter.get(), { count: 16, calls: 2 });
  assert.equal(await counter.action("increment", 1), 17);
  try { await counter.decrement(100); assert.fail("no error"); }
  catch (e) { assert.ok(e instanceof ActorError && e.code === "below_zero"); assert.deepEqual(e.metadata, { count: 17 }); }
  const handle = client.jobs.getOrCreate(["j-1"]);
  await handle.send("resize", { file: "a.png" });
  assert.deepEqual(await handle.send("resize", { file: "a.png" }, { wait: 2000 }), { done: "a.png", width: 100 });
  const seen = [];
  const conn = client.room.getOrCreate(["lobby"]).connect({ token: "letmein", name: "ann" });
  conn.on("message", (m) => seen.push(m.from + ": " + m.text));
  await new Promise((open) => conn.onOpen(open));
  await conn.say("hello");
  await until(() => seen.length === 1);
  assert.deepEqual(seen, ["ann: hello"]);
  conn.close();
  ok("client snippets from the docs");
}

// state, actions, errors
{
  const c = client.counter.getOrCreate(["c-" + run], { input: { start: 10 } });
  assert.equal(await c.increment(), 11);
  assert.equal(await c.increment(5), 16);
  assert.deepEqual(await c.get(), { count: 16, calls: 2 });
  const e = await fails(c.decrement(100));
  assert.ok(e instanceof ActorError); assert.equal(e.code, "below_zero"); assert.deepEqual(e.metadata, { count: 16 });
  const e2 = await fails(c.broken());
  assert.equal(e2.code, "internal_error"); assert.equal(e2.message, "Internal error");
  assert.equal((await fails(c.nope())).code, "action_not_found");
  assert.equal((await fails(client.counter.get(["never-" + run]).get())).code, "actor_not_found");
  assert.equal(await client.counter.create(["c-" + run]).increment(), 17); // create on an existing actor just returns it
  assert.equal((await fetch(url("counter", ["c-" + run], "action/__record"), { method: "POST", body: "{}" })).status, 403);
  ok("state, actions, UserError vs internal_error, get/create, __ actions refused over HTTP");
  await c.reset();
  assert.equal(await client.counter.get(["c-" + run]).get().catch((e) => e.code), "actor_not_found");
  assert.equal(await client.counter.getOrCreate(["c-" + run], { input: { start: 3 } }).increment(), 4); // a fresh actor: createState ran again
  ok("c.destroy() clears the actor; getOrCreate starts a fresh one");
}

// connections and events
{
  const r = client.room.getOrCreate(["r-" + run]);
  const a = r.connect({ token: "letmein", name: "ann" });
  const b = r.connect({ token: "letmein", name: "bob" });
  const got = [];
  a.on("message", (m) => got.push(["a", m]));
  b.on("message", (m) => got.push(["b", m]));
  let welcome; b.on("welcome", (t) => (welcome = t));
  const left = new Promise((res) => a.on("left", res)); // subscribe before b can leave
  await Promise.all([new Promise((ok) => a.onOpen(ok)), new Promise((ok) => b.onOpen(ok))]);
  await sleep(200);
  assert.equal(welcome, "general");
  await a.setName("anna");
  assert.equal(await a.say("hello"), 2);
  await until(() => got.length === 2);
  assert.deepEqual(got.find((g) => g[0] === "b")[1], { from: "anna", text: "hello" });
  assert.equal(await r.say("from http"), 2); // no connection: c.conn is undefined
  b.close();
  assert.equal(await left, "bob");
  a.close();
  ok("connections: connState, events to subscribers, c.conn in actions, conn.send, onDisconnect");

  const refused = await new Promise((res) => { const ws = new WebSocket(url("room", ["r-" + run], "connect?token=" + TOKEN + "&params=" + encodeURIComponent(JSON.stringify({ token: "no" }))).replace(/^http/, "ws")); ws.onopen = () => res("opened"); ws.onerror = () => res("refused"); });
  assert.equal(refused, "refused");
  ok("onBeforeConnect throwing refuses the WebSocket");
}

// schedules
{
  const r = client.reminders.getOrCreate(["s-" + run]);
  const id = await r.remindIn(600, "tea");
  const id2 = await r.remindIn(600, "never");
  await r.cancel(id2);
  await until(async () => (await r.status()).fired.includes("tea"));
  const s = await r.status();
  assert.deepEqual(s.fired, ["tea"]);
  await until(async () => (await r.status()).ticks >= 1);
  await r.stopTicks();
  const t1 = (await r.status()).ticks; await sleep(2500);
  assert.equal((await r.status()).ticks, t1);
  const at = await r.nightly();
  assert.ok(new Date(at).getUTCHours() === 3 && new Date(at).getUTCMinutes() === 0);
  ok(`schedule.after (id ${id}), cancel, cron.every + clear, cron.set -> next 03:00 UTC ${new Date(at).toISOString()}; ticks: ${t1}`);
}

// sqlite
{
  const n = client.notes.getOrCreate(["n-" + run]);
  await n.add("first"); const row = await n.add("second", "work");
  assert.equal(row.tag, "work");
  assert.equal((await n.list()).length, 2);
  assert.equal(await n.count(), 2);
  ok("c.db / c.sql / onMigrate (table_info check + ALTER)");
}

// queues + onRequest
{
  const j = client.jobs.getOrCreate(["j-" + run]);
  assert.deepEqual(await j.send("resize", { file: "a.png" }, { wait: 2000 }), { done: "a.png", width: 100 });
  await j.send("other", { x: 1 });
  assert.equal(await j.pending(), 1);
  assert.equal((await fails(j.send("unclaimed", {}, { wait: 300 }))).code, "timeout");
  const res = await fetch(url("jobs", ["j-" + run], "request/ping?x=1"), { method: "PUT" });
  assert.deepEqual(await res.json(), { actor: "jobs", key: ["j-" + run], method: "PUT" });
  ok("queue.next + complete + wait, wait timeout, onRequest");
}

// workflows
{
  const o = client.order.getOrCreate(["o-" + run]);
  const events = [];
  const conn = o.connect(); conn.on("status", (s) => events.push(s.status));
  await new Promise((ok) => conn.onOpen(ok));
  console.log("   start ->", JSON.stringify(await o.start({ item: "book" })));
  assert.equal((await o.start({ item: "ignored" })).status, "waiting"); // idempotent
  await until(async () => JSON.stringify((await o.status()).waits ?? []).includes("approve"), 15000);
  console.log("   waiting on", JSON.stringify((await o.status()).waits));
  assert.deepEqual(await o.send("approve", { by: "ann" }, { wait: 5000 }), { accepted: true }); // the workflow completes the message
  const res = await until(async () => { const r = await o.result(); return r.status === "completed" && r; }, 15000);
  console.log("   result ->", JSON.stringify(res));
  assert.equal(res.value.attempts, 3); assert.equal(res.value.winner, "mirror-a"); assert.equal(res.value.tax, 0.2); assert.equal(res.value.version, 2);
  console.log("   history:", (await o.history()).map((e) => `${e.key}:${e.type}:${e.status}`).join(" | "));
  console.log("   status events:", events.join(","));
  conn.close();
  ok("workflow: step retry, sleep, join, race, queue wait, getVersion, status events");

  const p = client.poller.getOrCreate(["p-" + run]);
  await p.start();
  console.log("   loop ->", JSON.stringify(await until(async () => { const r = await p.result(); return r.status === "completed" && r; })));

  const d = client.doomed.getOrCreate(["d-" + run]);
  console.log("   doomed ->", JSON.stringify(await d.start()));
  console.log("   doomed result ->", JSON.stringify(await d.result()));
}

// streams
{
  const u = url("events", ["e-" + run], "request/");
  const j = { "content-type": "application/json" };
  const put = await fetch(u, { method: "PUT", headers: j });
  console.log("   PUT ->", put.status, put.headers.get("stream-next-offset"));
  const post = await fetch(u, { method: "POST", headers: j, body: JSON.stringify({ n: 1 }) });
  console.log("   POST ->", post.status, post.headers.get("stream-next-offset"));
  await fetch(u, { method: "POST", headers: j, body: JSON.stringify([{ n: 2 }, { n: 3 }]) });
  const g = await fetch(u + "?offset=-1");
  console.log("   GET ->", g.status, await g.text(), [...g.headers].filter(([k]) => k.startsWith("stream")).map(([k, v]) => k + "=" + v).join(" "));
  const tail = (await fetch(u, { method: "HEAD" })).headers.get("stream-next-offset");
  const t0 = Date.now();
  const poll = fetch(`${u}?offset=${tail}&live=long-poll`);
  await sleep(300);
  await fetch(u, { method: "POST", headers: j, body: '{"n":4}' });
  const pr = await poll;
  console.log("   long-poll ->", pr.status, await pr.text(), Date.now() - t0, "ms cursor", pr.headers.get("stream-cursor"));
  const idle = await fetch(`${u}?offset=${pr.headers.get("stream-next-offset")}&live=long-poll`);
  console.log("   long-poll timeout ->", idle.status, idle.headers.get("stream-up-to-date"));
  const sse = await (await fetch(`${u}?offset=-1&live=sse`)).text();
  console.log("   SSE ->", JSON.stringify(sse.slice(0, 500)));
  console.log("   action read ->", JSON.stringify(await client.events.getOrCreate(["e-" + run]).read("-1", 2)));
  ok("streams over HTTP");
}
// streams: records are also broadcast as "record" events to connections
{
  const e = client.events.getOrCreate(["ws-" + run]);
  await e.create({ contentType: "application/json" });
  const conn = e.connect(); const got = [];
  conn.on("record", (r) => got.push(r));
  await new Promise((open) => conn.onOpen(open));
  await e.append({ hello: 1 }); await e.append([{ a: 1 }, { b: 2 }]);
  await until(() => got.length === 3);
  assert.deepEqual(got.map((r) => r.data), [{ hello: 1 }, { a: 1 }, { b: 2 }]);
  conn.close();
  ok("streams: create/append actions and record events over a connection");
}

// streams: the small client, producers, close
{
  const log = openStream(url("events", ["s-" + run], "request/"));
  console.log("   create ->", JSON.stringify(await log.create({ contentType: "application/json" })));
  const seen = [];
  const stop = log.tail("-1", (item) => seen.push(item));
  const p = { id: "writer-1", epoch: 0 };
  console.log("   append ->", JSON.stringify(await log.append({ n: 1 }, { producer: { ...p, seq: 0 } })));
  console.log("   retry  ->", JSON.stringify(await log.append({ n: 1 }, { producer: { ...p, seq: 0 } })));
  console.log("   append ->", JSON.stringify(await log.append([{ n: 2 }, { n: 3 }], { producer: { ...p, seq: 1 } })));
  const gap = await log.append({ n: 9 }, { producer: { ...p, seq: 5 } }).catch((e) => e.status + " " + e.message);
  console.log("   gap    ->", gap);
  console.log("   read   ->", JSON.stringify(await log.read("-1")));
  await until(() => seen.length === 3);
  console.log("   tail saw", JSON.stringify(seen));
  console.log("   close  ->", JSON.stringify(await log.append(undefined, { close: true })));
  const after = await log.append({ n: 4 }).catch((e) => e.status + " " + e.message);
  console.log("   after close ->", after);
  stop();
  console.log("   actions ->", JSON.stringify(await client.events.getOrCreate(["s-" + run]).info()));
  await log.delete();
  console.log("   read after delete ->", await log.read("-1").catch((e) => e.status));
  ok("streams: openStream, producers, close, delete");
}
console.log("all good");
process.exit(0);
