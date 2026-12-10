import test from "node:test";
import assert from "node:assert/strict";
import { streamCore, StreamError } from "../core.js";
import { fakeSql } from "./helpers.js";

const mk = (o) => { const s = streamCore(fakeSql(), o); s.migrate(); return s; };
const txt = (r) => r.records.map((x) => new TextDecoder().decode(x.data));
const code = (fn) => { try { fn(); } catch (e) { assert(e instanceof StreamError); return e.status; } };

test("append/read ordering and resume exactly after last record", () => {
  const s = mk(); s.create({ contentType: "text/plain" });
  for (const x of ["a", "b", "c"]) s.append(x);
  const r1 = s.read("-1", 2);
  assert.deepEqual(txt(r1), ["a", "b"]); assert.equal(r1.upToDate, false);
  const r2 = s.read(r1.nextOffset, 2);
  assert.deepEqual(txt(r2), ["c"]); assert.equal(r2.upToDate, true);
  assert.deepEqual(s.read(r2.nextOffset).records, []);
  assert.equal(s.read("now").records.length, 0);
  s.append("d");
  assert.deepEqual(txt(s.read(r2.nextOffset)), ["d"]);
  assert(r1.records[0].offset < r1.records[1].offset);
});

test("content type kept; mismatch 409; missing 404; bad offset 400", () => {
  const s = mk();
  assert.equal(code(() => s.read()), 404);
  s.create({ contentType: "text/plain; charset=utf-8" });
  assert.equal(s.read().contentType, "text/plain; charset=utf-8");
  assert.equal(code(() => s.append("x", { contentType: "application/json" })), 409);
  assert.equal(code(() => s.read("nope")), 400);
  assert.equal(code(() => s.append("")), 400);
  assert.equal(s.create({ contentType: "text/plain" }).created, false);
  assert.equal(code(() => s.create({ contentType: "application/json" })), 409);
});

test("Stream-Seq must increase", () => {
  const s = mk(); s.create();
  s.append("a", { seq: "001" });
  assert.equal(code(() => s.append("b", { seq: "001" })), 409);
  s.append("b", { seq: "002" });
  assert.equal(s.read().records.length, 2);
});

test("idempotent producer", () => {
  const s = mk(); s.create();
  const p = (epoch, seq) => ({ producer: { id: "p", epoch, seq } });
  assert.equal(s.append("a", p(0, 0)).duplicate, false);
  assert.equal(s.append("a", p(0, 0)).duplicate, true);
  assert.equal(s.append("b", p(0, 1)).duplicate, false);
  assert.equal(code(() => s.append("z", p(0, 3))), 409);
  assert.equal(code(() => s.append("z", p(1, 5))), 400);
  s.append("c", p(1, 0));
  assert.equal(code(() => s.append("z", p(0, 9))), 403);
  assert.equal(s.read().records.length, 3);
});

test("JSON mode flattens one level, rejects [] and bad JSON", () => {
  const s = mk(); s.create({ contentType: "application/json" });
  s.append('[1,[2,3]]'); s.append('{"a":1}');
  assert.deepEqual(txt(s.read()), ["1", "[2,3]", '{"a":1}']);
  assert.equal(code(() => s.append("[]")), 400);
  assert.equal(code(() => s.append("{")), 400);
});

test("close, delete, ttl", () => {
  let t = 1000;
  const s = mk({ now: () => t });
  s.create({ ttl: 10 }); s.append("a", { close: true });
  assert.equal(s.read().closed, true);
  assert.equal(code(() => s.append("b")), 409);
  assert.equal(s.append("", { close: true }).closed, true);
  t += 11000;
  assert.equal(code(() => s.read()), 404);
  s.create(); s.delete();
  assert.equal(code(() => s.info()), 404);
});
