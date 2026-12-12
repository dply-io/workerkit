// workflow(fn, opts): turns a workflow function into an actor definition for @workerkit/actors.
// Only the public actor contract is used: c.sql (raw DO SQL, tables _wk_wf_*), c.schedule.at, c.queue.next,
// c.broadcast, and the hooks onMigrate / onWake / onQueue. All replay logic is in engine.js.
import { createEngine } from "./engine.js";

export { Loop, FatalError, StepFailedError, StepTimeoutError, HistoryDivergedError, RollbackError, WorkflowCancelledError, createEngine } from "./engine.js";

const WAKE = "__wf_wake";
const TERMINAL = new Set(["completed", "failed", "cancelled"]);
const locks = new WeakMap(); // c.sql -> { again, p }: one engine run at a time per actor

export function workflow(fn, opts = {}) {
  const now = opts.now ?? Date.now;
  const q = (c, sql, ...b) => c.sql.exec(sql, ...b).toArray();
  const row = (c) => q(c, "SELECT status, last, history FROM _wk_wf_run WHERE id = 1")[0];

  function host(c) {
    return {
      now,
      async load() { const r = row(c); return r ? JSON.parse(r.history) : null; },
      async save(h) {
        q(c, "INSERT INTO _wk_wf_run (id, status, last, history) VALUES (1, ?, '', ?) ON CONFLICT(id) DO UPDATE SET status = excluded.status, history = excluded.history", h.status, JSON.stringify(h));
      },
      setTimer(id, at) {
        const t = q(c, "SELECT at FROM _wk_wf_timer WHERE id = ?", id)[0];
        if (t && t.at === at) return;
        q(c, "INSERT INTO _wk_wf_timer (id, at) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET at = excluded.at", id, at);
        c.schedule.at(at, WAKE, id);
      },
      clearTimer(id) { q(c, "DELETE FROM _wk_wf_timer WHERE id = ?", id); }, // the alarm row can't be cancelled; a stale wake is ignored
      async takeQueue(name, count) {
        const msgs = (await c.queue.next(name, { count })) ?? [];
        return [].concat(msgs).map((m) => ({ id: m.id, body: m.body, complete: m.complete })); // complete() answers a sender that used send({wait})
      },
    };
  }
  const engine = (c) => createEngine(host(c), fn, {
    defaults: opts.defaults,
    onError: (ev) => opts.onError?.(c, ev),
    stepContext: (info) => Object.assign(Object.create(c), info),
  });

  function emit(c, payload) {
    const s = JSON.stringify(payload);
    const r = row(c);
    if (r && r.last === s) return;
    if (r) q(c, "UPDATE _wk_wf_run SET last = ? WHERE id = 1", s);
    c.broadcast("status", payload);
  }

  async function runOnce(c, init) {
    if (!row(c) && !init) return;
    try {
      const out = await engine(c).run(init?.input);
      emit(c, out.status === "suspended" ? { status: "waiting", waits: out.waits } : out.status === "failed" ? { status: "failed", error: out.error } : { status: out.status });
    } catch (e) {
      emit(c, { status: "blocked", error: { name: e.name, message: e.message } }); // history divergence: fix the code, then resume
    }
  }

  function resume(c, init) {
    let l = locks.get(c.sql);
    if (l) { l.again = true; return l.p; }
    l = { again: false };
    locks.set(c.sql, l);
    l.p = (async () => {
      try { let first = init; do { l.again = false; await runOnce(c, first); first = undefined; } while (l.again); }
      finally { locks.delete(c.sql); }
    })();
    return l.p;
  }

  function status(c) {
    const r = row(c);
    if (!r) return { status: "none" };
    const last = r.last ? JSON.parse(r.last) : { status: r.status };
    return TERMINAL.has(r.status) ? { ...last, status: r.status } : last;
  }

  const user = opts.actions ?? {};
  return {
    ...opts,
    actions: {
      ...user,
      // Idempotent: the actor's key is the run's identity, so a second start returns the existing run.
      async start(c, input) { if (!row(c)) await resume(c, { input }); return status(c); },
      status: (c) => status(c),
      result(c) {
        const r = row(c);
        const h = r && JSON.parse(r.history);
        return { ...status(c), value: h?.result };
      },
      async cancel(c) {
        if (!row(c)) return { status: "none" };
        await engine(c).cancel();
        q(c, "DELETE FROM _wk_wf_timer");
        emit(c, { status: "cancelled" });
        return status(c);
      },
      history(c) {
        const r = row(c);
        if (!r) return [];
        const h = JSON.parse(r.history);
        return Object.entries(h.entries).map(([key, e]) => ({ key, ...e })).sort((a, b) => a.n - b.n);
      },
      async [WAKE](c, id) {
        const t = q(c, "SELECT at FROM _wk_wf_timer WHERE id = ?", id)[0];
        if (!t || t.at > now()) return; // cleared, or rescheduled for later (that schedule has its own wake)
        q(c, "DELETE FROM _wk_wf_timer WHERE id = ?", id);
        await resume(c);
      },
    },
    async onMigrate(c) {
      q(c, "CREATE TABLE IF NOT EXISTS _wk_wf_run (id INTEGER PRIMARY KEY CHECK (id = 1), status TEXT NOT NULL, last TEXT NOT NULL, history TEXT NOT NULL)");
      q(c, "CREATE TABLE IF NOT EXISTS _wk_wf_timer (id TEXT PRIMARY KEY, at INTEGER NOT NULL)");
      await opts.onMigrate?.(c);
    },
    async onWake(c) {
      await opts.onWake?.(c);
      const r = row(c);
      if (r && !TERMINAL.has(r.status)) await resume(c); // crash recovery: replay from history
    },
    async onQueue(c, name) {
      await opts.onQueue?.(c, name);
      const r = row(c);
      if (r && !TERMINAL.has(r.status)) await resume(c);
    },
  };
}
