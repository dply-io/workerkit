// Pure replay engine. No Durable Object or actor imports: everything it needs comes from `host`:
//   { load(): Promise<History|null>, save(History): Promise<void>, setTimer(id, atMs), clearTimer(id),
//     takeQueue(name, count): Promise<{id?, body}[]>, now(): number, completeQueue?(id, name, value) }
// History is JSON: { v, status, input, result, error, n, entries: {key: entry}, scopes: {scope: [[name,type]...]} }.
// An entry's key is its location: the scope path (loop iterations `loop[3]`, branches `join.a`) plus its name.
// Re-running the workflow function replays finished entries and stops (SUSPEND) at the first unfinished one.

export class FatalError extends Error { constructor(m, o) { super(m, o); this.name = "FatalError"; } }
export class StepFailedError extends Error {
  constructor(step, reason) { super(`step "${step}" failed: ${reason}`); this.name = "StepFailedError"; this.step = step; this.reason = reason; }
}
export class StepTimeoutError extends Error { constructor(step, ms) { super(`step "${step}" timed out after ${ms}ms`); this.name = "StepTimeoutError"; } }
export class HistoryDivergedError extends Error { constructor(m) { super(m); this.name = "HistoryDivergedError"; } }
export class RollbackError extends Error { constructor(m) { super(m); this.name = "RollbackError"; } }
export class WorkflowCancelledError extends Error { constructor() { super("workflow cancelled"); this.name = "WorkflowCancelledError"; } }

export const Loop = {
  break: (value) => ({ __loop: "break", value }),
  continue: (state) => ({ __loop: "continue", state }),
};

const SUSPEND = { suspend: true };
const TERMINAL = new Set(["completed", "failed", "cancelled"]);
const norm = (v) => (v === undefined ? undefined : JSON.parse(JSON.stringify(v)));
const errInfo = (e) => ({ name: e?.name ?? "Error", message: e?.message ?? String(e) });
const DEFAULTS = { maxRetries: 3, retryBackoffBase: 100, retryBackoffMax: 30000, timeout: 30000, retryOnTimeout: false };

export function createEngine(host, fn, opts = {}) {
  const D = { ...DEFAULTS, ...opts.defaults };
  const stepContext = opts.stepContext ?? ((i) => i);
  const onError = async (ev) => { try { await opts.onError?.(ev); } catch {} };

  async function run(input) {
    let h = await host.load();
    if (!h) h = { v: 1, status: "running", input: norm(input), n: 0, entries: {}, scopes: {} };
    if (TERMINAL.has(h.status)) return outcome(h);
    const R = { h, handlers: new Map(), waits: [], chain: Promise.resolve(), closed: false };
    const commit = () => (R.closed ? Promise.resolve() : (R.chain = R.chain.then(() => host.save(R.h))));
    const key = (scope, name) => (scope ? `${scope}/${name}` : name);
    const child = (c, scope) => ({ scope, idx: 0, parent: c, dead: false });
    const alive = (c) => { for (let x = c; x; x = x.parent) if (x.dead) throw new WorkflowCancelledError(); };
    const timerWait = async (id, at) => { R.waits.push({ timer: at, id }); await host.setTimer(id, at); };
    const entry = (k, init) => (R.h.entries[k] ||= { ...init, n: ++R.h.n });

    function slot(c, name, type) {
      alive(c);
      if (typeof name !== "string" || !name || /[/[\]]/.test(name)) throw new Error(`invalid workflow entry name: ${JSON.stringify(name)}`);
      const list = (R.h.scopes[c.scope] ||= []);
      const rec = list[c.idx];
      if (rec) {
        if (rec[0] !== name || rec[1] !== type) {
          throw new HistoryDivergedError(`workflow history diverged at "${key(c.scope, name)}": history has ${rec[1]} "${rec[0]}", code now runs ${type} "${name}"`);
        }
      } else {
        if (list.some((r) => r[0] === name)) throw new Error(`duplicate workflow entry name "${name}" in scope "${c.scope || "(root)"}"`);
        list.push([name, type]);
      }
      c.idx++;
      return key(c.scope, name);
    }

    async function body(o, attempt) {
      const ac = new AbortController();
      let t;
      const p = Promise.resolve().then(() => o.run(stepContext({ name: o.name, attempt, signal: ac.signal })));
      p.catch(() => {});
      if (!o.timeout) return p;
      const to = new Promise((_, rej) => { t = setTimeout(() => { ac.abort(); rej(new StepTimeoutError(o.name, o.timeout)); }, o.timeout); });
      try { return await Promise.race([p, to]); } finally { clearTimeout(t); }
    }

    async function step(c, a, b) {
      const o = { ...D, ...(typeof a === "string" ? { name: a, run: b } : Object.fromEntries(Object.entries(a).filter(([, v]) => v !== undefined))) };
      const k = slot(c, o.name, "step");
      if (o.ephemeral) return norm(await body(o, 1)); // never stored: re-runs on replay, no retries
      if (o.rollback) R.handlers.set(k, o.rollback);
      let e = R.h.entries[k];
      if (e?.status === "completed") return e.value;
      if (e?.status === "failed") throw new StepFailedError(o.name, e.error.message);
      if (e?.retryAt > host.now()) { await timerWait(k, e.retryAt); throw SUSPEND; }
      e = entry(k, { type: "step", name: o.name, status: "pending", attempts: 0 });
      const attempt = e.attempts + 1;
      try {
        const v = norm(await body(o, attempt));
        e.status = "completed"; e.attempts = attempt; e.value = v; delete e.retryAt;
        if (o.rollback) e.rollback = true;
        await commit();
        return v;
      } catch (err) {
        if (err === SUSPEND || err instanceof WorkflowCancelledError) throw err;
        const fatal = err instanceof FatalError || (err instanceof StepTimeoutError && !o.retryOnTimeout);
        const willRetry = !fatal && attempt <= o.maxRetries;
        const delay = Math.min(o.retryBackoffBase * 2 ** (attempt - 1), o.retryBackoffMax);
        e.attempts = attempt;
        await onError({ type: "step", step: o.name, attempt, willRetry, retryDelay: willRetry ? delay : null, error: errInfo(err) });
        if (willRetry) {
          e.retryAt = host.now() + delay;
          await commit();
          await timerWait(k, e.retryAt);
          throw SUSPEND;
        }
        e.status = "failed"; e.error = errInfo(err);
        await commit();
        throw new StepFailedError(o.name, err.message);
      }
    }

    const failure = (e) => ({ ok: false, failure: { step: e.step, error: { message: e.reason } } });
    async function tryStep(c, a, b) {
      try { return { ok: true, value: await step(c, a, b) }; }
      catch (e) { if (e instanceof StepFailedError) return failure(e); throw e; }
    }
    async function tryBlock(c, name, f) {
      const k = slot(c, name, "try");
      try { return { ok: true, value: await f(api(child(c, k))) }; }
      catch (e) { if (e instanceof StepFailedError) return failure(e); throw e; }
    }

    async function until(c, name, type, deadlineOf) {
      const k = slot(c, name, type);
      const e = entry(k, { type, name, status: "waiting", deadline: deadlineOf() });
      if (e.status === "completed") return;
      await commit();
      if (host.now() >= e.deadline) { e.status = "completed"; await host.clearTimer(k); await commit(); return; }
      await timerWait(k, e.deadline);
      throw SUSPEND;
    }

    function prune(prefix) {
      for (const k of Object.keys(R.h.entries)) if (k === prefix || k.startsWith(prefix + "/")) { delete R.h.entries[k]; R.handlers.delete(k); }
      for (const s of Object.keys(R.h.scopes)) if (s === prefix || s.startsWith(prefix + "/") || s.startsWith(prefix + ".")) delete R.h.scopes[s];
    }
    async function loop(c, a, b) {
      const o = typeof a === "string" ? { name: a, run: b } : a;
      const k = slot(c, o.name, "loop");
      const e = entry(k, { type: "loop", name: o.name, status: "running", iteration: 0, pruned: 0, state: norm(o.state) });
      if (e.status === "completed") return e.value;
      const every = o.historyEvery ?? 1, keep = o.historyKeep ?? 1;
      for (;;) {
        const i = e.iteration;
        const r = await o.run(api(child(c, `${k}[${i}]`)), e.state);
        if (r?.__loop === "break") { e.status = "completed"; e.value = norm(r.value); await commit(); return e.value; }
        if (r?.__loop === "continue") e.state = norm(r.state);
        e.iteration = i + 1;
        if (e.iteration % every === 0) for (; e.pruned <= i - keep; e.pruned++) prune(`${k}[${e.pruned}]`);
        await commit();
      }
    }

    async function join(c, name, branches) {
      const k = slot(c, name, "join");
      const names = Object.keys(branches);
      const res = await Promise.allSettled(names.map((n) => {
        const f = branches[n].run ?? branches[n];
        return Promise.resolve().then(() => f(api(child(c, `${k}.${n}`))));
      }));
      const bad = res.find((r) => r.status === "rejected" && r.reason !== SUSPEND);
      if (bad) throw bad.reason;
      if (res.some((r) => r.status === "rejected")) throw SUSPEND;
      return Object.fromEntries(names.map((n, i) => [n, res[i].value]));
    }

    async function race(c, name, branches) {
      const k = slot(c, name, "race");
      const e = R.h.entries[k];
      if (e?.status === "completed") return { winner: e.winner, value: e.value };
      const subs = branches.map((br) => child(c, `${k}.${br.name}`));
      const out = await new Promise((resolve) => {
        let pending = branches.length;
        const errs = [];
        branches.forEach((br, i) => {
          Promise.resolve().then(() => br.run(api(subs[i]))).then(
            (value) => resolve({ i, value }),
            (err) => { errs.push(err); if (--pending === 0) resolve({ errs }); },
          );
        });
      });
      if (out.errs) {
        const bad = out.errs.find((x) => x !== SUSPEND);
        if (bad) throw bad;
        throw SUSPEND;
      }
      subs.forEach((s, i) => { if (i !== out.i) s.dead = true; });
      const value = norm(out.value);
      const w = branches[out.i].name;
      Object.assign(entry(k, { type: "race", name }), { status: "completed", winner: w, value });
      await commit();
      return { winner: w, value };
    }

    async function qnext(c, name, o = {}, batch = false) {
      const k = slot(c, name, "queue");
      const names = o.names ?? [name];
      const e = entry(k, { type: "queue", name, status: "waiting", deadline: o.timeout == null ? undefined : host.now() + o.timeout });
      const shape = (msgs) => {
        const ms = msgs.map((m) => ({ ...m, complete: (v) => (m.complete ? m.complete(v) : host.completeQueue?.(m.id, m.name, v)) }));
        return batch || o.count != null ? ms : ms[0];
      };
      if (e.status === "completed") return shape(e.messages);
      await commit(); // persist the deadline before consuming anything
      const count = o.count ?? 1;
      const msgs = [];
      for (const q of names) {
        if (msgs.length >= count) break;
        for (const m of await host.takeQueue(q, count - msgs.length)) msgs.push({ id: m.id, name: q, body: m.body, complete: m.complete });
      }
      if (msgs.length || (e.deadline != null && host.now() >= e.deadline)) {
        e.status = "completed"; e.messages = msgs;
        await host.clearTimer(k);
        await commit(); // ponytail: a crash between takeQueue and this save loses the messages; needs peek+ack on the host
        return shape(msgs);
      }
      R.waits.push({ queue: names });
      if (e.deadline != null) await timerWait(k, e.deadline);
      throw SUSPEND;
    }

    async function getVersion(c, name, max) {
      if (!Number.isInteger(max) || max < 1) throw new Error("getVersion: max must be an integer >= 1");
      alive(c);
      const rec = (R.h.scopes[c.scope] ||= [])[c.idx];
      if (rec?.[0] === name && rec[1] === "version") return R.h.entries[slot(c, name, "version")].value;
      if (rec) return 1; // history already ran past this point under older code
      const k = slot(c, name, "version");
      entry(k, { type: "version", name, status: "completed", value: max });
      await commit();
      return max;
    }

    function removed(c, name, type) {
      alive(c);
      const rec = (R.h.scopes[c.scope] ||= [])[c.idx];
      if (rec?.[0] !== name) return;
      if (rec[1] !== type) throw new HistoryDivergedError(`removed("${name}", "${type}"): history has a ${rec[1]}`);
      c.idx++;
    }

    async function checkpoint(c, name) {
      const k = slot(c, name, "checkpoint");
      entry(k, { type: "checkpoint", name, status: "completed" });
      await commit();
    }

    function api(c) {
      return {
        input: R.h.input,
        step: (a, b) => step(c, a, b),
        tryStep: (a, b) => tryStep(c, a, b),
        try: (name, f) => tryBlock(c, name, f),
        sleep: (name, ms) => until(c, name, "sleep", () => host.now() + ms),
        sleepUntil: (name, ts) => until(c, name, "sleep", () => ts),
        loop: (a, b) => loop(c, a, b),
        join: (name, br) => join(c, name, br),
        race: (name, br) => race(c, name, br),
        queue: { next: (name, o) => qnext(c, name, o), nextBatch: (name, o) => qnext(c, name, o, true) },
        getVersion: (name, max) => getVersion(c, name, max),
        removed: (name, type) => removed(c, name, type),
        rollbackCheckpoint: (name) => checkpoint(c, name),
      };
    }

    async function rollback() {
      const entries = R.h.entries;
      const cp = Math.max(0, ...Object.values(entries).filter((e) => e.type === "checkpoint").map((e) => e.n));
      const todo = Object.entries(entries)
        .filter(([k, e]) => e.rollback && !e.rolledBack && e.n > cp && R.handlers.has(k))
        .sort((x, y) => y[1].n - x[1].n);
      for (const [k, e] of todo) {
        try {
          await R.handlers.get(k)(stepContext({ name: e.name, attempt: 0, signal: new AbortController().signal }), e.value);
          e.rolledBack = true;
          await commit();
        } catch (err) {
          await onError({ type: "rollback", step: e.name, error: errInfo(err) });
          return new RollbackError(`rollback of step "${e.name}" failed: ${err.message}`);
        }
      }
    }

    try {
      if (!(await host.load())) await commit();
      const value = norm(await fn(api({ scope: "", idx: 0, dead: false }), R.h.input));
      R.h.status = "completed"; R.h.result = value;
    } catch (err) {
      if (err === SUSPEND) {
        await R.chain;
        R.closed = true;
        return { status: "suspended", waits: R.waits };
      }
      if (err instanceof HistoryDivergedError) { await onError({ type: "diverged", error: errInfo(err) }); R.closed = true; throw err; }
      const rb = await rollback();
      R.h.status = "failed"; R.h.error = errInfo(rb ?? err);
      if (rb) R.h.error.cause = errInfo(err);
      await onError({ type: "workflow", error: R.h.error });
    }
    await commit();
    await R.chain;
    R.closed = true;
    return outcome(R.h);
  }

  async function cancel() {
    const h = await host.load();
    if (!h || TERMINAL.has(h.status)) return h?.status ?? null;
    h.status = "cancelled";
    for (const [k, e] of Object.entries(h.entries)) if (e.status !== "completed" && e.status !== "failed") await host.clearTimer(k);
    await host.save(h);
    return "cancelled";
  }

  return { run, cancel };
}

function outcome(h) {
  if (h.status === "completed") return { status: "completed", value: h.result };
  if (h.status === "failed") return { status: "failed", error: h.error };
  return { status: h.status };
}
