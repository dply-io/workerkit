import test from "node:test";
import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { workflow } from "../index.js";
import { HistoryDivergedError } from "../engine.js";

// Minimal stub of the actors contract's `c`: raw SQL, recorded schedule.at, recorded broadcast, c.queue.next.
function stub() {
  const db = new DatabaseSync(":memory:");
  const c = {
    sql: { exec(sql, ...b) { const st = db.prepare(sql); const rows = /^\s*(SELECT|PRAGMA)/i.test(sql) ? st.all(...b) : (st.run(...b), []); return { toArray: () => rows }; } },
    scheduled: [], events: [], queues: new Map(),
    schedule: { at(ts, action, ...args) { c.scheduled.push({ ts, action, args }); } },
    broadcast(event, ...args) { c.events.push([event, ...args]); },
    queue: { async next(name, { count = 1 } = {}) { return (c.queues.get(name) ?? []).splice(0, count); } },
  };
  return c;
}
const boot = async (def, c) => { await def.onMigrate(c); await def.onWake(c); };

test("start runs to the first wait, schedules the wake via c.schedule.at, broadcasts status", async () => {
  let t = 1000, bodies = 0;
  const def = workflow(async (ctx, input) => {
    const a = await ctx.step("a", () => { bodies++; return input.n * 2; });
    await ctx.sleep("nap", 500);
    return ctx.step("b", () => a + 1);
  }, { now: () => t });
  const c = stub();
  await boot(def, c);
  const s = await def.actions.start(c, { n: 5 });
  assert.equal(s.status, "waiting");
  assert.deepEqual(c.scheduled.map((x) => [x.ts, x.action, x.args]), [[1500, "__wf_wake", ["nap"]]]);
  assert.equal((await def.actions.start(c, { n: 99 })).status, "waiting"); // idempotent
  assert.equal(bodies, 1);
  // early wake is ignored, then due wake finishes it
  await def.actions.__wf_wake(c, "nap");
  assert.equal(def.actions.status(c).status, "waiting");
  t = 1500;
  await def.actions.__wf_wake(c, "nap");
  assert.deepEqual(def.actions.result(c), { status: "completed", value: 11 });
  assert.deepEqual(c.events.map((e) => e[1].status), ["waiting", "completed"]);
  assert.equal(bodies, 1);
  assert.deepEqual(def.actions.history(c).map((e) => e.key), ["a", "nap", "b"]);
});

test("onWake resumes a run after a crash without re-running finished steps; onQueue resumes a queue wait", async () => {
  let bodies = 0;
  const def = workflow(async (ctx) => {
    await ctx.step("a", () => { bodies++; });
    const m = await ctx.queue.next("approval", { names: ["approve"] });
    return m.body;
  });
  const c = stub();
  await boot(def, c);
  assert.equal((await def.actions.start(c)).status, "waiting");
  await boot(def, c); // "crash": new wake, same SQL
  assert.equal(def.actions.status(c).status, "waiting");
  c.queues.set("approve", [{ id: "1", body: "yes" }]);
  await def.onQueue(c, "approve");
  assert.deepEqual(def.actions.result(c), { status: "completed", value: "yes" });
  assert.equal(bodies, 1);
});

test("cancel, failure status and a diverged history reported as blocked", async () => {
  const c = stub();
  const slow = workflow((ctx) => ctx.sleep("s", 10_000));
  await boot(slow, c);
  await slow.actions.start(c);
  assert.equal((await slow.actions.cancel(c)).status, "cancelled");

  const c2 = stub();
  const bad = workflow((ctx) => ctx.step({ name: "x", maxRetries: 0, run: () => { throw new Error("kaput"); } }));
  await boot(bad, c2);
  const s = await bad.actions.start(c2);
  assert.equal(s.status, "failed"); assert.match(s.error.message, /kaput/);

  const c3 = stub();
  await boot(workflow((ctx) => ctx.sleep("old", 10_000)), c3);
  const v1 = workflow((ctx) => ctx.sleep("old", 10_000));
  await v1.actions.start(c3);
  const v2 = workflow((ctx) => ctx.sleep("renamed", 1));
  await v2.onWake(c3);
  assert.equal(c3.events.at(-1)[1].status, "blocked");
  assert.equal(v2.actions.status(c3).status, "blocked");
});

test("complete() on a queue message reaches the actor's queue message (a sender using send({wait}) gets its answer)", async () => {
  const def = workflow(async (ctx) => {
    const m = await ctx.queue.next("jobs");
    m.complete({ got: m.body });
    return "done";
  });
  const c = stub();
  const answers = [];
  await boot(def, c);
  await def.actions.start(c);
  c.queues.set("jobs", [{ id: "7", body: "x", complete: (v) => answers.push(v) }]);
  await def.onQueue(c, "jobs");
  assert.deepEqual(answers, [{ got: "x" }]);
  assert.equal(def.actions.status(c).status, "completed");
});
