#!/usr/bin/env node
// Runs every example's check against a local `workerkit serve` and prints a pass/fail table.
//   node workers/scripts/conformance.mjs [example ...]      (needs Go, node >= 22 and a workerd: WORKERD_BIN or on PATH)
// No dependencies. Each case starts its own workerkit (own state dir and ports) and stops it afterwards.
// Exit code 1 if any case failed. The ai-agent case runs against a fake OpenAI-compatible server started here.
import { spawn, execFileSync } from "node:child_process";
import assert from "node:assert/strict";
import http from "node:http";
import { cpSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createClient } from "../js/actors/client.js";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const ex = (n) => n.startsWith("/") ? n : join(root, "examples", n);
const tmp = mkdtempSync(join(tmpdir(), "wk-conf-"));
const bin = join(tmp, "workerkit");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const until = async (fn, what, ms = 15000) => { // polls fn until it returns truthy
  for (const end = Date.now() + ms; Date.now() < end; await sleep(300)) { try { const v = await fn(); if (v) return v; } catch {} }
  throw new Error(`timed out waiting for ${what}`);
};

// A stand-in for an OpenAI-compatible endpoint that calls add, then remember, then answers.
const fake = http.createServer((req, res) => {
  let b = ""; req.on("data", (d) => b += d); req.on("end", () => {
    const m = JSON.parse(b).messages;
    const tools = m.slice(m.findLastIndex((x) => x.role === "user") + 1).filter((x) => x.role === "tool");
    const call = (name, args) => ({ role: "assistant", content: null, tool_calls: [{ id: "c" + tools.length, type: "function", function: { name, arguments: JSON.stringify(args) } }] });
    const msg = tools.length === 0 ? call("add", { a: 2, b: 40 }) : tools.length === 1 ? call("remember", { note: "sum is " + JSON.parse(tools[0].content).sum }) : { role: "assistant", content: "done: " + tools[0].content };
    res.setHeader("content-type", "application/json");
    res.end(JSON.stringify({ choices: [{ message: msg }], usage: { total_tokens: 1 } }));
  });
});

// helpers handed to each check: c.get / c.post talk to the app `worker` (the X-Worker header routes)
const api = (port, worker, extra = {}) => {
  const f = (u, init = {}) => fetch(u, { ...init, headers: { ...Object.fromEntries(new Headers(init.headers)), ...extra, "x-worker": worker } });
  const url = (p) => `http://127.0.0.1:${port}${p}`;
  const c = {
    port,
    get: (p) => f(url(p)).then(async (r) => ({ status: r.status, text: await r.text() })),
    post: (p, body) => f(url(p), { method: "POST", body: typeof body === "string" ? body : JSON.stringify(body) }).then(async (r) => ({ status: r.status, text: await r.text() })),
    put: (p, body) => f(url(p), { method: "PUT", body }).then(async (r) => ({ status: r.status, text: await r.text() })),
    json: async (p, body) => JSON.parse((body === undefined ? await c.get(p) : await c.post(p, body)).text),
    actors: () => createClient(url(""), { fetch: f, WebSocket: class extends WebSocket { constructor(u) { super(u, { headers: { "x-worker": worker } }); } } }),
  };
  return c;
};
const has = async (c, p, want) => { const r = await c.get(p); assert.equal(r.status, 200, `${p}: ${r.status} ${r.text}`); assert.ok(r.text.includes(want), `${p}: ${r.text}`); };
const key = `k${Date.now()}`; // actor state outlives nothing here (fresh state dir), but keeps keys unique anyway

// d1-users and r2-files are not here: they need a SQLD server and an S3 endpoint (D1_SQLD_URL, R2_S3_ENDPOINT).
// ai-agent refuses calls without AGENT_TOKEN, so run a copy with a .dev.vars that sets one
const agentCopy = join(tmp, "ai-agent");
cpSync(ex("ai-agent"), agentCopy, { recursive: true });
writeFileSync(join(agentCopy, ".dev.vars"), "AGENT_TOKEN=conformance\n");

// name, targets (project dirs), the worker that answers, env for workerkit, the check
const cases = [
  ["hello-actor", ["hello-actor"], "hello-actor", {}, async (c) => {
    const h = c.actors().hello.getOrCreate([key]);
    assert.deepEqual(await h.greet("ann"), { n: 1, message: "hello, ann" });
    await h.greet("bob");
    assert.equal((await h.history()).length, 2);
  }],
  ["realtime-cursors", ["realtime-cursors"], "realtime-cursors", {}, async (c) => {
    const room = c.actors().room.getOrCreate([key]);
    const a = room.connect({ name: "ann" }), b = room.connect({ name: "bob" });
    const seen = new Promise((ok) => a.on("cursors", (all) => Object.values(all).some((k) => k.name === "bob" && k.x === 10 && k.y === 20) && ok(all)));
    await a.cursors(); await b.cursors(); // both open and subscribed to nothing yet
    await b.move(10, 20);
    const all = await Promise.race([seen, sleep(5000).then(() => { throw new Error("ann never saw bob's cursor"); })]);
    assert.equal(Object.keys(all).length, 2);
    a.close(); b.close();
  }],
  ["ai-agent", [agentCopy], "ai-agent", { AI_BASE_URL: "http://127.0.0.1:18199", AI_API_KEY: "k", AI_MODEL_MAP: '{"*":"fake"}' }, async (c) => {
    assert.equal((await c.post("/actors/agent/x/action/history", "{}")).status, 401, "no token must be refused");
    const agent = api(c.port, "ai-agent", { authorization: "Bearer conformance" }).actors().agent.getOrCreate([key]);
    const r = await agent.ask("add 2 and 40 and remember it");
    assert.deepEqual(r.steps.map((s) => s.tool), ["add", "remember"]);
    assert.equal(r.steps[0].result.sum, 42);
    assert.match(r.answer, /42/);
    assert.equal((await agent.history()).filter((m) => m.role === "tool").length, 2);
  }],
  ["multi-worker", ["multi-worker"], "mw-api", {}, async (c) => {
    assert.equal((await c.post("/task", { n: 4 })).status, 200);
    await until(async () => (await c.json("/results"))["task:4"] === "8", "the consumer in mw-store");
    const { id } = await c.json("/order", "{}");
    const st = await until(async () => { const s = await c.json("/order?id=" + id); return s.status === "complete" && s; }, "the workflow");
    assert.match(st.output.mail, /from orders@example.com to ann@example.com/);
  }],
  ["actors-chat", ["actors-chat"], "actors-chat", {}, async (c) => {
    const room = c.actors().chat.getOrCreate([key]);
    await room.say("ann", "hi");
    assert.equal((await room.history())[0].who, "ann");
  }],
  ["actors-workflow", ["actors-workflow"], "actors-workflow", {}, async (c) => {
    const o = c.actors().order.getOrCreate([key]);
    await o.start({ item: "book" });
    await until(async () => JSON.stringify(await o.status()).includes("approve"), "the approval wait");
    await o.send("approve", { by: "ann" });
    await until(async () => JSON.stringify(await o.status()).includes("completed"), "completion");
    assert.equal((await o.result()).value.shipped, "book");
  }],
  ["do-counter", ["do-counter"], "do-counter", {}, (c) => has(c, "/hit/a", "")],
  ["kv-notes", ["kv-notes"], "kv-notes", {}, async (c) => { await c.put("/notes/a1", "hello"); await has(c, "/notes/a1", "hello"); }],
  ["services", ["services"], "svc-front", {}, async (c) => { await has(c, "/fetch", "back says hi"); await has(c, "/add", "42"); await has(c, "/greet", "bonjour, tom"); }],
  ["dispatch", ["dispatch"], "dispatch-platform", {}, async (c) => { await has(c, "/acme/index", ""); await has(c, "/bob/pricing", ""); }],
  ["queue-jobs", ["queue-jobs"], "queue-jobs", {}, async (c) => {
    await c.post("/send", { n: 1 });
    await until(async () => "done:1" in await c.json("/log"), "the consumer");
  }],
  ["workflow-demo", ["workflow-demo"], "workflow-demo", {}, async (c) => {
    const { id } = await c.json("/start");
    await until(async () => (await c.json("/status?id=" + id)).status, "a status");
  }],
];

// ---- runner
let next = 18200;
const run = async ([name, targets, worker, env, check]) => {
  const [port, gw] = [next++, next++];
  const state = mkdtempSync(join(tmp, name + "-"));
  const p = spawn(bin, ["serve", ...targets.map(ex), "--listen", `127.0.0.1:${port}`, "--gateway", `127.0.0.1:${gw}`, "--state", state, "--idle", "30s"], { env: { ...process.env, ...env }, stdio: ["ignore", "pipe", "pipe"] });
  let log = ""; p.stdout.on("data", (d) => log += d); p.stderr.on("data", (d) => log += d);
  const t0 = Date.now();
  try {
    await until(() => fetch(`http://127.0.0.1:${port}/`, { headers: { "x-worker": worker } }).then((r) => r.status < 500), "the server");
    await check(api(port, worker));
    return { name, ok: true, ms: Date.now() - t0 };
  } catch (e) {
    return { name, ok: false, ms: Date.now() - t0, why: String(e.message ?? e).split("\n")[0].slice(0, 160), log: log.split("\n").slice(-6).join("\n") };
  } finally { p.kill("SIGTERM"); await sleep(300); }
};

const want = process.argv.slice(2);
const todo = cases.filter(([n]) => !want.length || want.includes(n));
if (!todo.length) { console.error("no such example; have: " + cases.map((c) => c[0]).join(", ")); process.exit(2); }
execFileSync("go", ["build", "-o", bin, "./cmd/workerkit"], { cwd: root, stdio: "inherit" });
await new Promise((ok) => fake.listen(18199, "127.0.0.1", ok));
const results = [];
for (const c of todo) { const r = await run(c); results.push(r); console.log(`${r.ok ? "PASS" : "FAIL"}  ${r.name.padEnd(18)} ${(r.ms / 1000).toFixed(1)}s${r.ok ? "" : "  " + r.why}`); }
fake.close();
const failed = results.filter((r) => !r.ok);
for (const r of failed) console.log(`\n--- ${r.name} (last log lines)\n${r.log}`);
console.log(`\n${results.length - failed.length}/${results.length} passed`);
process.exit(failed.length ? 1 : 0);
