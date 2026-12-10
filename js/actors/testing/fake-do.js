// A fake Durable Object runtime on node:sqlite, for `node --test`.
// Mirrors workerd: SqlStorage cursors, KV storage, one alarm, hibernating WebSockets with attachments.
// Differences: alarms never fire by themselves (call ns.fireAlarm), and nothing is evicted unless you call ns.hibernate.
import { DatabaseSync } from "node:sqlite";

const plain = (r) => ({ ...r });

class Cursor {
  constructor(rows, rowsWritten, columnNames) {
    this._rows = rows;
    this._i = 0;
    this.rowsWritten = rowsWritten;
    this.rowsRead = rows.length;
    this.columnNames = columnNames;
  }
  next() {
    return this._i < this._rows.length ? { done: false, value: this._rows[this._i++] } : { done: true, value: undefined };
  }
  toArray() { const r = this._rows.slice(this._i); this._i = this._rows.length; return r; }
  one() {
    const r = this.toArray();
    if (r.length !== 1) throw new Error(`Expected exactly one result from SQL query, but got ${r.length}.`);
    return r[0];
  }
  raw() { return { next: () => { const n = this.next(); return n.done ? n : { done: false, value: Object.values(n.value) }; }, toArray: () => this.toArray().map(Object.values), [Symbol.iterator]() { return this; } }; }
  [Symbol.iterator]() { return this; }
}

class Sql {
  constructor() { this.db = new DatabaseSync(":memory:"); }
  exec(query, ...binds) {
    binds = binds.map((b) => (b === undefined ? null : b));
    if (!binds.length && /;\s*\S/.test(query)) { this.db.exec(query); return new Cursor([], 0, []); } // several statements
    const st = this.db.prepare(query);
    const cols = st.columns().map((c) => c.name);
    if (cols.length) { const rows = st.all(...binds).map(plain); return new Cursor(rows, 0, cols); }
    return new Cursor([], Number(st.run(...binds).changes), []);
  }
  wipe() {
    const names = this.db.prepare("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").all();
    for (const { name } of names) this.db.exec(`DROP TABLE "${name}"`);
  }
}

class Storage {
  constructor() { this.sql = new Sql(); this.kv = new Map(); this.alarm = null; }
  async get(k) {
    if (Array.isArray(k)) return new Map(k.filter((x) => this.kv.has(x)).map((x) => [x, structuredClone(this.kv.get(x))]));
    return this.kv.has(k) ? structuredClone(this.kv.get(k)) : undefined;
  }
  async put(k, v) { if (typeof k === "object") for (const [a, b] of Object.entries(k)) this.kv.set(a, structuredClone(b)); else this.kv.set(k, structuredClone(v)); }
  async delete(k) { if (Array.isArray(k)) return k.filter((x) => this.kv.delete(x)).length; return this.kv.delete(k); }
  async list({ prefix = "", start, end, limit, reverse } = {}) {
    let keys = [...this.kv.keys()].filter((k) => k.startsWith(prefix) && (start === undefined || k >= start) && (end === undefined || k < end)).sort();
    if (reverse) keys.reverse();
    if (limit) keys = keys.slice(0, limit);
    return new Map(keys.map((k) => [k, structuredClone(this.kv.get(k))]));
  }
  async deleteAll() { this.kv.clear(); this.sql.wipe(); this.alarm = null; } // delete_all_deletes_alarm is the default
  async getAlarm() { return this.alarm; }
  async setAlarm(t) { this.alarm = t instanceof Date ? t.getTime() : t; }
  async deleteAlarm() { this.alarm = null; }
  transactionSync(fn) {
    this.sql.db.exec("SAVEPOINT wk");
    try { const r = fn(); this.sql.db.exec("RELEASE wk"); return r; } catch (e) { this.sql.db.exec("ROLLBACK TO wk; RELEASE wk"); throw e; }
  }
  async transaction(fn) { return fn(); }
}

// ---- WebSockets: an in-memory pair. `server` is handed to the DO, `client` to the test (or the client library).
class FakeWS {
  constructor() { this.readyState = 1; this._inbox = []; this._onmessage = null; this.onclose = null; this.onopen = null; }
  get onmessage() { return this._onmessage; }
  set onmessage(f) { this._onmessage = f; if (f) for (const d of this._inbox.splice(0)) f({ data: d }); }
  addEventListener(t, f) { const k = "on" + t, prev = this[k]; this[k] = prev ? (e) => (prev(e), f(e)) : f; }
  send(data) {
    if (this.readyState !== 1) throw new Error("WebSocket is closed");
    const p = this.peer;
    if (p.entry) p.entry.ns._track(p.entry.message(p, String(data)));
    else queueMicrotask(() => (p._onmessage ? p._onmessage({ data: String(data) }) : p._inbox.push(String(data))));
  }
  close(code = 1000, reason = "") {
    if (this.readyState === 3) return;
    this.readyState = 3;
    const p = this.peer;
    if (p.readyState === 3) return;
    p.readyState = 3;
    if (p.entry) p.entry.ns._track(p.entry.closed(p, code, reason)); // the client closed: the DO sees webSocketClose
    else queueMicrotask(() => p.onclose?.({ code, reason, wasClean: true }));
  }
  serializeAttachment(v) { this._att = structuredClone(v); }
  deserializeAttachment() { return this._att === undefined ? null : structuredClone(this._att); }
}
class WebSocketPair { constructor() { const a = new FakeWS(), b = new FakeWS(); a.peer = b; b.peer = a; this[0] = a; this[1] = b; } }
globalThis.WebSocketPair = WebSocketPair;

// Node's Response refuses status 101; hand back a plain object, which is all the router passes through.
export const isUpgrade = (r) => r && r.status === 101 && r.webSocket;

class Entry {
  constructor(ns, name) { this.ns = ns; this.name = name; this.storage = new Storage(); this.sockets = new Set(); this.instance = null; this.creating = null; }
  get ctx() {
    return (this._ctx ??= {
      id: { name: this.name, toString: () => this.name },
      storage: this.storage,
      acceptWebSocket: (ws, tags = []) => { ws.entry = this; ws.tags = tags; this.sockets.add(ws); },
      getWebSockets: (tag) => [...this.sockets].filter((w) => w.readyState === 1 && (!tag || w.tags.includes(tag))),
      blockConcurrencyWhile: (fn) => fn(),
      waitUntil: (p) => this.ns._track(Promise.resolve(p)),
    });
  }
  async inst() {
    if (!this.instance) this.instance = new this.ns.DOClass(this.ctx, this.ns.env);
    return this.instance;
  }
  async message(ws, data) { return (await this.inst()).webSocketMessage?.(ws, data); }
  async closed(ws, code, reason) { this.sockets.delete(ws); return (await this.inst()).webSocketClose?.(ws, code, reason, true); }
}

export class FakeNamespace {
  constructor(DOClass, env = {}) { this.DOClass = DOClass; this.env = env; this.entries = new Map(); this.pending = new Set(); }
  idFromName(name) { return { name, toString: () => name }; }
  _entry(id) { const n = String(id); if (!this.entries.has(n)) this.entries.set(n, new Entry(this, n)); return this.entries.get(n); }
  get(id) {
    const e = this._entry(id);
    return { fetch: async (input, init) => (await e.inst()).fetch(input instanceof Request ? input : new Request(input, init)) };
  }
  _track(p) { const q = p.catch(() => {}).finally(() => this.pending.delete(q)); this.pending.add(q); return q; }
  /** Resolves when every in-flight socket handler has finished. */
  async idle() { while (this.pending.size) await Promise.all([...this.pending]); }
  async fireAlarm(id) {
    const e = this._entry(id);
    e.storage.alarm = null;
    await (await e.inst()).alarm?.({ retryCount: 0, isRetry: false });
  }
  /** Drops the JS instance (as workerd does when idle); SQLite, KV, the alarm and the sockets stay. */
  async hibernate(id) {
    const e = this._entry(id);
    await this.idle();
    await e.instance?.sleep?.(); // workerd has no eviction hook: a runtime may expose sleep() to get onSleep
    e.instance = null;
  }
  storage(id) { return this._entry(id).storage; }
  sockets(id) { return [...this._entry(id).sockets]; }
  alarm(id) { return this._entry(id).storage.alarm; }
}

/** A WebSocket class for the client library: connects to `fetch` (e.g. app.fetch) instead of the network. */
export function fakeWebSocketClass(fetchFn) {
  return class FakeClientWebSocket {
    constructor(url) {
      this.url = url;
      this.readyState = 0;
      const u = new URL(url);
      u.protocol = u.protocol === "wss:" ? "https:" : "http:";
      Promise.resolve(fetchFn(new Request(u, { headers: { Upgrade: "websocket" } }))).then((res) => {
        if (!isUpgrade(res)) { this.readyState = 3; return this.onclose?.({ code: 1006 }); }
        const ws = (this.ws = res.webSocket);
        this.readyState = 1;
        ws.onclose = (e) => { this.readyState = 3; this.onclose?.(e); };
        ws.onmessage = (e) => this.onmessage?.(e);
        this.onopen?.({});
      });
    }
    send(d) { this.ws.send(d); }
    close(c, r) { if (this.ws) this.ws.close(c, r); else { this.readyState = 3; this.onclose?.({ code: c ?? 1000 }); } }
  };
}
