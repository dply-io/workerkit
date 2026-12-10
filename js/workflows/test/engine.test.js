import test from "node:test";
import assert from "node:assert/strict";
import { createEngine, FatalError, Loop, HistoryDivergedError, StepFailedError } from "../engine.js";
import { memHost } from "../testing/host.js";

const mk = (fn, opts) => { const host = memHost(); const run = (input) => createEngine(host, fn, opts).run(input); host.wake = () => run(); return { host, run }; };

test("steps run once, results replay from history, across a discarded engine", async () => {
  const calls = { a: 0, b: 0 };
  const { host, run } = mk(async (ctx) => {
    const a = await ctx.step("a", () => { calls.a++; return { n: 1, d: new Date(0) }; });
    await ctx.sleep("nap", 50);
    const b = await ctx.step("b", () => { calls.b++; return a.n + 1; });
    return b;
  });
  let r = await run(null);
  assert.equal(r.status, "suspended");
  assert.deepEqual(calls, { a: 1, b: 0 });
  assert.equal(typeof host.history().entries.a.value.d, "string"); // normalised like a replay
  r = await run(); // "crash": fresh engine, same history, timer not due
  assert.equal(r.status, "suspended");
  assert.deepEqual(calls, { a: 1, b: 0 });
  r = await host.advance(50);
  assert.deepEqual(r, { status: "completed", value: 2 });
  assert.deepEqual(calls, { a: 1, b: 1 });
  assert.deepEqual(await run(), r); // terminal: no rerun
  assert.deepEqual(calls, { a: 1, b: 1 });
});

test("sleepUntil uses an absolute time and the timer is set through the host", async () => {
  const { host, run } = mk(async (ctx) => { await ctx.sleepUntil("t", 5000); return "up"; });
  await run();
  assert.equal(host.timers.get("t"), 5000);
  assert.equal((await host.advance(3999)), undefined);
  assert.equal((await host.advance(1)).status, "completed");
});

test("retry schedule: exponential backoff via setTimer, capped, then terminal failure", async () => {
  let n = 0;
  const errors = [];
  const { host, run } = mk(async (ctx) => ctx.step({ name: "flaky", maxRetries: 3, retryBackoffBase: 100, retryBackoffMax: 250, run: () => { n++; throw new Error("boom"); } }),
    { onError: (e) => errors.push(e) });
  const t0 = host.now();
  let r = await run();
  assert.equal(r.status, "suspended");
  assert.equal(host.timers.get("flaky"), t0 + 100);
  assert.equal(await host.advance(99), undefined); assert.equal(n, 1);
  r = await host.advance(1); assert.equal(r.status, "suspended"); assert.equal(n, 2);
  assert.equal(host.timers.get("flaky"), host.now() + 200);
  r = await host.advance(200); assert.equal(n, 3);
  assert.equal(host.timers.get("flaky"), host.now() + 250); // capped
  r = await host.advance(250);
  assert.equal(n, 4);
  assert.equal(r.status, "failed");
  assert.match(r.error.message, /boom/);
  assert.deepEqual(errors.filter((e) => e.type === "step").map((e) => [e.attempt, e.willRetry]), [[1, true], [2, true], [3, true], [4, false]]);
});

test("a retry that succeeds stores the result once", async () => {
  let n = 0;
  const { host, run } = mk((ctx) => ctx.step("s", ({ attempt }) => { n++; if (attempt < 2) throw new Error("x"); return attempt; }));
  await run();
  const r = await host.advance(100);
  assert.deepEqual(r, { status: "completed", value: 2 });
  assert.equal(n, 2);
});

test("FatalError is not retried; tryStep returns a result object", async () => {
  let n = 0;
  const { run } = mk(async (ctx) => {
    const r = await ctx.tryStep({ name: "f", run: () => { n++; throw new FatalError("nope"); } });
    const ok = await ctx.tryStep("g", () => 7);
    return { r, ok };
  });
  const r = await run();
  assert.equal(n, 1);
  assert.equal(r.value.r.ok, false);
  assert.equal(r.value.r.failure.error.message, "nope");
  assert.deepEqual(r.value.ok, { ok: true, value: 7 });
});

test("ctx.try recovers a failed step inside a block; later steps continue", async () => {
  const { run } = mk(async (ctx) => {
    const t = await ctx.try("block", async (c) => { await c.step("a", () => 1); return c.step({ name: "b", maxRetries: 0, run: () => { throw new Error("bad"); } }); });
    return { ok: t.ok, msg: t.failure?.error.message, after: await ctx.step("after", () => "done") };
  });
  assert.deepEqual((await run()).value, { ok: false, msg: "bad", after: "done" });
});

test("step timeout is fatal by default, retried with retryOnTimeout", async () => {
  let n = 0;
  const hang = () => { n++; return new Promise(() => {}); };
  let { run } = mk((ctx) => ctx.step({ name: "t", timeout: 10, run: hang }));
  let r = await run();
  assert.equal(r.status, "failed"); assert.match(r.error.message, /timed out/); assert.equal(n, 1);
  n = 0;
  const m = mk((ctx) => ctx.step({ name: "t", timeout: 10, retryOnTimeout: true, maxRetries: 1, retryBackoffBase: 5, run: hang }));
  r = await m.run(); assert.equal(r.status, "suspended");
  r = await m.host.advance(5); assert.equal(r.status, "failed"); assert.equal(n, 2);
});

test("ephemeral steps are not stored and re-run on replay", async () => {
  let n = 0;
  const { host, run } = mk(async (ctx) => { await ctx.step({ name: "e", ephemeral: true, run: () => ++n }); await ctx.sleep("s", 10); return n; });
  await run(); await host.advance(10);
  assert.equal(n, 2);
  assert.equal(host.history().entries.e, undefined);
});

test("queue wait suspends, resumes on send; timeout yields undefined / []", async () => {
  const { host, run } = mk(async (ctx) => {
    const m = await ctx.queue.next("go", { names: ["jobs"] });
    const batch = await ctx.queue.nextBatch("many", { names: ["b"], count: 3, timeout: 100 });
    const none = await ctx.queue.next("late", { names: ["z"], timeout: 50 });
    return { body: m.body, batch: batch.map((x) => x.body), none };
  });
  let r = await run();
  assert.deepEqual(r, { status: "suspended", waits: [{ queue: ["jobs"] }] });
  host.send("jobs", "hello");
  host.send("b", 1); host.send("b", 2);
  r = await run();
  assert.equal(r.status, "suspended"); // batch took 2 of up to 3 -> completes with 2 immediately
  assert.equal(host.history().entries.many.messages.length, 2);
  assert.ok(host.timers.has("late"));
  r = await host.advance(50);
  assert.deepEqual(r.value, { body: "hello", batch: [1, 2] });
});

test("queue message complete() reaches the host", async () => {
  const done = [];
  const { host, run } = mk((ctx) => ctx.queue.next("q").then(async (m) => { await m.complete("ack"); return m.body; }));
  host.completeQueue = (id, name, v) => done.push([id, name, v]);
  host.send("q", "x", "m1");
  assert.equal((await run()).value, "x");
  assert.deepEqual(done, [["m1", "q", "ack"]]);
});

test("loop with state, break value, and history pruning", async () => {
  const { host, run } = mk((ctx) => ctx.loop({
    name: "count", state: 0, historyKeep: 1,
    run: async (c, n) => { await c.step("tick", () => n); return n >= 4 ? Loop.break(n * 10) : Loop.continue(n + 1); },
  }));
  const r = await run();
  assert.deepEqual(r.value, 40);
  const keys = Object.keys(host.history().entries);
  assert.ok(!keys.some((k) => k.startsWith("count[0]")), "old iterations pruned");
  assert.ok(keys.includes("count[4]/tick"));
  assert.ok(Object.keys(host.history().scopes).every((s) => !s.startsWith("count[0]")));
});

test("loop resumes mid-iteration after a crash without rerunning finished iterations", async () => {
  const calls = [];
  const { host, run } = mk((ctx) => ctx.loop("l", async (c) => {
    const i = await c.step("i", () => { calls.push("i"); return calls.length; });
    await c.sleep("wait", 10);
    return i >= 2 ? Loop.break(i) : undefined; // plain return = continue
  }));
  await run(); await host.advance(10); // iteration 0 done, iteration 1 sleeping
  assert.equal(calls.length, 2);
  const r = await host.advance(10);
  assert.equal(r.value, 2);
  assert.equal(calls.length, 2);
});

test("join runs branches, keyed results; one branch sleeping suspends the whole join", async () => {
  const calls = { a: 0, b: 0 };
  const { host, run } = mk(async (ctx) => ctx.join("both", {
    a: async (c) => { calls.a++; return c.step("sa", () => "A"); },
    b: async (c) => { await c.sleep("nap", 30); calls.b++; return c.step("sb", () => "B"); },
  }));
  let r = await run();
  assert.equal(r.status, "suspended");
  assert.equal(host.history().entries["both.a/sa"].value, "A");
  r = await host.advance(30);
  assert.deepEqual(r.value, { a: "A", b: "B" });
});

test("join fails with a branch's terminal failure", async () => {
  const { run } = mk((ctx) => ctx.join("j", { a: (c) => c.step({ name: "x", maxRetries: 0, run: () => { throw new Error("no"); } }), b: (c) => c.step("y", () => 1) }));
  const r = await run();
  assert.equal(r.status, "failed"); assert.match(r.error.message, /no/);
});

test("race: first finisher wins, the loser is cancelled, and the winner is recorded", async () => {
  const { host, run } = mk(async (ctx) => {
    const r = await ctx.race("r", [
      { name: "slow", run: async (c) => { await c.sleep("long", 1000); return "slow"; } },
      { name: "fast", run: async (c) => { await c.sleep("short", 10); return "fast"; } },
    ]);
    return r;
  });
  let r = await run();
  assert.equal(r.status, "suspended");
  r = await host.advance(10);
  assert.deepEqual(r.value, { winner: "fast", value: "fast" });
  r = await host.advance(2000); // stale long timer wakes nothing new
  assert.equal(host.history().entries.r.winner, "fast");
});

test("race against a queue message", async () => {
  const { host, run } = mk((ctx) => ctx.race("r", [
    { name: "msg", run: async (c) => (await c.queue.next("m", { names: ["approve"] })).body },
    { name: "timeout", run: async (c) => { await c.sleep("t", 100); return "timed out"; } },
  ]));
  await run();
  host.send("approve", "yes");
  assert.deepEqual((await run()).value, { winner: "msg", value: "yes" });
});

test("versioning: new instances take the new path, old histories keep the old one", async () => {
  const v1 = async (ctx) => { await ctx.step("a", () => 1); await ctx.sleep("s", 10); return ctx.step("b", () => "old"); };
  const v2 = async (ctx) => {
    await ctx.step("a", () => 1);
    const v = await ctx.getVersion("add-audit", 2);
    if (v >= 2) await ctx.step("audit", () => 0);
    await ctx.sleep("s", 10);
    return ctx.step("b", () => (v >= 2 ? "new" : "old"));
  };
  // old instance started under v1, resumed under v2
  const host = memHost();
  assert.equal((await createEngine(host, v1).run()).status, "suspended");
  await host.advance(10);
  assert.deepEqual(await createEngine(host, v2).run(), { status: "completed", value: "old" });
  assert.equal(host.history().entries.audit, undefined);
  // fresh instance on v2
  const h2 = memHost();
  await createEngine(h2, v2).run(); await h2.advance(10);
  assert.equal(h2.history().entries["add-audit"].value, 2);
  assert.equal((await createEngine(h2, v2).run()).value, "new");
});

test("removed() lets old histories drop a step while new ones skip it", async () => {
  const old = async (ctx) => { await ctx.step("legacy", () => 1); await ctx.sleep("s", 10); return ctx.step("b", () => "ok"); };
  const next = async (ctx) => { ctx.removed("legacy", "step"); await ctx.sleep("s", 10); return ctx.step("b", () => "ok"); };
  const host = memHost();
  await createEngine(host, old).run(); await host.advance(10);
  assert.equal((await createEngine(host, next).run()).value, "ok");
  const h2 = memHost();
  await createEngine(h2, next).run(); await h2.advance(10);
  assert.equal((await createEngine(h2, next).run()).value, "ok");
});

test("rollback runs handlers in reverse after the last checkpoint on terminal failure", async () => {
  const order = [];
  const st = (name) => ({ name, run: () => name, rollback: (c, out) => { order.push(`${name}:${out}`); } });
  const { host, run } = mk(async (ctx) => {
    await ctx.step(st("one"));
    await ctx.rollbackCheckpoint("cp");
    await ctx.step(st("two"));
    await ctx.step(st("three"));
    await ctx.step({ name: "boom", maxRetries: 0, run: () => { throw new Error("fail"); } });
  });
  const r = await run();
  assert.equal(r.status, "failed");
  assert.deepEqual(order, ["three:three", "two:two"]);
  assert.equal(host.history().entries.one.rolledBack, undefined);
});

test("rollback without a checkpoint covers everything; a rollback failure is reported", async () => {
  const order = [];
  const { run } = mk(async (ctx) => {
    await ctx.step({ name: "a", run: () => 1, rollback: () => { order.push("a"); } });
    await ctx.step({ name: "b", run: () => 2, rollback: () => { throw new Error("cannot undo"); } });
    await ctx.step({ name: "c", run: () => 3, rollback: () => { order.push("c"); } });
    throw new Error("end");
  });
  const r = await run();
  assert.deepEqual(order, ["c"]);
  assert.equal(r.status, "failed");
  assert.match(r.error.message, /rollback of step "b" failed/);
});

test("nondeterminism: a different step name at a recorded location throws", async () => {
  const host = memHost();
  await createEngine(host, async (ctx) => { await ctx.step("original", () => 1); await ctx.sleep("s", 10); }).run();
  await host.advance(10);
  await assert.rejects(
    createEngine(host, async (ctx) => { await ctx.step("renamed", () => 1); }).run(),
    (e) => e instanceof HistoryDivergedError && /original/.test(e.message) && /renamed/.test(e.message),
  );
  assert.equal(host.history().status, "running"); // not marked failed: fix the code and resume
});

test("a different entry type at a recorded location also throws; duplicate names are refused", async () => {
  const host = memHost();
  await createEngine(host, async (ctx) => { await ctx.step("x", () => 1); await ctx.sleep("s", 10); }).run();
  await assert.rejects(createEngine(host, async (ctx) => { await ctx.sleep("x", 1); }).run(), HistoryDivergedError);
  const dup = await createEngine(memHost(), async (ctx) => { await ctx.step("d", () => 1); await ctx.step("d", () => 1); }).run();
  assert.equal(dup.status, "failed"); assert.match(dup.error.message, /duplicate/);
});

test("cancel marks the history and clears pending timers", async () => {
  const host = memHost();
  const eng = createEngine(host, (ctx) => ctx.sleep("s", 1000));
  await eng.run();
  assert.equal(host.timers.size, 1);
  assert.equal(await eng.cancel(), "cancelled");
  assert.equal(host.timers.size, 0);
  assert.deepEqual(await createEngine(host, (ctx) => ctx.sleep("s", 1)).run(), { status: "cancelled" });
});

test("failed workflow result carries the error; StepFailedError is exported", async () => {
  const { run } = mk((ctx) => ctx.step({ name: "s", maxRetries: 0, run: () => { throw new Error("bye"); } }));
  assert.equal((await run()).status, "failed");
  assert.ok(new StepFailedError("s", "r") instanceof Error);
});
