#!/usr/bin/env node
// Runs every example's check against a local `workerkit serve` and prints a pass/fail table.
//   node workers/scripts/conformance.mjs [example ...]      (needs Go, node >= 22 and a workerd: WORKERD_BIN or on PATH)
// No dependencies. Each case starts its own workerkit (own state dir and ports) and stops it afterwards.
// Exit code 1 if any case failed. The ai-agent case runs against a fake OpenAI-compatible server started here.
import { spawn, execFileSync } from "node:child_process";
import assert from "node:assert/strict";
import http from "node:http";
import net from "node:net";
import { existsSync } from "node:fs";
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
    get: (p) => f(url(p)).then(async (r) => ({ status: r.status, text: await r.text(), headers: r.headers })),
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

// Backends the Go examples need that are not part of workerkit. Each returns { env, stop } or null (not installed: the case is skipped).
const waitPort = (port) => until(() => new Promise((ok, no) => net.connect(port, "127.0.0.1").once("connect", function () { this.destroy(); ok(true); }).once("error", no)), `port ${port}`);
const child = (cmd, args, env = {}) => spawn(cmd, args, { env: { ...process.env, ...env }, stdio: "ignore" });
const backends = {
  minio: async () => { // an S3 endpoint for R2
    try { execFileSync("which", ["minio"], { stdio: "ignore" }); } catch { return null; }
    const p = child("minio", ["server", mkdtempSync(join(tmp, "minio-")), "--address", "127.0.0.1:18500", "--console-address", "127.0.0.1:18501"], { MINIO_ROOT_USER: "local", MINIO_ROOT_PASSWORD: "localsecret" });
    await waitPort(18500);
    return { env: { R2_S3_ENDPOINT: "http://127.0.0.1:18500", R2_S3_BUCKET: "go-r2-conf", R2_S3_MAKE_BUCKET: "1", R2_S3_ACCESS_KEY: "local", R2_S3_SECRET_KEY: "localsecret" }, stop: () => p.kill() };
  },
  openai: async () => { // the OpenAI-compatible stand-in the ai binding talks to
    const p = child("python3", [join(root, "scripts/fake-openai.py"), "18101"]);
    await waitPort(18101);
    return { env: { AI_BASE_URL: "http://127.0.0.1:18101", AI_API_KEY: "fake-key", AI_MODEL_MAP: '{"*":"local-chat","@cf/baai/bge-base-en-v1.5":"local-embed"}' }, stop: () => p.kill() };
  },
  smtp: async () => { // swallows mail, remembers the DATA of each message
    const mails = [];
    const srv = net.createServer((c) => {
      let data = false, buf = "", msg = "";
      const w = (l) => c.write(l + "\r\n");
      w("220 fake");
      c.on("data", (d) => { buf += d; let i; while ((i = buf.indexOf("\r\n")) >= 0) {
        const l = buf.slice(0, i); buf = buf.slice(i + 2);
        if (data) { if (l === ".") { data = false; mails.push(msg); msg = ""; w("250 ok"); } else msg += l + "\n"; continue; }
        const u = l.toUpperCase();
        if (u.startsWith("EHLO")) { w("250-fake"); w("250 8BITMIME"); } else if (u.startsWith("DATA")) { data = true; w("354 go"); } else if (u.startsWith("QUIT")) { w("221 bye"); c.end(); } else w("250 ok");
      } });
    });
    await new Promise((ok) => srv.listen(18025, "127.0.0.1", ok));
    return { env: { SMTP_URL: "smtp://127.0.0.1:18025", EMAIL_ALLOW_ANY_FROM: "1" }, mails, stop: () => srv.close() };
  },
  chrome: async () => { // a headless Chrome for the Browser binding
    const bin = ["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/usr/bin/google-chrome", "/usr/bin/chromium"].find(existsSync);
    if (!bin) return null;
    const p = child(bin, ["--headless=new", "--remote-debugging-port=18333", `--user-data-dir=${mkdtempSync(join(tmp, "chrome-"))}`, "--no-first-run"]);
    await waitPort(18333);
    return { env: { BROWSER_CDP_URL: "http://127.0.0.1:18333", BROWSER_ALLOW_SHARED: "1" }, stop: () => p.kill() };
  },
};

// the Go secret examples need a .dev.vars: run a copy that has one
const withVars = (name, vars) => Object.assign(() => { const d = join(tmp, name); cpSync(ex(name), d, { recursive: true }); writeFileSync(join(d, ".dev.vars"), vars); return d; }, { src: name }); // copied after the build
const goSecrets = withVars("go-secrets-store", "SECRETS_STORE__prod__stripe_key=sk_test_1234567890\n");
const goEnv = withVars("go-env-secrets", "API_KEY=abc123\n");
// Rust workers (workers-rs): each is built to dist/ first (needs rustup's wasm32-unknown-unknown target and `cargo install
// worker-build`; without them these cases are skipped). Several workers go in one folder, which serve takes as a target.
// (a thunk: the copy must happen after the build)
const rustDirs = (...names) => () => { const d = mkdtempSync(join(tmp, "rust-")); for (const n of names) cpSync(ex(n), join(d, n.replace(/\//g, "-")), { recursive: true }); return [d]; };
const rustNames = ["rust-kv", "rust-queues", "rust-cache", "rust-ratelimit", "rust-do", "rust-services-back", "rust-services-front", "rust-workflows",
  "rust-env-secrets", "rust-secrets-store", "rust-assets", "rust-analytics", "rust-tail-producer", "rust-tail-consumer", "rust-dispatch", "rust-loader"];
const rustCases = [
  ["rust-kv", [ex("rust-kv")], "rust-kv", {}, async (c) => {
    const a = (await c.get("/")).text, b = (await c.get("/")).text;
    assert.match(a, /^hi \d+ \(from Rust\)/);
    assert.equal(Number(b.split(" ")[1]), Number(a.split(" ")[1]) + 1);
  }],
  ["rust-queues", [ex("rust-queues")], "rust-queues", {}, async (c) => {
    await c.post("/send", { n: 1 }); await c.post("/send", { n: 2, fail: true });
    const log = await until(async () => { const l = await c.json("/log"); return "done:1" in l && "dead:2" in l && l; }, "the consumer and the dead-letter queue");
    assert.ok("failed-attempt:2:1" in log);
  }],
  ["rust-cache", [ex("rust-cache")], "rust-cache", {}, async (c) => {
    const a = await c.get("/slow?n=7"), b = await c.get("/slow?n=7");
    assert.equal([a.headers.get("x-source"), b.headers.get("x-source")].join(), "origin,cache");
    await fetch(`http://127.0.0.1:${c.port}/slow?n=7`, { method: "DELETE", headers: { "x-worker": "rust-cache" } });
    assert.equal((await c.get("/slow?n=7")).headers.get("x-source"), "origin");
  }],
  ["rust-ratelimit", [ex("rust-ratelimit")], "rust-ratelimit", {}, async (c) => {
    const codes = []; for (let i = 0; i < 4; i++) codes.push((await c.get("/?key=ann")).status);
    assert.equal(codes.join(), "200,200,200,429");
  }],
  ["rust-do", [ex("rust-do")], "rust-do", {}, async (c) => { // a #[durable_object] class with SQLite and an alarm
    assert.equal((await c.json("/hit/a")).count, 1); assert.equal((await c.json("/hit/a")).count, 2);
    await has(c, "/alarm/a?in=1", "alarm set");
    await until(async () => (await c.json("/state/a")).fired === 1, "the alarm");
    assert.equal((await c.json("/facet/a")).facetCount, 1); assert.equal((await c.json("/facet/a")).facetCount, 2); // a Child facet with its own SQLite
    assert.equal((await c.json("/facet/b")).facetCount, 1);
  }],
  ["rust-services", rustDirs("rust-services-back", "rust-services-front"), "rs-svc-front", {}, async (c) => {
    await has(c, "/fetch", "back says hi to /some/path"); await has(c, "/add", '"sum":42'); await has(c, "/boom", "caught: boom from rs-svc-back");
  }],
  ["rust-workflows", [ex("rust-workflows")], "rust-workflows", {}, async (c) => { // the workflow class is Rust too
    const { id } = await c.json("/start");
    const st = await until(async () => { const s = await c.json("/status?id=" + id); return s.status === "complete" && s; }, "the workflow");
    assert.deepEqual(st.output, { total: 11, result: "shipped", approvedBy: null });
    const w = (await c.json("/start?wait=1")).id; // step.waitForEvent holds the run until instance.sendEvent
    assert.notEqual((await c.json("/status?id=" + w)).status, "complete"); // still waiting
    const ws = await until(async () => { await c.get("/approve?id=" + w); const s = await c.json("/status?id=" + w); return s.status === "complete" && s; }, "the approved workflow", 25000);
    assert.deepEqual(ws.output, { total: 11, result: "shipped", approvedBy: "ann" });
  }],
  ["rust-env-secrets", [ex("rust-env-secrets")], "rust-env-secrets", {}, async (c) => {
    const j = await c.json("/"); assert.equal(j.greeting, "hello"); assert.deepEqual(j.features, ["a", "b"]); assert.ok(j.version.id);
  }],
  ["rust-secrets-store", () => { // a copy with a .dev.vars that holds the secret
    const [d] = rustDirs("rust-secrets-store")(); writeFileSync(join(d, "rust-secrets-store/.dev.vars"), "SECRETS_STORE__prod__stripe_key=sk_test_123456\n"); return [d];
  }, "rust-secrets-store", {}, async (c) => {
    const j = await c.json("/"); assert.equal(j.length, 14); assert.equal(j.hash_prefix.length, 8);
  }],
  ["rust-assets", [ex("rust-assets")], "rust-assets", {}, async (c) => {
    await has(c, "/api/hello", "from the Rust worker"); await has(c, "/from-assets", 'title "About the Rust site"'); await has(c, "/", "Static file");
  }],
  ["rust-analytics", [ex("rust-analytics")], "rust-analytics", {}, (c) => has(c, "/page/home", "counted home")],
  ["rust-tail", rustDirs("rust-tail-producer", "tail/consumer"), "rs-tail-producer", {}, async (c) => { // a Rust producer, the JS consumer
    await has(c, "/x", "produced");
    const consumer = api(c.port, "tail-consumer");
    await until(async () => (await consumer.get("/")).text.includes("rust producer saw /x"), "the tail event");
  }],
  ["rust-tail-consumer", rustDirs("rust-tail-producer", "rust-tail-consumer"), "rs-tail-producer", {}, async (c) => { // the consumer is Rust too: an exported tail()
    await has(c, "/x", "produced");
    const consumer = api(c.port, "tail-consumer");
    const ev = await until(async () => { const e = await consumer.json("/"); return e.length && e; }, "the tail event");
    assert.equal(ev[0].script, "rs-tail-producer"); assert.ok(ev.some((e) => e.logs.some((l) => l.includes("rust producer saw /x"))));
  }],
  ["rust-loader", [ex("rust-loader")], "rust-loader", {}, async (c) => { await has(c, "/?x=21", "42"); await has(c, "/hello", "hello from a sandbox"); await has(c, "/net", "blocked"); }],
  ["rust-dispatch", rustDirs("rust-dispatch", "dispatch/acme", "dispatch/bob"), "rs-dispatch-platform", {}, async (c) => {
    await has(c, "/acme/index", "acme"); await has(c, "/bob/pricing", "bob");
  }],
];

// name, targets (project dirs), the worker that answers, env for workerkit, the check
const cases = [
  ["loader-sandbox", ["loader-sandbox"], "loader-sandbox", {}, async (c) => { await has(c, "/hello", "hello from a sandbox"); await has(c, "/net", "blocked"); }],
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
  ["go-kv", ["go-kv"], "go-kv", {}, async (c) => { // a Go program (GOOS=js wasm) awaiting a KV binding
    const a = (await c.get("/")).text, b = (await c.get("/")).text;
    assert.match(a, /^hi \d+ \(from Go\)/);
    assert.equal(Number(b.split(" ")[1]), Number(a.split(" ")[1]) + 1);
    assert.equal((await c.get("/slow")).text.trim(), "slept"); // timers work too
    const t0 = Date.now(); // and overlapping requests with sleeps of different lengths all finish, in parallel (not one after another)
    const rs = await Promise.all([800, 100, 300, 50, 600, 100, 400, 200].map(async (ms, i) => { await sleep(i * 30); return c.get("/slow?ms=" + ms); }));
    assert.ok(rs.every((r) => r.text.trim() === "slept"), rs.map((r) => r.status).join());
    assert.ok(Date.now() - t0 < 2000, `took ${Date.now() - t0} ms`);
  }],
  // The Go examples (examples/go-*): same API as their JS twins, each built here with sdk/go/worker/build.sh.
  ["go-cache-api", ["go-cache-api"], "go-cache-api", {}, async (c) => {
    const a = await c.get("/slow?n=7"); assert.equal(a.headers.get("x-source"), "origin");
    const b = await until(async () => { const r = await c.get("/slow?n=7"); return r.headers.get("x-source") === "cache" && r; }, "the cached copy");
    assert.equal(b.text, a.text);
    assert.equal((await c.get("/named?n=1")).headers.get("x-source"), "origin");
  }],
  ["go-queue-jobs", ["go-queue-jobs"], "go-queue-jobs", {}, async (c) => {
    await c.post("/send", { n: 1 }); await c.post("/send", { n: 2, fail: true }); await c.post("/batch", "");
    const log = await until(async () => { const l = await c.json("/log"); return "done:1" in l && "done:12" in l && "dead:2" in l && l; }, "the consumer and the dead-letter queue", 30000);
    assert.ok("failed-attempt:2:1" in log);
  }],
  ["go-services", ["go-services", "services/back"], "go-svc-front", {}, async (c) => {
    await has(c, "/fetch", "back says hi"); await has(c, "/add", "42"); await has(c, "/greet", "bonjour, tom"); await has(c, "/boom", "caught: boom from svc-back");
    const t = await c.json("/types"); assert.equal(t.length, 3); assert.equal(t.nothing, true); assert.deepEqual(t.map, [["k", 1]]);
  }],
  ["go-dispatch", ["go-dispatch", "dispatch/acme", "dispatch/bob"], "go-dispatch-platform", {}, async (c) => { await has(c, "/acme/index", "hello from acme"); await has(c, "/bob/pricing", "pricing"); }],
  ["go-do-counter", ["go-do-counter"], "go-do-counter", {}, async (c) => {
    const k = "k" + Date.now(); assert.equal((await c.json("/hit/" + k)).count, 1); assert.equal((await c.json("/hit/" + k)).count, 2); assert.equal((await c.json("/state/" + k)).count, 2);
  }],
  ["go-do-facets", ["go-do-facets"], "go-do-facets", {}, async (c) => { // a JS Parent hosts a Child facet; Go calls the Parent
    assert.equal((await c.json("/a")).facetCount, 1); assert.equal((await c.json("/a")).facetCount, 2); assert.equal((await c.json("/b")).facetCount, 1);
  }],
  ["go-ratelimit-api", ["go-ratelimit-api"], "go-ratelimit-api", {}, async (c) => {
    for (let i = 0; i < 3; i++) assert.equal((await c.get("/?key=" + key)).status, 200);
    assert.equal((await c.get("/?key=" + key)).status, 429);
  }],
  ["go-secrets-store", [goSecrets], "go-secrets-store", {}, async (c) => { const j = await c.json("/"); assert.equal(j.length, 18); assert.equal(j.hash_prefix.length, 8); assert.ok(!JSON.stringify(j).includes("sk_test")); }],
  ["go-env-secrets", [goEnv], "go-env-secrets", {}, async (c) => { const j = await c.json("/"); assert.equal(j.greeting, "hello"); assert.deepEqual(j.features, ["a", "b"]); assert.equal(j.apiKeyLength, 6); assert.ok(j.version); }],
  ["go-assets-site", ["go-assets-site"], "go-assets-site", {}, async (c) => { await has(c, "/api/hello", "from the worker"); await has(c, "/from-assets", "title"); }],
  ["go-loader", ["go-loader"], "go-loader", {}, async (c) => { assert.equal((await c.get("/run?x=21")).text, "42"); await has(c, "/hello", "hello from a sandbox"); await has(c, "/net", "blocked"); }],
  ["go-workflow-demo", ["go-workflow-demo"], "go-workflow-demo", {}, async (c) => {
    const { id } = await c.json("/start");
    await until(async () => JSON.stringify(await c.json("/status?id=" + id)).includes("running"), "a running status");
    await until(async () => { await c.get("/approve?id=" + id); return (await c.json("/status?id=" + id)).status === "complete"; }, "completion", 25000);
    assert.equal((await c.json("/log"))["ran:ship"], "1");
  }],
  ["go-hyperdrive-pg", ["go-hyperdrive-pg"], "go-hyperdrive-pg", { CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_DB: "postgres://app.demo:password@127.0.0.1:6432/app" }, async (c) => {
    const j = await c.json("/"); assert.equal(j.user, "app.demo"); assert.equal(j.database, "app"); assert.equal(j.connectionStringHasPassword, true); assert.equal((await c.get("/notes")).status, 501);
  }],
  ["go-tail", ["go-tail/consumer", "go-tail/producer"], "go-tail-producer", {}, async (c) => {
    await c.get("/hello");
    const ev = await until(async () => { const e = await c.json("/events"); return e.length && e; }, "a tail event");
    assert.equal(ev[0].script, "go-tail-producer"); assert.ok(ev.some((e) => e.logs.some((l) => l.includes("handling /hello"))));
  }],
  ["go-r2-files", ["go-r2-files"], "go-r2-files", "minio", async (c) => {
    assert.equal((await c.put("/f/demo/hello.txt", "hello world")).status, 200);
    assert.equal((await c.get("/f/demo/hello.txt")).text, "hello world");
    const part = await fetch(`http://127.0.0.1:${c.port}/f/demo/hello.txt`, { headers: { "x-worker": "go-r2-files", range: "bytes=6-10" } });
    assert.equal(part.status, 206); assert.equal(await part.text(), "world");
    await c.put("/f/demo/sub/a", "x");
    const l = await c.json("/list?prefix=demo/&delimiter=/"); assert.deepEqual(l.keys, ["demo/hello.txt"]); assert.deepEqual(l.prefixes, ["demo/sub/"]);
    assert.equal((await c.json("/multipart/demo/big", "")).size, 5 * 1024 * 1024 + 4);
    await fetch(`http://127.0.0.1:${c.port}/f/demo/hello.txt`, { method: "DELETE", headers: { "x-worker": "go-r2-files" } });
    assert.equal((await c.get("/f/demo/hello.txt")).status, 404);
  }],
  ["go-ai-chat", ["go-ai-chat"], "go-ai-chat", "openai", async (c) => {
    assert.match((await c.json("/chat?q=hi")).response, /hi/); assert.match((await c.get("/stream?q=hi")).text, /data: \[DONE\]/); assert.equal((await c.json("/embed?q=a,b")).shape[0], 2);
  }],
  ["go-send-email", ["go-send-email"], "go-send-email", "smtp", async (c, be) => {
    await has(c, "/simple?to=a@b.co", "messageId"); await has(c, "/raw?to=a@b.co&subject=rawsub", "messageId");
    await until(() => be.mails.length === 2, "both messages"); assert.ok(be.mails.some((m) => m.includes("Subject: rawsub")));
  }],
  ["go-browser-shot", ["go-browser-shot"], "go-browser-shot", "chrome", async (c) => { const j = await c.json("/"); assert.equal(j.title, "dply base browser"); assert.equal(j.pngMagic, "PNG"); }],
  ["go-analytics-hits", ["go-analytics-hits"], "go-analytics-hits", {}, (c) => has(c, "/page/home?from=x", "counted home")],
  ...rustCases,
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
  let be = null; // env may be a backend name: start it, or skip the case when it is not installed
  if (typeof env === "string") { be = await backends[env](); if (!be) return { name, ok: true, skipped: true, ms: 0 }; env = be.env; }
  const [port, gw] = [next++, next++];
  const state = mkdtempSync(join(tmp, name + "-"));
  const p = spawn(bin, ["serve", ...(typeof targets === "function" ? targets() : targets).flatMap((t) => [t].flat().flatMap((d) => ["--dir", typeof d === "function" ? d() : ex(d)])).flatMap((d) => Array.isArray(d) ? d : [d]), "--listen", `127.0.0.1:${port}`, "--gateway", `127.0.0.1:${gw}`, "--state", state, "--idle", "30s"], { env: { ...process.env, ...env }, stdio: ["ignore", "pipe", "pipe"] });
  let log = ""; p.stdout.on("data", (d) => log += d); p.stderr.on("data", (d) => log += d);
  const t0 = Date.now();
  try {
    await until(() => fetch(`http://127.0.0.1:${port}/`, { headers: { "x-worker": worker } }).then((r) => r.status < 500), "the server");
    await check(api(port, worker), be);
    return { name, ok: true, ms: Date.now() - t0 };
  } catch (e) {
    return { name, ok: false, ms: Date.now() - t0, why: String(e.message ?? e).split("\n")[0].slice(0, 160), log: log.split("\n").slice(-6).join("\n") };
  } finally { p.kill("SIGTERM"); be?.stop(); await sleep(300); }
};

const want = process.argv.slice(2);
let todo = cases.filter(([n]) => !want.length || want.includes(n));
if (todo.some(([n]) => n.startsWith("rust-"))) {
  try {
    execFileSync("sh", ["-c", 'PATH="$HOME/.cargo/bin:$PATH"; command -v worker-build >/dev/null && rustup target list --installed | grep -q wasm32-unknown-unknown'], { stdio: "ignore" });
    for (const n of rustNames) execFileSync("sh", [join(root, "scripts/build-rust-worker.sh"), n], { stdio: "inherit" });
  } catch { console.log("SKIP  rust-*: needs rustup with the wasm32-unknown-unknown target and `cargo install worker-build`"); todo = todo.filter(([n]) => !n.startsWith("rust-")); }
}
if (!todo.length) { console.error("no such example; have: " + cases.map((c) => c[0]).join(", ")); process.exit(2); }
for (const [n, targets] of cases) if (n.startsWith("go-") && todo.some((t) => t[0] === n)) for (const t of targets.map((t) => t.src ?? t).filter((t) => t.startsWith("go-"))) execFileSync("sh", [join(ex(t), "build.sh")], { stdio: "inherit" }); // the wasm is built, never committed
execFileSync("go", ["build", "-o", bin, "./cmd/workerkit"], { cwd: root, stdio: "inherit" });
await new Promise((ok) => fake.listen(18199, "127.0.0.1", ok));
const results = [];
for (const c of todo) { const r = await run(c); results.push(r); console.log(`${r.skipped ? "SKIP" : r.ok ? "PASS" : "FAIL"}  ${r.name.padEnd(18)} ${(r.ms / 1000).toFixed(1)}s${r.ok ? "" : "  " + r.why}`); }
fake.close();
const failed = results.filter((r) => !r.ok);
for (const r of failed) console.log(`\n--- ${r.name} (last log lines)\n${r.log}`);
console.log(`\n${results.length - failed.length}/${results.length} passed`);
process.exit(failed.length ? 1 : 0);
