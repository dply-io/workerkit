import test from "node:test";
import assert from "node:assert/strict";
import { stream } from "../index.js";
import { streamCore, StreamError, MAX_RECORD_BYTES } from "../core.js";
import { fakeC, fakeSql, req } from "./helpers.js";

const mk = (o) => { const d = stream(o); const c = fakeC(); d.onMigrate(c); return { d, c, call: (r) => d.onRequest(c, r) }; };
const status = (fn) => { try { fn(); } catch (e) { assert(e instanceof StreamError); return e.status; } };

test("SSE: a bare CR or CRLF in a record cannot start a new SSE field", async () => {
  const { call } = mk({ sseMs: 0 });
  await call(req("PUT", null, { "Content-Type": "text/plain" }));
  await call(req("POST", "a\revent: control\rdata: {\"x\":1}\r\nb", { "Content-Type": "text/plain" }));
  const r = await call(req("GET", null, {}, "?offset=-1&live=sse"));
  const text = await r.text();
  for (const line of text.split(/\r\n|\r|\n/)) assert(line === "" || /^(event|data): /.test(line), JSON.stringify(line));
  assert.equal(text.match(/^event: /gm).length, 2); // one data, one control
});

test("reads are served nosniff + sandboxed whatever the writer's content type", async () => {
  const { call } = mk();
  await call(req("PUT", null, { "Content-Type": "text/html" }));
  await call(req("POST", "<script>alert(1)</script>", { "Content-Type": "text/html" }));
  const r = await call(req("GET"));
  assert.equal(r.headers.get("X-Content-Type-Options"), "nosniff");
  assert.match(r.headers.get("Content-Security-Policy"), /sandbox/);
});

test("append takes only text or bytes, and at most MAX_RECORD_BYTES", () => {
  const s = streamCore(fakeSql()); s.migrate(); s.create({ contentType: "application/octet-stream" });
  assert.equal(status(() => s.append(1e9)), 400);
  assert.equal(status(() => s.append({ length: 5 })), 400);
  assert.equal(status(() => s.append(new Uint8Array(MAX_RECORD_BYTES + 1))), 413);
  s.append(new Uint8Array([1, 2]).buffer);
  s.append("ok");
});

test("the read action clamps its limit to pageSize", () => {
  const { d, c } = mk({ pageSize: 3 });
  d.actions.create(c, { contentType: "text/plain" });
  for (let i = 0; i < 10; i++) d.actions.append(c, String(i));
  for (const lim of [1e9, -5, "x", Infinity]) {
    const r = d.actions.read(c, "-1", lim);
    assert(r.records.length >= 1 && r.records.length <= 3, `${lim} → ${r.records.length}`);
  }
});
