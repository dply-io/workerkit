// @workerkit/actors: stateful actors on Durable Objects. One DO class (`Actor`) hosts every actor.
// See ../README.md for the contract. Plain ESM, no dependencies.

export class UserError extends Error {
  constructor(message, { code = "user_error", metadata } = {}) {
    super(message);
    this.name = "UserError";
    this.code = code;
    this.metadata = metadata;
    this.__wkUser = true;
  }
}

// The client's handle and connection own these names (and Object.prototype's), so an action named like
// one would be unreachable through createClient: refuse it when the actor is defined.
const RESERVED = ["name", "key", "action", "send", "connect", "on", "onOpen", "onClose", "close", "then"];
export const actor = (def) => {
  for (const a of Object.keys(def?.actions ?? {})) {
    if (RESERVED.includes(a) || a in Object.prototype) throw new Error(`action name "${a}" is reserved by the client; pick another`);
  }
  return { __wkActor: true, def };
};

const enc = new TextEncoder();
const clone = (v) => (v === undefined ? v : typeof structuredClone === "function" ? structuredClone(v) : JSON.parse(JSON.stringify(v)));
const json = (o, status = 200) => Response.json(o, { status });
const encKey = (k) => encodeURIComponent(JSON.stringify(k));
const bad = (status, code, message) => json({ ok: false, error: { code, message } }, status);
const STATUS = { user_error: 400, internal_error: 500, actor_not_found: 404, action_not_found: 404, timeout: 408, forbidden: 403, unauthorized: 401 };

function errBody(e, log) {
  if (e && (e instanceof UserError || e.__wkUser)) return { code: e.code, message: e.message, ...(e.metadata !== undefined && { metadata: e.metadata }) };
  log?.error("action failed", e);
  return { code: "internal_error", message: "Internal error" };
}
const errStatus = (code) => STATUS[code] ?? 400;

function upgrade(client) {
  try { return new Response(null, { status: 101, webSocket: client }); } catch { return { status: 101, webSocket: client, headers: new Headers() }; }
}

// ---- cron (5 fields, UTC): minute hour day-of-month month day-of-week
function parseField(src, min, max) {
  const set = new Set();
  for (const part of src.split(",")) {
    const [range, stepS] = part.split("/");
    const step = stepS === undefined ? 1 : Number(stepS);
    let lo, hi;
    if (range === "*") [lo, hi] = [min, max];
    else if (range.includes("-")) [lo, hi] = range.split("-").map(Number);
    else { lo = Number(range); hi = stepS === undefined ? lo : max; }
    if (![lo, hi, step].every(Number.isInteger) || step < 1 || lo < min || hi > max || lo > hi) throw new Error(`bad cron field "${src}"`);
    for (let i = lo; i <= hi; i += step) set.add(i);
  }
  return set;
}
export function parseCron(expr) {
  const f = String(expr).trim().split(/\s+/);
  if (f.length !== 5) throw new Error(`cron needs 5 fields: "${expr}"`);
  const dow = parseField(f[4], 0, 7);
  if (dow.has(7)) dow.add(0);
  return { min: parseField(f[0], 0, 59), hour: parseField(f[1], 0, 23), dom: parseField(f[2], 1, 31), mon: parseField(f[3], 1, 12), dow, domAny: f[2] === "*", dowAny: f[4] === "*" };
}
/** The first matching minute strictly after `from` (ms), UTC. */
export function nextCron(expr, from = Date.now()) {
  const c = typeof expr === "string" ? parseCron(expr) : expr;
  const d = new Date(Math.floor(from / 60000) * 60000 + 60000);
  const dayOk = (x) => {
    const dm = c.dom.has(x.getUTCDate()), dw = c.dow.has(x.getUTCDay());
    return c.domAny || c.dowAny ? dm && dw : dm || dw;
  };
  for (let guard = 0; guard < 366 * 8 * 24 * 60; guard++) {
    if (!c.mon.has(d.getUTCMonth() + 1) || !dayOk(d)) { d.setUTCHours(0, 0, 0, 0); d.setUTCDate(d.getUTCDate() + 1); continue; }
    if (!c.hour.has(d.getUTCHours())) { d.setUTCMinutes(0, 0, 0); d.setUTCHours(d.getUTCHours() + 1); continue; }
    if (!c.min.has(d.getUTCMinutes())) { d.setUTCMinutes(d.getUTCMinutes() + 1); continue; }
    return d.getTime();
  }
  throw new Error(`cron never matches: ${expr}`);
}

// ---- inspector helpers
function safeEqual(a, b) { // constant time over the longer length
  const x = enc.encode(a), y = enc.encode(b);
  let d = x.length ^ y.length;
  for (let i = 0; i < Math.max(x.length, y.length); i++) d |= (x[i] ?? 0) ^ (y[i] ?? 0);
  return d === 0;
}
// Scans SQL the way SQLite does (strings, quoted identifiers, comments) and returns the code outside them.
function sqlCode(sql) {
  let out = "", i = 0;
  const close = { "'": "'", '"': '"', "`": "`", "[": "]" };
  while (i < sql.length) {
    const ch = sql[i];
    if (close[ch]) {
      const end = close[ch];
      for (i++; i < sql.length; i++) {
        if (sql[i] === end) { if (end !== "]" && sql[i + 1] === end) { i++; continue; } break; }
      }
      if (i >= sql.length) return null; // unterminated
      out += " "; i++;
    } else if (ch === "-" && sql[i + 1] === "-") {
      while (i < sql.length && sql[i] !== "\n") i++;
      out += " ";
    } else if (ch === "/" && sql[i + 1] === "*") {
      const e = sql.indexOf("*/", i + 2);
      if (e < 0) return null;
      out += " "; i = e + 2;
    } else { out += ch; i++; }
  }
  return out;
}

// Returns { error } or { sql: the statement to run }. A SELECT/WITH is run as a subquery, which SQLite
// only accepts for a read; the one PRAGMA allowed is matched whole.
export function readOnlySql(sql) {
  sql = String(sql ?? "");
  const code = sqlCode(sql);
  if (code === null) return { error: "unterminated string or comment" };
  const c = code.trim().replace(/;\s*$/, "");
  if (c.includes(";")) return { error: "one statement only" };
  if (/_wk_/i.test(sql)) return { error: "_wk_ tables are not readable here" };
  if (/^pragma\s+table_info\s*\(\s*\w+\s*\)$/i.test(c)) return { sql: c };
  if (!/^(select|with)\b/i.test(c)) return { error: "only SELECT, WITH and PRAGMA table_info are allowed" };
  if (/\b(insert|update|delete|replace|drop|alter|create|attach|detach|vacuum|reindex|pragma)\b/i.test(c)) return { error: "read-only" };
  const body = sql.trimEnd().replace(/;\s*$/, "");
  return { sql: `SELECT * FROM (\n${body}\n) LIMIT 1000` };
}

const INDEX = "_index";
const indexActor = actor({
  onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS idx (name TEXT, key TEXT, created INTEGER, PRIMARY KEY (name, key))"),
  actions: {
    __record: (c, name, key) => void c.sql.exec("INSERT OR IGNORE INTO idx VALUES (?, ?, ?)", name, JSON.stringify(key), Date.now()),
    __remove: (c, name, key) => void c.sql.exec("DELETE FROM idx WHERE name = ? AND key = ?", name, JSON.stringify(key)),
    __list: (c) => c.sql.exec("SELECT name, key, created FROM idx ORDER BY created, name, key").toArray().map((r) => ({ name: r.name, key: JSON.parse(r.key), created: r.created })),
  },
});

export function setup({ use, binding = "ACTORS", fetch: userFetch } = {}) {
  use = use ?? {};
  const lookup = (name) => (name === INDEX ? indexActor.def : Object.hasOwn(use, name) ? use[name].def : undefined);
  const stubFor = (env, name, key) => {
    const ns = env[binding];
    return ns.get(ns.idFromName(name + "\u0000" + JSON.stringify(key)));
  };
  const call = (env, name, key, action, args) =>
    stubFor(env, name, key).fetch(new Request(`http://actor/action/${action}`, {
      method: "POST",
      headers: { "x-wk-actor": name, "x-wk-key": encKey(key), "x-wk-internal": "1" },
      body: JSON.stringify({ args }),
    }));

  class Actor {
    constructor(ctx, env) {
      this.ctx = ctx; this.env = env; this.sql = ctx.storage.sql;
      this.booting = null; this.c = null; this.def = null;
      this.waiters = new Map(); this.connCache = new WeakMap();
      this.stateJson = null; this.s = undefined; this.vars = undefined;
    }

    meta(k) { return this.sql.exec("SELECT v FROM _wk_meta WHERE k = ?", k).toArray()[0]?.v; }
    setMeta(k, v) { this.sql.exec("INSERT INTO _wk_meta (k, v) VALUES (?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v", k, v); }
    schema() {
      this.sql.exec(`CREATE TABLE IF NOT EXISTS _wk_meta (k TEXT PRIMARY KEY, v TEXT);
        CREATE TABLE IF NOT EXISTS _wk_timers (id INTEGER PRIMARY KEY AUTOINCREMENT, at INTEGER NOT NULL, action TEXT NOT NULL, args TEXT NOT NULL DEFAULT '[]', kind TEXT NOT NULL DEFAULT 'once', every INTEGER, cron TEXT, ckey TEXT UNIQUE);
        CREATE TABLE IF NOT EXISTS _wk_queue (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, body TEXT, at INTEGER NOT NULL)`);
    }

    // ---- boot: identity, state, vars, migrate, create, wake
    boot(ident) {
      if (this.c) return Promise.resolve(this.c);
      return (this.booting ??= this.#boot(ident).catch((e) => { this.booting = null; throw e; }));
    }
    async #boot(ident) {
      this.schema();
      let name = this.meta("name"), key = this.meta("key");
      if (name === undefined) {
        if (!ident) throw new Error("actor identity unknown");
        ({ name, key } = ident);
        this.setMeta("name", name); this.setMeta("key", JSON.stringify(key));
      } else key = JSON.parse(key);
      const def = lookup(name);
      if (!def) throw new Error(`unknown actor "${name}"`);
      this.def = def;
      const c = this.makeContext(name, key);
      const created = this.meta("created") !== undefined;
      if (created) this.s = JSON.parse(this.meta("state") ?? "null");
      else this.s = def.createState ? await def.createState(c, ident?.input) : clone(def.state ?? {});
      this.vars = def.createVars ? await def.createVars(c) : clone(def.vars ?? {});
      this.c = c;
      this.flush();
      await def.onMigrate?.(c);
      if (!created) {
        await def.onCreate?.(c, ident?.input);
        this.setMeta("created", String(Date.now()));
        if (name !== INDEX) {
          try { await call(this.env, INDEX, [], "__record", [name, key]); } catch (e) { c.log.warn("index record failed", e); }
        }
      }
      await def.onWake?.(c);
      this.flush();
      this.reschedule();
      return c;
    }
    isCreated() { return this.meta("created") !== undefined; }
    flush() {
      const j = JSON.stringify(this.s ?? null);
      if (j !== this.stateJson) { this.setMeta("state", j); this.stateJson = j; }
    }
    /** Called by a host (and the fake's hibernate()) just before the instance is dropped. Best effort. */
    async sleep() { if (this.c) await this.def.onSleep?.(this.c); this.flush(); }

    makeContext(name, key) {
      const self = this, ctx = this.ctx;
      const pre = `[actor ${name}/${key.join("/")}]`;
      const log = { debug: (...a) => console.debug(pre, ...a), info: (...a) => console.info(pre, ...a), warn: (...a) => console.warn(pre, ...a), error: (...a) => console.error(pre, ...a), log: (...a) => console.log(pre, ...a) };
      const addTimer = (at, action, args, extra = {}) => {
        const id = self.sql.exec("INSERT INTO _wk_timers (at, action, args, kind, every, cron, ckey) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id", at, action, JSON.stringify(args), extra.kind ?? "once", extra.every ?? null, extra.cron ?? null, extra.ckey ?? null).one().id;
        self.reschedule();
        return id;
      };
      const upsertCron = (action, at, extra) => {
        self.sql.exec("DELETE FROM _wk_timers WHERE ckey = ?", "cron:" + action);
        return addTimer(at, action, extra.args ?? [], { ...extra, ckey: "cron:" + action });
      };
      return Object.defineProperty({
        name, key, log, sql: this.sql,
        get state() { return self.s; }, set state(v) { self.s = v; },
        get vars() { return self.vars; }, set vars(v) { self.vars = v; },
        db: { execute: (q, ...binds) => self.sql.exec(q, ...binds).toArray() },
        get conns() { return ctx.getWebSockets().map((w) => self.conn(w)); },
        waitUntil: (p) => ctx.waitUntil?.(p),
        schedule: {
          after: (ms, action, ...args) => addTimer(Date.now() + ms, action, args),
          at: (ts, action, ...args) => addTimer(ts instanceof Date ? ts.getTime() : ts, action, args),
          cancel: (id) => { self.sql.exec("DELETE FROM _wk_timers WHERE id = ?", id); self.reschedule(); },
        },
        // cron timers are keyed by action name: calling again (say from onWake) replaces, never duplicates
        cron: {
          every: (ms, action, ...args) => upsertCron(action, Date.now() + ms, { kind: "every", every: ms, args }),
          set: (expr, action, ...args) => upsertCron(action, nextCron(expr), { kind: "cron", cron: expr, args }),
          clear: (action) => { self.sql.exec("DELETE FROM _wk_timers WHERE ckey = ?", "cron:" + action); self.reschedule(); },
        },
        broadcast: (event, ...args) => {
          const frame = JSON.stringify({ t: "event", event, args });
          for (const ws of ctx.getWebSockets()) {
            try { if ((ws.deserializeAttachment()?.subs ?? []).includes(event)) ws.send(frame); } catch {}
          }
        },
        queue: {
          next: (qname, { count } = {}) => {
            const rows = self.sql.exec("SELECT id, name, body, at FROM _wk_queue WHERE name = ? ORDER BY id LIMIT ?", qname, count ?? 1).toArray();
            for (const r of rows) self.sql.exec("DELETE FROM _wk_queue WHERE id = ?", r.id);
            const msgs = rows.map((r) => ({ id: r.id, name: r.name, body: JSON.parse(r.body ?? "null"), createdAt: r.at, complete: (value) => self.waiters.get(r.id)?.(value) }));
            return count === undefined ? msgs[0] : msgs;
          },
        },
        destroy: () => self.destroy(),
      }, "env", { value: this.env, enumerable: false }); // secrets never serialize with c
    }

    async destroy() {
      const c = this.c;
      if (!c) return;
      await this.def.onDestroy?.(c);
      if (c.name !== INDEX) {
        try { await call(this.env, INDEX, [], "__remove", [c.name, c.key]); } catch (e) { c.log.warn("index remove failed", e); }
      }
      for (const ws of this.ctx.getWebSockets()) { try { ws.close(1000, "actor destroyed"); } catch {} }
      await this.ctx.storage.deleteAll();
      await this.ctx.storage.deleteAlarm();
      this.c = this.booting = null; this.stateJson = null; this.destroyed = true;
    }

    reschedule() {
      const r = this.sql.exec("SELECT MIN(at) AS at FROM _wk_timers").one().at;
      if (r === null) this.ctx.storage.deleteAlarm(); else this.ctx.storage.setAlarm(r);
    }

    // ---- actions
    async runAction(c, name, args, { conn, internal } = {}) {
      if (name.startsWith("__") && !internal) throw new UserError("forbidden", { code: "forbidden" });
      const fn = Object.hasOwn(this.def.actions ?? {}, name) ? this.def.actions[name] : undefined; // never Object.prototype's
      if (typeof fn !== "function") throw new UserError(`unknown action "${name}"`, { code: "action_not_found" });
      const cc = conn ? Object.create(c, { conn: { value: conn } }) : c;
      try { return await fn(cc, ...args); } finally { if (this.c) this.flush(); }
    }

    conn(ws) {
      let o = this.connCache.get(ws);
      if (o) return o;
      const att = ws.deserializeAttachment() ?? { connId: "?", params: null, state: undefined, subs: [] };
      let last = JSON.stringify(att);
      o = {
        id: att.connId, params: att.params,
        get state() { return att.state; }, set state(v) { att.state = v; },
        get subs() { return att.subs; },
        send: (event, ...args) => ws.send(JSON.stringify({ t: "event", event, args })),
        close: (code, reason) => ws.close(code ?? 1000, reason),
        _att: att, ws,
        _save() { const j = JSON.stringify(att); if (j !== last) { ws.serializeAttachment(att); last = j; } },
      };
      this.connCache.set(ws, o);
      return o;
    }

    // ---- DO entry points
    async fetch(request) {
      const url = new URL(request.url);
      const [op, ...rest] = url.pathname.slice(1).split("/");
      const name = request.headers.get("x-wk-actor");
      const key = JSON.parse(decodeURIComponent(request.headers.get("x-wk-key") ?? "[]"));
      this.schema();
      try {
        if (op === "inspect") return await this.inspect(rest[0], request);
        if (op === "action") return await this.opAction(request, name, key, rest[0]);
        if (op === "connect") return await this.opConnect(request, url, name, key);
        if (op === "queue") return await this.opQueue(request, name, key, decodeURIComponent(rest[0] ?? ""));
        if (op === "request") return await this.opRequest(request, url, name, key, rest.join("/"));
        return bad(404, "not_found", "not found");
      } catch (e) {
        const b = errBody(e, this.c?.log ?? console);
        return json({ ok: false, error: b }, errStatus(b.code));
      }
    }

    async opAction(request, name, key, action) {
      const b = await request.json().catch(() => ({}));
      if (b.create === false && !this.isCreated()) return bad(404, "actor_not_found", "actor not found");
      const c = await this.boot({ name, key, input: b.input });
      try {
        const value = await this.runAction(c, decodeURIComponent(action), b.args ?? [], { internal: request.headers.get("x-wk-internal") === "1" });
        return json({ ok: true, value: value === undefined ? null : value });
      } catch (e) {
        const body = errBody(e, c.log);
        return json({ ok: false, error: body }, errStatus(body.code));
      }
    }

    async opRequest(request, url, name, key, rest) {
      const c = await this.boot({ name, key });
      if (!this.def.onRequest) return bad(404, "not_found", "this actor has no onRequest");
      const body = request.method === "GET" || request.method === "HEAD" ? undefined : await request.arrayBuffer();
      const r = new Request(`http://actor/${rest}${url.search}`, { method: request.method, headers: request.headers, body });
      try { return await this.def.onRequest(c, r); } finally { this.flush(); }
    }

    async opQueue(request, name, key, qname) {
      const b = await request.json().catch(() => ({}));
      if (b.create === false && !this.isCreated()) return bad(404, "actor_not_found", "actor not found");
      const c = await this.boot({ name, key });
      const id = this.sql.exec("INSERT INTO _wk_queue (name, body, at) VALUES (?, ?, ?) RETURNING id", qname, JSON.stringify(b.body ?? null), Date.now()).one().id;
      let waiting = null;
      if (b.wait) {
        waiting = new Promise((resolve) => {
          const t = setTimeout(() => { this.waiters.delete(id); resolve({ ok: false, error: { code: "timeout", message: "timed out waiting for the message to be consumed" } }); }, b.wait);
          this.waiters.set(id, (value) => { clearTimeout(t); this.waiters.delete(id); resolve({ ok: true, value: value === undefined ? null : value }); });
        });
      }
      try { await this.def.onQueue?.(c, qname); } catch (e) { const body = errBody(e, c.log); this.waiters.delete(id); return json({ ok: false, error: body }, errStatus(body.code)); } finally { this.flush(); }
      if (!waiting) return json({ ok: true, value: null });
      const r = await waiting;
      return json(r, r.ok ? 200 : errStatus(r.error.code));
    }

    async opConnect(request, url, name, key) {
      if (request.headers.get("Upgrade") !== "websocket") return bad(426, "upgrade_required", "expected a WebSocket upgrade");
      const c = await this.boot({ name, key });
      let params = null;
      try { params = JSON.parse(url.searchParams.get("params") ?? "null"); } catch { return bad(400, "bad_params", "params must be JSON"); }
      try { await this.def.onBeforeConnect?.(c, params); } catch (e) { const b = errBody(e, c.log); return json({ ok: false, error: b }, b.code === "internal_error" ? 500 : 403); }
      const connId = crypto.randomUUID();
      const state = this.def.createConnState ? await this.def.createConnState(c, params) : clone(this.def.connState);
      const pair = new WebSocketPair();
      const [client, server] = [pair[0], pair[1]];
      this.ctx.acceptWebSocket(server);
      server.serializeAttachment({ connId, params, state, subs: [] });
      server.send(JSON.stringify({ t: "init", connId }));
      const conn = this.conn(server);
      try { await this.def.onConnect?.(c, conn); } finally { conn._save(); this.flush(); }
      return upgrade(client);
    }

    async webSocketMessage(ws, message) {
      const c = await this.boot();
      const conn = this.conn(ws);
      let m;
      try { m = JSON.parse(typeof message === "string" ? message : new TextDecoder().decode(message)); } catch { return; }
      if (m.t === "sub") { if (!conn.subs.includes(m.event)) conn.subs.push(m.event); }
      else if (m.t === "unsub") { const i = conn.subs.indexOf(m.event); if (i >= 0) conn.subs.splice(i, 1); }
      else if (m.t === "action") {
        let frame;
        try { frame = { t: "result", id: m.id, ok: true, value: (await this.runAction(c, String(m.name), m.args ?? [], { conn })) ?? null }; }
        catch (e) { frame = { t: "result", id: m.id, ok: false, error: errBody(e, c.log) }; }
        try { ws.send(JSON.stringify(frame)); } catch {}
      }
      conn._save();
      this.flush();
    }
    async webSocketClose(ws, code, reason) {
      const c = await this.boot();
      try { await this.def.onDisconnect?.(c, this.conn(ws)); } finally { this.flush(); }
      try { ws.close(code === 1005 || code === 1006 ? 1000 : code, reason); } catch {}
    }
    async webSocketError(ws) { return this.webSocketClose(ws, 1011, "error"); }

    async alarm() {
      const c = await this.boot();
      const due = this.sql.exec("SELECT * FROM _wk_timers WHERE at <= ? ORDER BY at, id", Date.now()).toArray();
      for (const t of due) {
        if (t.kind === "once") this.sql.exec("DELETE FROM _wk_timers WHERE id = ?", t.id);
        else {
          const at = t.kind === "every" ? Date.now() + t.every : nextCron(t.cron);
          this.sql.exec("UPDATE _wk_timers SET at = ? WHERE id = ?", at, t.id);
        }
        try { await this.runAction(c, t.action, JSON.parse(t.args), { internal: true }); } catch (e) { c.log.error(`timer ${t.action} failed`, e); }
        if (!this.c) return; // destroyed by the action
      }
      this.reschedule();
    }

    // ---- inspector (reads storage directly: inspecting never wakes the actor's hooks)
    async inspect(what, request) {
      if (what === "query") return this.inspectQuery(request);
      if (!this.isCreated()) return bad(404, "actor_not_found", "actor not found");
      const q = (s, ...b) => this.sql.exec(s, ...b).toArray();
      if (what === "state") {
        const live = this.ctx.getWebSockets().map((ws) => { const a = ws.deserializeAttachment() ?? {}; return { id: a.connId, params: a.params, subs: a.subs ?? [] }; });
        const queues = Object.fromEntries(q("SELECT name, COUNT(*) AS n FROM _wk_queue GROUP BY name").map((r) => [r.name, r.n]));
        const timers = q("SELECT id, at, action, args, kind, every, cron FROM _wk_timers ORDER BY at, id").map((t) => ({ ...t, args: JSON.parse(t.args) }));
        return json({ state: JSON.parse(this.meta("state") ?? "null"), connections: live, timers, queues });
      }
      if (what === "workflow") { // _wk_ tables are refused by query, so the workflow actor's run is read here
        if (!q("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = '_wk_wf_run'").length) return json({ workflow: null });
        const r = q("SELECT status, history FROM _wk_wf_run WHERE id = 1")[0];
        return json({ workflow: r ? { status: r.status, history: JSON.parse(r.history) } : null });
      }
      if (what === "tables") {
        return json({ tables: q("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE '\\_wk\\_%' ESCAPE '\\' AND name NOT LIKE 'sqlite\\_%' ESCAPE '\\' AND name NOT LIKE '\\_cf\\_%' ESCAPE '\\' ORDER BY name").map((r) => r.name) });
      }
      return bad(404, "not_found", "not found");
    }
    async inspectQuery(request) {
      const { sql } = await request.json().catch(() => ({}));
      const q = readOnlySql(sql);
      if (q.error) return bad(400, "refused", q.error);
      if (!this.isCreated()) return bad(404, "actor_not_found", "actor not found");
      return json({ rows: this.sql.exec(q.sql).toArray().slice(0, 1000) });
    }
  }

  // ---- router
  async function inspector(request, env, parts) {
    const token = env.ACTORS_INSPECT_TOKEN;
    const auth = request.headers.get("authorization") ?? "";
    if (!token || !safeEqual(auth.startsWith("Bearer ") ? auth.slice(7) : "\u0000none", String(token))) return bad(401, "unauthorized", "unauthorized");
    if (parts[0] === "actors" && parts.length === 1) {
      const r = await (await call(env, INDEX, [], "__list", [])).json();
      return json({ actors: r.value ?? [] });
    }
    const [name, rawKey, what, extra] = parts;
    const key = parseKey(rawKey);
    if (!name || !key || !lookup(name) || name === INDEX) return bad(404, "not_found", "not found");
    const op = what === "db" ? (extra === "tables" ? "tables" : extra === "query" ? "query" : null) : what;
    if (!op || !["state", "workflow", "tables", "query"].includes(op)) return bad(404, "not_found", "not found");
    if ((op === "query") !== (request.method === "POST")) return bad(405, "method_not_allowed", "method not allowed");
    return stubFor(env, name, key).fetch(new Request(`http://actor/inspect/${op}`, { method: request.method, headers: { "x-wk-actor": name, "x-wk-key": encKey(key) }, body: op === "query" ? await request.text() : undefined }));
  }
  function parseKey(raw) {
    try {
      const k = JSON.parse(decodeURIComponent(raw));
      return Array.isArray(k) && k.every((x) => typeof x === "string") ? k : null;
    } catch { return null; }
  }

  const app = {
    Actor,
    use,
    async fetch(request, env, ctx) {
      const url = new URL(request.url);
      const parts = url.pathname.split("/").filter(Boolean);
      if (parts[0] !== "actors") return userFetch ? userFetch(request, env, ctx) : new Response("not found\n", { status: 404 });
      if (!env[binding]) return bad(500, "no_binding", `no Durable Object binding named ${binding}`);
      if (parts[1] === "_inspect") return inspector(request, env, parts.slice(2));
      const [, name, rawKey, op, ...rest] = parts;
      if (!Object.hasOwn(use, name)) return bad(404, "not_found", `no actor "${name}"`);
      const key = parseKey(rawKey ?? "");
      if (!key) return bad(400, "bad_key", "key must be a JSON array of strings, URL encoded");
      const stub = stubFor(env, name, key);
      const head = { "x-wk-actor": name, "x-wk-key": encKey(key) };
      const to = (path, init, fwd) => {
        const h = fwd ? Object.fromEntries(request.headers) : {};
        delete h["content-length"];
        return stub.fetch(new Request(`http://actor/${path}${url.search}`, { ...init, headers: { ...h, ...head, "x-wk-internal": "0" } }));
      };
      if (op === "action" && rest.length === 1 && request.method === "POST") {
        if (decodeURIComponent(rest[0]).startsWith("__")) return bad(403, "forbidden", "forbidden");
        return to(`action/${rest[0]}`, { method: "POST", body: await request.text() });
      }
      if (op === "queue" && rest.length === 1 && request.method === "POST") return to(`queue/${rest[0]}`, { method: "POST", body: await request.text() });
      if (op === "connect") {
        return stub.fetch(new Request(`http://actor/connect${url.search}`, { headers: { Upgrade: request.headers.get("Upgrade") ?? "", ...head, "x-wk-internal": "0" } }));
      }
      if (op === "request") {
        const body = request.method === "GET" || request.method === "HEAD" ? undefined : await request.arrayBuffer();
        return to(`request/${rest.join("/")}`, { method: request.method, body }, true);
      }
      return bad(404, "not_found", "not found");
    },
  };
  return app;
}
