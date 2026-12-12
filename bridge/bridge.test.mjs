// node --test workers/bridge/bridge.test.mjs : auth, allow-list and limits, against in-memory fakes (no workerd needed).
import test from "node:test";
import assert from "node:assert/strict";
import { bridge } from "./bridge.js";

const TOKEN = "t".repeat(32);
const kv = () => { const m = new Map(); return {
  get() {}, list() {}, delete(k) { m.delete(k); }, async put(k, v) { m.set(k, v); },
  async getWithMetadata(k) { return { value: m.get(k) ?? null, metadata: null }; } }; };
const env = (extra = {}) => ({ BRIDGE_TOKEN: TOKEN, BRIDGE_BINDINGS: "NOTES", NOTES: kv(), OTHER: kv(), PLAIN: "a-variable", ...extra });
const call = (e, path, { method = "GET", token = TOKEN, body, headers } = {}) =>
  bridge(new Request("http://x" + path, { method, body, headers: { ...(token === null ? {} : { authorization: "Bearer " + token }), ...headers } }), e);
const code = async (r) => (await r.json()).error?.code;

test("refuses when the token secret is unset or short", async () => {
  for (const t of [undefined, "", "short"]) {
    const r = await call(env({ BRIDGE_TOKEN: t }), "/v1/kv/NOTES/get?key=a", { token: t || "x" });
    assert.equal(r.status, 503);
  }
});
test("401 without, with a wrong, or with a near-miss token", async () => {
  for (const t of [null, "wrong", TOKEN.slice(0, -1), TOKEN + "x"]) {
    const r = await call(env(), "/v1/kv/NOTES/get?key=a", { token: t });
    assert.equal(r.status, 401); assert.equal(await code(r), "unauthorized");
  }
});
test("auth is checked before the allow-list and routing: no probing without a token", async () => {
  for (const p of ["/v1", "/v1/kv/OTHER/get?key=a", "/nope"]) assert.equal((await call(env(), p, { token: null })).status, 401);
});
test("a binding that is not in BRIDGE_BINDINGS is 403 even though it exists", async () => {
  const r = await call(env(), "/v1/kv/OTHER/get?key=a");
  assert.equal(r.status, 403); assert.equal(await code(r), "not_exposed");
});
test("empty allow-list exposes nothing", async () => {
  assert.equal((await call(env({ BRIDGE_BINDINGS: "" }), "/v1/kv/NOTES/get?key=a")).status, 403);
});
test("strings (variables, secrets, the token itself) never leave, even when listed", async () => {
  const e = env({ BRIDGE_BINDINGS: "PLAIN,BRIDGE_TOKEN,BRIDGE_BINDINGS" });
  for (const n of ["PLAIN", "BRIDGE_TOKEN", "BRIDGE_BINDINGS"]) {
    const r = await call(e, `/v1/secret/${n}/get`);
    assert.equal(r.status, 404); assert.ok(!(await r.text()).includes(TOKEN));
  }
});
test("the kind must match the binding", async () => {
  const r = await call(env(), "/v1/d1/NOTES/query", { method: "POST", body: "{}" });
  assert.equal(r.status, 400); assert.equal(await code(r), "wrong_kind");
});
test("listing shows only exposed bindings, by name and kind", async () => {
  const v = (await (await call(env({ BRIDGE_BINDINGS: "NOTES,PLAIN,GONE" }), "/v1")).json()).value;
  assert.deepEqual(v.bindings, [{ name: "NOTES", kind: "kv" }]);
});
test("kv round trip, and a missing key is 404", async () => {
  const e = env();
  assert.equal((await call(e, "/v1/kv/NOTES/put?key=a%2Fb", { method: "POST", body: "hi" })).status, 200);
  assert.equal(await (await call(e, "/v1/kv/NOTES/get?key=a%2Fb")).text(), "hi");
  assert.equal((await call(e, "/v1/kv/NOTES/get?key=zzz")).status, 404);
});
test("size limits: oversized declared and streamed bodies are 413", async () => {
  const e = env();
  const big = new Uint8Array((25 << 20) + 1);
  assert.equal((await call(e, "/v1/kv/NOTES/put?key=a", { method: "POST", body: big })).status, 413);
  const json = JSON.stringify({ statements: "x".repeat((1 << 20) + 1) });
  const d1 = { prepare() {}, batch() {}, exec() {} };
  assert.equal((await call({ ...e, DB: d1, BRIDGE_BINDINGS: "DB" }, "/v1/d1/DB/batch", { method: "POST", body: json })).status, 413);
});
test("service forwarding cannot leave the bound service", async () => {
  const seen = [];
  const e = env({ BRIDGE_BINDINGS: "BACK", BACK: { fetch: async (r) => { seen.push(r); return new Response("ok"); } } });
  for (const p of ["//evil.example/x", "http://evil.example/", "\\\\evil", "x"]) {
    const r = await call(e, "/v1/service/BACK/fetch?path=" + encodeURIComponent(p));
    assert.equal(r.status, 400, p);
  }
  assert.equal(seen.length, 0);
  const r = await call(e, "/v1/service/BACK/fetch?path=" + encodeURIComponent("/a?b=1"), { headers: { "x-fwd-x-k": "v", "x-fwd-authorization": "no", "x-other": "dropped" } });
  assert.equal(r.status, 200);
  const u = new URL(seen[0].url);
  assert.equal(u.host, "bridge.internal"); assert.equal(u.pathname + u.search, "/a?b=1");
  assert.equal(seen[0].headers.get("x-k"), "v");
  assert.equal(seen[0].headers.get("authorization"), null);
  assert.equal(seen[0].headers.get("x-other"), null);
});
test("rpc refuses dangerous method names", async () => {
  const e = env({ BRIDGE_BINDINGS: "BACK", BACK: { fetch() {} } });
  for (const m of ["then", "constructor", "toString", "_x", "a.b", "fetch"]) assert.equal((await call(e, "/v1/service/BACK/rpc?method=" + m, { method: "POST", body: "{}" })).status, 400, m);
});

// D1 has no local backend without libSQL sqld, so its mapping is checked against a D1-shaped shim over node:sqlite.
test("d1: query modes, params (booleans become 0/1), batch and exec", async () => {
  const { DatabaseSync } = await import("node:sqlite");
  const db = new DatabaseSync(":memory:");
  const stmt = (sql, vals = []) => ({
    bind: (...v) => stmt(sql, v),
    all: async () => ({ results: db.prepare(sql).all(...vals), success: true, meta: {} }),
    first: async () => db.prepare(sql).get(...vals) ?? null,
    run: async () => { const r = db.prepare(sql).run(...vals); return { success: true, meta: { changes: Number(r.changes), last_row_id: Number(r.lastInsertRowid) } }; },
    raw: async () => db.prepare(sql).all(...vals).map(Object.values),
  });
  const DB = { prepare: (s) => stmt(s), batch: (l) => Promise.all(l.map((s) => s.all())), exec: async (s) => { db.exec(s); return { count: 1, duration: 0 }; } };
  const e = env({ DB, BRIDGE_BINDINGS: "DB", BRIDGE_D1_EXEC: "1" });
  const post = async (op, body) => (await call(e, "/v1/d1/DB/" + op, { method: "POST", body: JSON.stringify(body) })).json();
  assert.equal((await post("exec", { sql: "create table t (id integer primary key, name text, ok integer)" })).ok, true);
  const run = (await post("query", { sql: "insert into t (name, ok) values (?, ?)", params: ["ann", true], mode: "run" })).value;
  assert.equal(run.meta.last_row_id, 1);
  const rows = (await post("query", { sql: "select * from t where ok = ?", params: [true] })).value.results;
  assert.deepEqual(rows, [{ id: 1, name: "ann", ok: 1 }]);
  assert.deepEqual((await post("query", { sql: "select name from t", mode: "first" })).value, { name: "ann" });
  assert.deepEqual((await post("query", { sql: "select id, name from t", mode: "raw" })).value, [[1, "ann"]]);
  assert.equal((await post("batch", { statements: [{ sql: "select 1 as a" }, { sql: "select ? as b", params: ["x"] }] })).value.length, 2);
  assert.equal((await post("query", { sql: "select ?", params: [{ a: 1 }] })).error.code, "bad_request");
  assert.equal((await post("query", { sql: "select 1", mode: "nope" })).error.code, "bad_request");
});
test("a service stub (every property looks like a function) is not taken for a kv/r2/d1 binding", async () => {
  const stub = new Proxy({}, { get: () => () => {} });
  const e = env({ S: stub, BRIDGE_BINDINGS: "S" });
  assert.equal((await call(e, "/v1/kv/S/get?key=a")).status, 400);
  assert.deepEqual((await (await call(e, "/v1")).json()).value.bindings, [{ name: "S", kind: "service" }]);
});

const code2 = async (r) => (await r.json()).error?.code;
const post = (e, path, body, token) => call(e, path, { method: "POST", body: typeof body === "string" ? body : JSON.stringify(body), token });
const rpcEnv = (extra = {}) => env({ BRIDGE_BINDINGS: "BACK,COUNTER", BACK: { fetch: async () => new Response("ok"), add: (a, b) => a + b, secret: () => "x" }, COUNTER: { idFromName: (n) => n, get: () => ({ fetch: async () => new Response("ok"), hit: () => 7 }) }, ...extra });

test("rpc is denied unless the exact Binding.method is in BRIDGE_RPC", async () => {
  let e = rpcEnv();
  assert.equal(await code2(await post(e, "/v1/service/BACK/rpc?method=add", { args: [1, 2] })), "rpc_denied");
  e = rpcEnv({ BRIDGE_RPC: "BACK.add, COUNTER.hit" });
  assert.deepEqual(await (await post(e, "/v1/service/BACK/rpc?method=add", { args: [1, 2] })).json(), { ok: true, value: 3 });
  assert.equal((await (await post(e, "/v1/do/COUNTER/rpc?name=a&method=hit", {})).json()).value, 7);
  assert.equal((await post(e, "/v1/service/BACK/rpc?method=secret", {})).status, 403, "another method of an allowed binding");
  assert.equal((await post(rpcEnv({ BRIDGE_RPC: "BACK.add" }), "/v1/do/COUNTER/rpc?name=a&method=hit", {})).status, 403, "another binding");
  assert.equal((await post(rpcEnv({ BRIDGE_RPC: "BACK.ad" }), "/v1/service/BACK/rpc?method=add", {})).status, 403, "no prefix matching");
});
test("fetch forwarding stays on for exposed service and DO bindings without BRIDGE_RPC", async () => {
  const e = rpcEnv();
  assert.equal(await (await call(e, "/v1/service/BACK/fetch?path=/x")).text(), "ok");
  assert.equal(await (await call(e, "/v1/do/COUNTER/fetch?name=a&path=/x")).text(), "ok");
});

const d1env = (extra = {}) => env({ BRIDGE_BINDINGS: "DB", DB: { prepare: (s) => ({ bind: () => ({ all: async () => ({ results: [s] }), run: async () => ({ meta: {} }), first: async () => null, raw: async () => [] }) }), batch: async (l) => l.map(() => ({})), exec: async () => ({ count: 1 }) }, ...extra });
test("d1 exec and DDL / multi-statement SQL are off unless BRIDGE_D1_EXEC=1", async () => {
  const e = d1env();
  assert.equal(await code2(await post(e, "/v1/d1/DB/exec", { sql: "drop table t" })), "d1_exec_off");
  for (const sql of ["drop table t", "create table t (a)", "pragma writable_schema=1", "attach database 'x' as y", "select 1; drop table t", "select 1;select 2", "  -- c\n alter table t add b"]) {
    assert.equal((await post(e, "/v1/d1/DB/query", { sql })).status, 403, sql);
    assert.equal((await post(e, "/v1/d1/DB/batch", { statements: [{ sql }] })).status, 403, "batch: " + sql);
  }
  for (const sql of ["select * from t where a = ?", "INSERT into t values (?)", "update t set a=1", "delete from t", "with x as (select 1) select * from x", "select 1;", "/* c */ select 1"]) {
    assert.equal((await post(e, "/v1/d1/DB/query", { sql, params: [1].slice(0, sql.includes("?") ? 1 : 0) })).status, 200, sql);
  }
  const on = d1env({ BRIDGE_D1_EXEC: "1" });
  assert.equal((await post(on, "/v1/d1/DB/exec", { sql: "drop table t" })).status, 200);
  assert.equal((await post(on, "/v1/d1/DB/query", { sql: "create table t (a)" })).status, 200);
});

const stream = (n, chunk = 1000) => new ReadableStream({ pull(c) { if (n <= 0) return c.close(); const k = Math.min(chunk, n); n -= k; c.enqueue(new Uint8Array(k)); } });
const streamReq = (e, path, n, cl) => bridge(new Request("http://x" + path, { method: "POST", body: stream(n), duplex: "half", headers: { authorization: "Bearer " + TOKEN, ...(cl === undefined ? {} : { "content-length": String(cl) }) } }), e);
const r2env = (extra = {}) => { const seen = { n: 0 }; return { seen, e: env({ BRIDGE_BINDINGS: "F,NOTES", BRIDGE_MAX_BODY: "5000", F: {
  head: async () => ({ key: "k", size: 1 }), get() {}, delete() {}, list() {}, createMultipartUpload() {},
  put: async (k, body) => { if (typeof body !== "string") for await (const c of body) seen.n += c.length; return { key: k, size: seen.n }; } }, ...extra }) }; };
test("R2 put: the limit counts the real bytes, not the Content-Length header", async () => {
  const { e, seen } = r2env();
  assert.equal((await streamReq(e, "/v1/r2/F/put?key=a", 4000, 4000)).status, 200);
  const lie = await streamReq(e, "/v1/r2/F/put?key=b", 20000, 10);       // says 10, sends 20000
  assert.equal(lie.status, 413); assert.equal(await code2(lie), "too_large");
  assert.ok(seen.n < 20000 + 4000, "stopped reading past the limit");
  assert.equal((await streamReq(e, "/v1/r2/F/put?key=c", 100, 99999)).status, 413, "honest oversize header");
  assert.equal((await streamReq(e, "/v1/r2/F/put?key=d", 100)).status, 411, "no Content-Length");
});
test("every other body limit also counts real bytes (lying Content-Length)", async () => {
  const e = env();
  assert.equal((await streamReq(e, "/v1/kv/NOTES/put?key=a", 26 << 20, 5)).status, 413);
  assert.equal((await streamReq(e, "/v1/kv/NOTES/put?key=a", 100, 5)).status, 200);
  const big = JSON.stringify({ args: ["x".repeat((1 << 20) + 10)] });
  const rp = rpcEnv({ BRIDGE_RPC: "BACK.add" });
  assert.equal((await bridge(new Request("http://x/v1/service/BACK/rpc?method=add", { method: "POST", body: new Blob([big]).stream(), duplex: "half", headers: { authorization: "Bearer " + TOKEN, "content-length": "3" } }), rp)).status, 413);
});

test("secrets store get also needs the name in BRIDGE_SECRETS", async () => {
  const mk = (extra = {}) => env({ BRIDGE_BINDINGS: "KEY", KEY: { get: async () => "s3cret" }, ...extra });
  let r = await call(mk(), "/v1/secret/KEY/get");
  assert.equal(r.status, 403); assert.equal(await code2(r), "secret_not_listed");
  assert.equal((await call(mk({ BRIDGE_SECRETS: "OTHER" }), "/v1/secret/KEY/get")).status, 403);
  assert.equal((await (await call(mk({ BRIDGE_SECRETS: "OTHER, KEY" }), "/v1/secret/KEY/get")).json()).value, "s3cret");
  // listed in BRIDGE_SECRETS but not in BRIDGE_BINDINGS: still not exposed
  assert.equal((await call(mk({ BRIDGE_BINDINGS: "", BRIDGE_SECRETS: "KEY" }), "/v1/secret/KEY/get")).status, 403);
});

test("BRIDGE_READ_TOKEN may only call read routes", async () => {
  const RT = "r".repeat(32);
  const { e } = r2env({ BRIDGE_READ_TOKEN: RT });
  const rd = (path, o = {}) => call(e, path, { token: RT, ...o });
  assert.equal((await rd("/v1/kv/NOTES/get?key=zz")).status, 404, "kv get is allowed (404 = reached the binding)");
  assert.equal((await rd("/v1")).status, 200);
  for (const [path, method] of [["/v1/kv/NOTES/put?key=a", "POST"], ["/v1/kv/NOTES/delete?key=a", "POST"], ["/v1/r2/F/put?key=a", "POST"], ["/v1/r2/F/delete?key=a", "POST"], ["/v1/d1/F/query", "POST"], ["/v1/cache/x/put?key=a", "POST"], ["/v1/service/F/rpc?method=a", "POST"], ["/v1/analytics/F/write", "POST"]]) {
    const r = await rd(path, { method, body: "{}" });
    assert.equal(r.status, 403, path); assert.equal(await code2(r), "read_only", path);
  }
  assert.equal((await rd("/v1/r2/F/head?key=a")).status, 200);
  assert.equal((await call(e, "/v1/kv/NOTES/put?key=a", { method: "POST", body: "v" })).status, 200, "the full token still writes");
  assert.equal((await call(e, "/v1/kv/NOTES/get?key=a", { token: RT + "x" })).status, 401);
  // a short or unset read token is not a token
  for (const t of [undefined, "", "short"]) assert.equal((await call(r2env({ BRIDGE_READ_TOKEN: t }).e, "/v1/kv/NOTES/get?key=a", { token: t || "x" })).status, 401);
});

test("an assets binding (a bare fetcher) is reachable through the service route", async () => {
  const e = env({ BRIDGE_BINDINGS: "ASSETS", ASSETS: { fetch: async (r) => new Response("<h1>" + new URL(r.url).pathname + "</h1>", { headers: { "content-type": "text/html" } }) } });
  const r = await call(e, "/v1/service/ASSETS/fetch?path=" + encodeURIComponent("/index.html"));
  assert.equal(r.status, 200); assert.equal(await r.text(), "<h1>/index.html</h1>");
});

// ---- Worker Loader: the loaded code is untrusted, so every limit has a test
const MAIN = "export default { fetch() { return new Response('hi'); } }";
const loaderEnv = (extra = {}, answer = (req) => new Response("hi from " + new URL(req.url).pathname)) => {
  const seen = [];
  const LOADER = { get: (id, cb) => { seen.push({ id, code: cb() }); return { getEntrypoint: () => ({ fetch: async (req) => answer(req) }) }; } };
  return { seen, e: env({ BRIDGE_BINDINGS: "LOADER,NOTES", BRIDGE_LOADERS: "LOADER", LOADER, ...extra }) };
};
const run = (e, body, q = "", token) => post(e, `/v1/loader/LOADER/fetch${q}`, { id: "t", mainModule: "main.js", modules: { "main.js": MAIN }, ...body }, token);

test("loader: runs the code with no env and no network", async () => {
  const { e, seen } = loaderEnv();
  const r = await run(e, {}, "?path=%2Fx");
  assert.equal(r.status, 200); assert.equal(await r.text(), "hi from /x");
  assert.equal(seen.length, 1);
  assert.equal(seen[0].code.globalOutbound, null); assert.ok(!("env" in seen[0].code));
  assert.deepEqual(Object.keys(seen[0].code).sort(), ["compatibilityDate", "globalOutbound", "mainModule", "modules"]);
  assert.equal(seen[0].code.compatibilityDate, "2025-01-01");
});

test("loader: it must be listed in BRIDGE_LOADERS (a dispatch-shaped binding is not enough), and needs the full token", async () => {
  const { e } = loaderEnv({ BRIDGE_LOADERS: "" });
  assert.equal(await code(await run(e, {})), "loader_not_listed");
  const l = loaderEnv({ BRIDGE_READ_TOKEN: "r".repeat(32) });
  assert.equal(await code(await run(l.e, {}, "", "r".repeat(32))), "read_only");
  assert.equal(await code(await run(l.e, {}, "", "wrong")), "unauthorized");
  const notExposed = loaderEnv({ BRIDGE_BINDINGS: "NOTES" });
  assert.equal(await code(await run(notExposed.e, {})), "not_exposed");
  // and the binding cannot be reached as a dispatch namespace
  assert.equal(await code(await post(l.e, "/v1/dispatch/LOADER/fetch?worker=x", {})), "dispatch_not_listed");
});

test("loader: env and globalOutbound can never be passed from PHP", async () => {
  const { e, seen } = loaderEnv();
  assert.equal(await code(await run(e, { env: { NOTES: "x" } })), "loader_denied");
  assert.equal(await code(await run(e, { globalOutbound: "something" })), "loader_denied");
  assert.equal(await code(await run(e, { globalOutbound: null })), "loader_denied");
  assert.equal(await code(await run(e, { compatibilityFlags: ["nodejs_compat"] })), "bad_request");
  assert.equal(seen.length, 0);
});

test("loader: module names are validated", async () => {
  const { e, seen } = loaderEnv();
  for (const n of ["../x.js", "/abs.js", "a//b.js", "a/../b.js", ".hidden.js", "x.txt", "x.js/", "a b.js", "x\u0000.js", "x".repeat(130) + ".js", ""]) {
    const r = await run(e, { mainModule: n, modules: { [n]: MAIN } });
    assert.equal(await code(r), "bad_request", JSON.stringify(n));
  }
  assert.equal(await code(await run(e, { mainModule: "other.js" })), "bad_request"); // not among modules
  assert.equal(await code(await run(e, { modules: { "main.js": 5 } })), "bad_request");
  assert.equal(await code(await run(e, { modules: {} })), "bad_request");
  assert.equal(await code(await run(e, { modules: [MAIN] })), "bad_request");
  assert.equal(await code(await run(e, { id: "bad id!" })), "bad_request");
  assert.equal(await code(await run(e, { compatibilityDate: "latest" })), "bad_request");
  assert.equal(seen.length, 0);
  assert.equal((await run(e, { mainModule: "lib/main.mjs", modules: { "lib/main.mjs": MAIN, "lib/util.js": "export const a = 1" } })).status, 200);
});

test("loader: module count and total size are capped", async () => {
  const { e, seen } = loaderEnv();
  const many = Object.fromEntries(Array.from({ length: 17 }, (_, i) => [`m${i}.js`, "export {}"]));
  assert.equal(await code(await run(e, { mainModule: "m0.js", modules: many })), "bad_request");
  const sixteen = Object.fromEntries(Array.from({ length: 16 }, (_, i) => [`m${i}.js`, "export {}"]));
  assert.equal((await run(e, { mainModule: "m0.js", modules: sixteen })).status, 200);
  const big = "//" + "x".repeat((1 << 20) - 1000);
  assert.equal((await run(e, { modules: { "main.js": MAIN, "a.js": big } })).status, 200); // just under 1 MiB
  assert.equal(await code(await run(e, { modules: { "main.js": MAIN, "a.js": big, "b.js": "//" + "x".repeat(2000) } })), "too_large"); // sum over 1 MiB
  assert.equal(await code(await run(e, { modules: { "main.js": "//" + "x".repeat(2 << 20) } })), "too_large"); // body over the cap
  assert.equal(seen.length, 2);
});

test("loader: the answer is capped, and cannot pose as a bridge error", async () => {
  const huge = loaderEnv({}, () => new Response("x".repeat((1 << 20) + 1)));
  assert.equal(await code(await run(huge.e, {})), "loader_output_too_large");
  const spoof = loaderEnv({}, () => new Response('{"ok":false}', { status: 403, headers: { "x-bridge-error": "1" } }));
  const r = await run(spoof.e, {});
  assert.equal(r.status, 403); assert.equal(r.headers.get("x-bridge-error"), null);
});

test("loader: the same id with other code is another isolate; request fields are passed on", async () => {
  const got = [];
  const { e, seen } = loaderEnv({}, async (req) => { got.push([req.method, new URL(req.url).pathname + new URL(req.url).search, req.headers.get("authorization"), req.headers.get("x-a"), await req.text()]); return new Response("ok"); });
  await run(e, {}); await run(e, {});
  await run(e, { modules: { "main.js": MAIN + "// v2" } });
  assert.equal(seen[0].id, seen[1].id); assert.notEqual(seen[1].id, seen[2].id); assert.ok(seen[0].id.startsWith("t:"));
  const r = await bridge(new Request("http://x/v1/loader/LOADER/fetch?path=%2Fp%3Fa%3D1&method=PUT", { method: "POST", headers: { authorization: "Bearer " + TOKEN, "x-fwd-x-a": "b", "x-fwd-content-type": "text/plain" }, body: JSON.stringify({ id: "t", mainModule: "main.js", modules: { "main.js": MAIN }, body: "payload" }) }), e);
  assert.equal(r.status, 200);
  assert.deepEqual(got.at(-1), ["PUT", "/p?a=1", null, "b", "payload"]);
  assert.equal(await code(await run(e, {}, "?path=//evil.example")), "bad_request");
});

test("loader: listed in /v1 as a loader", async () => {
  const { e } = loaderEnv();
  const r = await (await call(e, "/v1")).json();
  assert.deepEqual(r.value.bindings.find((b) => b.name === "LOADER"), { name: "LOADER", kind: "loader" });
});
