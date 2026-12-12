import test from "node:test";
import assert from "node:assert/strict";
import { stream } from "../index.js";
import { openStream } from "../client.js";
import { fakeC, req } from "./helpers.js";

const mk = (o) => { const d = stream(o); const c = fakeC(); d.onMigrate(c); return { d, c, call: (r) => d.onRequest(c, r) }; };
const put = (call, ct = "text/plain") => call(req("PUT", null, { "Content-Type": ct }));
const post = (call, body, h = {}) => call(req("POST", body, { "Content-Type": "text/plain", ...h }));

test("404 for a missing stream; PUT creates then is idempotent", async () => {
  const { call } = mk();
  assert.equal((await call(req("GET"))).status, 404);
  assert.equal((await call(req("HEAD"))).status, 404);
  assert.equal((await put(call)).status, 201);
  assert.equal((await put(call)).status, 200);
  assert.equal((await put(call, "application/json")).status, 409);
});

test("append then read: ordering, content type, offsets resume", async () => {
  const { call } = mk();
  await put(call);
  const p1 = await post(call, "one"); assert.equal(p1.status, 204);
  await post(call, "two");
  const r = await call(req("GET"));
  assert.equal(await r.text(), "onetwo");
  assert.equal(r.headers.get("Content-Type"), "text/plain");
  assert.equal(r.headers.get("Stream-Up-To-Date"), "true");
  const next = r.headers.get("Stream-Next-Offset");
  assert.equal(p1.headers.get("Stream-Next-Offset") < next, true);
  await post(call, "three");
  const r2 = await call(req("GET", null, {}, `?offset=${next}`));
  assert.equal(await r2.text(), "three");
  const r0 = await call(req("GET", null, {}, `?offset=${p1.headers.get("Stream-Next-Offset")}`));
  assert.equal(await r0.text(), "twothree");
});

test("idempotent producer over HTTP", async () => {
  const { call } = mk();
  await put(call);
  const h = (s) => ({ "Producer-Id": "p", "Producer-Epoch": "0", "Producer-Seq": String(s) });
  assert.equal((await post(call, "a", h(0))).status, 200);
  assert.equal((await post(call, "a", h(0))).status, 204);
  assert.equal((await post(call, "b", h(5))).status, 409);
  assert.equal((await post(call, "b", { "Producer-Id": "p" })).status, 400);
  assert.equal(await (await call(req("GET"))).text(), "a");
});

test("JSON streams read back as an array", async () => {
  const { call } = mk();
  await put(call, "application/json");
  await call(req("POST", '[{"a":1},{"b":2}]', { "Content-Type": "application/json" }));
  assert.deepEqual(await (await call(req("GET"))).json(), [{ a: 1 }, { b: 2 }]);
  assert.deepEqual(await (await call(req("GET", null, {}, "?offset=now"))).json(), []);
});

test("long-poll is released by an append", async () => {
  const { call, c } = mk();
  await put(call);
  const tail = (await call(req("GET"))).headers.get("Stream-Next-Offset");
  const pending = call(req("GET", null, {}, `?offset=${tail}&live=long-poll`));
  assert.equal(c.vars.waiters.size, 1);
  await post(call, "hi");
  const r = await pending;
  assert.equal(r.status, 200);
  assert.equal(await r.text(), "hi");
  assert(r.headers.get("Stream-Cursor"));
  assert.equal(c.vars.waiters.size, 0);
});

test("long-poll timeout answers 204 up to date", async () => {
  const { call } = mk({ longPollMs: 20 });
  await put(call);
  const tail = (await call(req("GET"))).headers.get("Stream-Next-Offset");
  const r = await call(req("GET", null, {}, `?offset=${tail}&live=long-poll`));
  assert.equal(r.status, 204);
  assert.equal(r.headers.get("Stream-Up-To-Date"), "true");
  assert.equal(r.headers.get("Stream-Next-Offset"), tail);
});

test("SSE framing: data + control events, live append, then close", async () => {
  const { call } = mk({ sseMs: 5000 });
  await put(call);
  await post(call, "one\ntwo");
  const r = await call(req("GET", null, {}, "?offset=-1&live=sse"));
  assert.equal(r.headers.get("Content-Type"), "text/event-stream");
  const reader = r.body.getReader(); const dec = new TextDecoder(); let buf = "";
  const until = async (s) => { while (!buf.includes(s)) { const { value, done } = await reader.read(); if (done) break; buf += dec.decode(value); } };
  await until('"upToDate":true}\n\n');
  assert.match(buf, /^event: data\ndata: one\ndata: two\n\nevent: control\ndata: \{"streamNextOffset":"0+1","streamCursor":"\d+","upToDate":true\}\n\n/);
  buf = "";
  await post(call, "live");
  await until("control");
  assert.match(buf, /event: data\ndata: live\n\nevent: control/);
  buf = "";
  await post(call, "", { "Stream-Closed": "true" });
  await until('"streamClosed":true');
  assert.match(buf, /"streamClosed":true/);
  await reader.cancel();
});

test("actions append/read/info, record broadcast, delete", async () => {
  const { d, c, call } = mk();
  d.actions.create(c, { contentType: "application/json" });
  const w = call(req("GET", null, {}, `?offset=${d.actions.info(c).nextOffset}&live=long-poll`));
  d.actions.append(c, { n: 1 });
  assert.deepEqual(await (await w).json(), [{ n: 1 }]);
  assert.deepEqual(c.events[0], ["record", { offset: "0000000000000001", data: { n: 1 } }]);
  assert.deepEqual(d.actions.read(c, "-1").records.map((x) => x.data), [{ n: 1 }]);
  assert.equal((await call(req("DELETE"))).status, 204);
  assert.equal((await call(req("GET"))).status, 404);
});

test("client: create, append, read, tail", async () => {
  const { call } = mk({ longPollMs: 50 });
  const real = globalThis.fetch;
  globalThis.fetch = async (u, init = {}) => call(new Request(u, init));
  try {
    const s = openStream("http://x/actors/s/k/request/");
    assert.equal((await s.create({ contentType: "application/json" })).created, true);
    await s.append({ a: 1 });
    const r = await s.read("-1");
    assert.deepEqual(r.data, [{ a: 1 }]);
    const got = [];
    const stop = s.tail(r.nextOffset, (x) => got.push(x));
    await s.append([{ a: 2 }, { a: 3 }]);
    for (let i = 0; i < 50 && got.length < 2; i++) await new Promise((ok) => setTimeout(ok, 10));
    stop();
    assert.deepEqual(got, [{ a: 2 }, { a: 3 }]);
  } finally { globalThis.fetch = real; }
});

test("SSE on a JSON stream sends the records as one JSON array", async () => {
  const { call } = mk({ sseMs: 300 });
  await put(call, "application/json");
  await post(call, '{"n":1}', { "Content-Type": "application/json" });
  const text = await (await call(req("GET", null, {}, "?offset=-1&live=sse"))).text();
  assert.match(text, /^event: data\ndata: \[\{"n":1\}\]\n\nevent: control\n/);
});
