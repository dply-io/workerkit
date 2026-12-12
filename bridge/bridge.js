// workerkit bridge: exposes this Worker's own bindings over a small HTTP API, for clients that
// cannot run in workerd (PHP, Laravel, scripts). One file, no imports.
//
//   BRIDGE_TOKEN     secret. Every call needs "Authorization: Bearer <token>". Unset or shorter than
//                    16 characters: the bridge refuses everything (503).
//   BRIDGE_BINDINGS  var. Comma list of binding names to expose, e.g. "NOTES,FILES,DB,cache:pages".
//                    Empty: nothing is exposed. Only objects (KV, R2, D1, queue, service ...) can be
//                    listed; a string (variable or secret) is refused even when named.
//   BRIDGE_RPC       var. Comma list of exact "BINDING.method" pairs that RPC may call, e.g. "BACK.add,COUNTER.hit".
//                    Empty: no RPC at all (403). fetch forwarding to an exposed service/DO is not affected.
//   BRIDGE_SECRETS   var. Comma list of Secrets Store binding names whose get() may be read (also needs BRIDGE_BINDINGS).
//   BRIDGE_D1_EXEC   var. "1" allows D1 exec, DDL and multi-statement SQL. Otherwise only single INSERT/UPDATE/DELETE/SELECT/WITH
//                    statements (bound params) run.
//   BRIDGE_READ_TOKEN secret, optional (16+). A second token that may only call the read routes: kv get/list, r2 get/head/list,
//                    cache get and GET /v1.
//   BRIDGE_DISPATCH  var. Comma list of dispatch namespace binding names PHP may call a customer worker through (also needs BRIDGE_BINDINGS).
//                    Anything it reaches is arbitrary customer code: never set it on a public demo.
//   BRIDGE_LOADERS   var. Comma list of Worker Loader binding names PHP may run code through (also needs BRIDGE_BINDINGS). The code is
//                    untrusted: it gets no env from the bridge, no network (globalOutbound: null), at most 1 MiB of source in 16 modules
//                    and 1 MiB of answer. Only PHP-supplied source runs in it; none of the bridge's bindings are reachable.
//   PHP_URL          var, optional. Where toPhp() posts queue batches, cron ticks and tail events (see below).
//   BRIDGE_MAX_BODY  var, optional. Largest R2 upload in bytes (default 100 MiB).
//
// API: /v1/<kind>/<BINDING>/<op>?..., see docs/workers/sdk-php-bindings.md. Keys, paths and names
// travel in the query string (never as path segments, so "../" cannot be collapsed by a client).
// JSON answers are {ok:true,value} or {ok:false,error:{code,message}}; raw answers (KV/R2/cache get,
// service/DO/browser fetch) carry the bytes as the body.

const enc = new TextEncoder();
const LIM = { json: 1 << 20, kv: 25 << 20, proxy: 10 << 20, r2: 100 << 20, batch: 100 };

class Fail extends Error {
  constructor(status, code, message) { super(message); this.status = status; this.code = code; }
}
const fail = (status, code, message, headers) =>
  new Response(JSON.stringify({ ok: false, error: { code, message } }), { status, headers: { "content-type": "application/json", "cache-control": "no-store", "x-bridge-error": "1", ...headers } });
const ok = (value) => new Response(JSON.stringify({ ok: true, value: value ?? null }), { headers: { "content-type": "application/json", "cache-control": "no-store" } });
const bad = (m) => new Fail(400, "bad_request", m);

// Constant-time: compare SHA-256 digests (fixed length), so neither the token's length nor a
// matching prefix shows in the timing.
async function sameToken(given, want) {
  const [a, b] = await Promise.all([given, want].map(async (s) => new Uint8Array(await crypto.subtle.digest("SHA-256", enc.encode(s)))));
  let d = 0;
  for (let i = 0; i < 32; i++) d |= a[i] ^ b[i];
  return d === 0;
}

async function readBytes(req, max) {
  const cl = req.headers.get("content-length");
  if (cl !== null && Number(cl) > max) throw new Fail(413, "too_large", `body over ${max} bytes`);
  const chunks = [];
  let n = 0;
  if (req.body) for await (const c of req.body) { n += c.length; if (n > max) throw new Fail(413, "too_large", `body over ${max} bytes`); chunks.push(c); }
  const out = new Uint8Array(n);
  let o = 0;
  for (const c of chunks) { out.set(c, o); o += c.length; }
  return out;
}
const readJson = async (req, max = LIM.json) => {
  const b = await readBytes(req, max);
  if (!b.length) return {};
  try { const v = JSON.parse(new TextDecoder().decode(b)); if (v === null || typeof v !== "object") throw 0; return v; } catch { throw bad("body must be a JSON object"); }
};

const need = (q, name) => { const v = q.get(name); if (v === null || v === "") throw bad(`missing ?${name}=`); return v; };
const key = (q, max) => { const k = need(q, "key"); if (enc.encode(k).length > max) throw bad(`key over ${max} bytes`); return k; };
const int = (q, name, lo, hi, dflt) => {
  const v = q.get(name);
  if (v === null || v === "") return dflt;
  const n = Number(v);
  if (!Number.isInteger(n) || n < lo || n > hi) throw bad(`?${name}= must be an integer from ${lo} to ${hi}`);
  return n;
};
const metaHeader = (req) => {
  const h = req.headers.get("x-meta");
  if (h === null) return undefined;
  if (h.length > 2048) throw bad("x-meta too large");
  try { return JSON.parse(h); } catch { throw bad("x-meta must be JSON"); }
};
const withMeta = (m) => (m === undefined || m === null ? {} : { "x-meta": JSON.stringify(m) });
const strs = (v, what, max) => {
  if (v === undefined) return undefined;
  if (!Array.isArray(v) || v.length > max || v.some((x) => typeof x !== "string")) throw bad(`${what} must be a list of at most ${max} strings`);
  return v;
};

// ---- forwarding (service, durable object, browser): the inner request goes to the binding only.
const FWD_METHODS = new Set(["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"]);
const FWD_PLAIN = new Set(["content-type", "accept", "accept-language", "if-none-match", "if-match"]);
const FWD_NEVER = new Set(["host", "upgrade", "connection", "content-length", "transfer-encoding", "authorization", "cookie"]);
async function forward(req, q, target) {
  const path = q.get("path") ?? "/";
  // the host is fixed and checked, so nothing here can name another server
  if (!path.startsWith("/") || path.startsWith("//") || /[\\\u0000-\u001f]/.test(path)) throw bad("?path= must start with a single /");
  const url = new URL(path, "http://bridge.internal");
  if (url.host !== "bridge.internal") throw bad("bad ?path=");
  const method = (q.get("method") ?? req.method).toUpperCase();
  if (!FWD_METHODS.has(method)) throw bad("bad ?method=");
  const headers = new Headers();
  for (const [k, v] of req.headers) {
    if (FWD_PLAIN.has(k)) headers.set(k, v);
    else if (k.startsWith("x-fwd-") && !FWD_NEVER.has(k.slice(6))) headers.set(k.slice(6), v);
  }
  const body = method === "GET" || method === "HEAD" ? undefined : await readBytes(req, LIM.proxy);
  const res = await target.fetch(new Request(url, { method, headers, body, redirect: "manual" }));
  const out = new Headers(res.headers);
  out.set("cache-control", "no-store");
  out.delete("x-bridge-error"); // only the bridge itself may mark an answer as its own error
  return new Response(res.body, { status: res.status, headers: out });
}

// Count the bytes that actually flow, whatever Content-Length said: past `max` the stream errors and
// `state.over` tells the caller to answer 413. `length` is the declared length, for workerd's R2.
function limitStream(body, max, length) {
  const state = { over: false, n: 0 };
  const stream = body.pipeThrough(new TransformStream({
    transform(chunk, c) {
      state.n += chunk.byteLength;
      if (state.n > max) { state.over = true; c.error(new Fail(413, "too_large", `body over ${max} bytes`)); return; }
      c.enqueue(chunk);
    },
  }));
  // workerd wants a stream of known length for R2: FixedLengthStream gives it one (and refuses a body that
  // differs from the declared length). Node (the tests) has no such class.
  if (typeof FixedLengthStream === "function") {
    const fls = new FixedLengthStream(length);
    stream.pipeTo(fls.writable).catch(() => {});
    return { stream: fls.readable, state };
  }
  return { stream, state };
}
const list = (v) => String(v ?? "").split(",").map((x) => x.trim()).filter(Boolean);

const RPC_NAME = /^[A-Za-z][A-Za-z0-9_]{0,63}$/;
const rpcName = (q) => {
  const m = need(q, "method");
  if (!RPC_NAME.test(m) || m in Object.prototype || ["then", "fetch", "connect", "dup", "constructor"].includes(m)) throw bad("bad ?method=");
  return m;
};
// deny by default: only exact BINDING.method pairs in BRIDGE_RPC
const rpc = async (ctx, req, q, target) => {
  const method = rpcName(q);
  if (!list(ctx.env.BRIDGE_RPC).includes(`${ctx.name}.${method}`)) throw new Fail(403, "rpc_denied", `${ctx.name}.${method} is not in BRIDGE_RPC`);
  const body = await readJson(req);
  const args = body.args ?? [];
  if (!Array.isArray(args)) throw bad("args must be a list");
  return ok(await target[method](...args));
};

// ---- kinds: how to tell a binding is the right kind, and its operations ("METHOD op": handler)
// A service or Durable Object stub is an RPC proxy: every property on it looks like a function, so
// without this guard it would pass as a KV, R2 ... binding. Real bindings have no such property.
const isStub = (b) => typeof b?.__bridge_probe__ === "function";
const has = (...fns) => (b) => !isStub(b) && fns.every((f) => typeof b?.[f] === "function");
const kinds = {
  kv: {
    is: has("get", "put", "list", "delete", "getWithMetadata"),
    ops: {
      async "GET get"(b, req, q) {
        const r = await b.getWithMetadata(key(q, 512), "arrayBuffer");
        if (r.value === null) throw new Fail(404, "not_found", "no such key");
        return new Response(r.value, { headers: { "content-type": "application/octet-stream", ...withMeta(r.metadata) } });
      },
      async "POST put"(b, req, q) {
        const k = key(q, 512);
        const opts = { metadata: metaHeader(req) };
        if (q.has("ttl")) opts.expirationTtl = int(q, "ttl", 60, 31536000 * 10);
        if (q.has("expiration")) opts.expiration = int(q, "expiration", 1, 2 ** 40);
        await b.put(k, await readBytes(req, LIM.kv), opts);
        return ok(true);
      },
      async "POST delete"(b, req, q) { await b.delete(key(q, 512)); return ok(true); },
      async "GET list"(b, req, q) {
        return ok(await b.list({ prefix: q.get("prefix") ?? undefined, limit: int(q, "limit", 1, 1000, 100), cursor: q.get("cursor") ?? undefined }));
      },
    },
  },
  r2: {
    is: has("head", "get", "put", "delete", "list", "createMultipartUpload"),
    ops: {
      async "GET get"(b, req, q) {
        const o = await b.get(key(q, 1024));
        if (o === null) throw new Fail(404, "not_found", "no such object");
        return new Response(o.body, { headers: { ...r2Headers(o), "cache-control": "no-store" } });
      },
      async "GET head"(b, req, q) {
        const o = await b.head(key(q, 1024));
        if (o === null) throw new Fail(404, "not_found", "no such object");
        return ok(r2Info(o));
      },
      async "POST put"(b, req, q) {
        const k = key(q, 1024);
        const cl = req.headers.get("content-length");
        // R2 wants a known length for a stream; the declared one is a first check, the bytes are counted too
        if (cl === null) throw new Fail(411, "length_required", "send a Content-Length");
        const max = Number(this.env.BRIDGE_MAX_BODY) || LIM.r2;
        if (!(Number(cl) >= 0) || Number(cl) > max) throw new Fail(413, "too_large", `body over ${max} bytes`);
        const lim = req.body ? limitStream(req.body, max, Number(cl)) : null;
        let o;
        try {
          o = await b.put(k, lim ? lim.stream : "", {
            httpMetadata: { contentType: req.headers.get("content-type") ?? undefined },
            customMetadata: metaHeader(req),
          });
        } catch (e) {
          if (lim?.state.over) throw new Fail(413, "too_large", `body over ${max} bytes`);
          throw e;
        }
        return ok(r2Info(o ?? (await b.head(k))));
      },
      async "POST delete"(b, req, q) { await b.delete(key(q, 1024)); return ok(true); },
      async "GET list"(b, req, q) {
        const r = await b.list({ prefix: q.get("prefix") ?? undefined, delimiter: q.get("delimiter") ?? undefined, limit: int(q, "limit", 1, 1000, 100), cursor: q.get("cursor") ?? undefined });
        return ok({ objects: r.objects.map(r2Info), truncated: r.truncated, cursor: r.cursor ?? null, delimitedPrefixes: r.delimitedPrefixes ?? [] });
      },
    },
  },
  d1: {
    is: has("prepare", "batch", "exec"),
    ops: {
      async "POST query"(b, req) {
        const body = await readJson(req);
        return ok(await d1Run(b, body, body.mode ?? "all", this.env));
      },
      async "POST batch"(b, req) {
        const { statements } = await readJson(req);
        if (!Array.isArray(statements) || !statements.length || statements.length > LIM.batch) throw bad(`statements: 1 to ${LIM.batch}`);
        return ok(await b.batch(statements.map((s) => d1Stmt(b, s, this.env))));
      },
      async "POST exec"(b, req) {
        if (this.env.BRIDGE_D1_EXEC !== "1") throw new Fail(403, "d1_exec_off", "D1 exec is off (set BRIDGE_D1_EXEC=1)");
        const { sql } = await readJson(req);
        if (typeof sql !== "string" || !sql) throw bad("sql is required");
        return ok(await b.exec(sql));
      },
    },
  },
  queue: {
    is: has("send", "sendBatch"),
    ops: {
      async "POST send"(b, req) {
        const { body, contentType, delaySeconds } = await readJson(req);
        await b.send(body ?? null, { contentType: contentType ?? "json", delaySeconds: delay(delaySeconds) });
        return ok(true);
      },
      async "POST sendBatch"(b, req) {
        const { messages, delaySeconds } = await readJson(req);
        if (!Array.isArray(messages) || !messages.length || messages.length > LIM.batch) throw bad(`messages: 1 to ${LIM.batch}`);
        await b.sendBatch(messages.map((m) => ({ body: m?.body ?? null, contentType: m?.contentType ?? "json", delaySeconds: delay(m?.delaySeconds) })), { delaySeconds: delay(delaySeconds) });
        return ok(messages.length);
      },
    },
  },
  service: {
    is: (b) => typeof b?.fetch === "function",
    ops: {
      "POST fetch": (b, req, q) => forward(req, q, b),
      "GET fetch": (b, req, q) => forward(req, q, b),
      async "POST rpc"(b, req, q) { return rpc(this, req, q, b); },
    },
  },
  do: {
    is: has("idFromName", "get"),
    ops: {
      "POST fetch": (b, req, q) => forward(req, q, doStub(b, q)),
      "GET fetch": (b, req, q) => forward(req, q, doStub(b, q)),
      async "POST rpc"(b, req, q) { return rpc(this, req, q, doStub(b, q)); },
    },
  },
  // a dispatch namespace has only get(name): it is told apart by BRIDGE_DISPATCH, not by shape
  dispatch: {
    is: (b) => has("get")(b) && !has("put")(b) && !has("idFromName")(b) && !has("run")(b) && !has("create")(b),
    ops: {
      async "POST fetch"(b, req, q) { return dispatchFetch(this, b, req, q); },
      async "GET fetch"(b, req, q) { return dispatchFetch(this, b, req, q); },
    },
  },
  // a Worker Loader has only get(id, callback), like a dispatch namespace: told apart by BRIDGE_LOADERS
  loader: {
    is: (b) => has("get")(b) && !has("put")(b) && !has("idFromName")(b) && !has("run")(b) && !has("create")(b),
    ops: { async "POST fetch"(b, req, q) { return loaderFetch(this, b, req, q); } },
  },
  ai: {
    is: has("run"),
    ops: {
      async "POST run"(b, req) {
        const { model, inputs, options } = await readJson(req);
        if (typeof model !== "string" || !model) throw bad("model is required");
        const r = await b.run(model, inputs ?? {}, options ?? {});
        if (r instanceof ReadableStream) return new Response(r, { headers: { "content-type": "text/event-stream", "cache-control": "no-store" } });
        return ok(r);
      },
    },
  },
  analytics: {
    is: has("writeDataPoint"),
    ops: {
      async "POST write"(b, req) {
        const { indexes, blobs, doubles } = await readJson(req);
        if (doubles !== undefined && (!Array.isArray(doubles) || doubles.length > 20 || doubles.some((x) => typeof x !== "number"))) throw bad("doubles: at most 20 numbers");
        b.writeDataPoint({ indexes: strs(indexes, "indexes", 1), blobs: strs(blobs, "blobs", 20), doubles });
        return ok(true);
      },
    },
  },
  ratelimit: {
    is: has("limit"),
    ops: {
      async "POST limit"(b, req) {
        const { key: k } = await readJson(req);
        if (typeof k !== "string" || !k || k.length > 512) throw bad("key is required");
        return ok(await b.limit({ key: k }));
      },
    },
  },
  secret: {
    is: (b) => has("get")(b) && !has("put")(b) && !has("idFromName")(b) && !has("fetch")(b) && !has("run")(b) && !has("create")(b),
    ops: {
      async "GET get"(b) {
        if (!list(this.env.BRIDGE_SECRETS).includes(this.name)) throw new Fail(403, "secret_not_listed", `${this.name} is not in BRIDGE_SECRETS`);
        return ok(await b.get());
      },
    },
  },
  email: {
    is: (b) => has("send")(b) && !has("sendBatch")(b),
    ops: {
      async "POST send"(b, req) {
        const m = await readJson(req);
        const msg = {};
        for (const f of ["from", "to", "subject", "text", "html", "cc", "bcc", "replyTo", "headers"]) if (m[f] !== undefined) msg[f] = m[f];
        return ok(await b.send(msg));
      },
    },
  },
  workflow: {
    is: has("create", "get"),
    ops: {
      async "POST create"(b, req) {
        const { id, params } = await readJson(req);
        const i = await b.create({ id: typeof id === "string" ? id : undefined, params });
        return ok({ id: i.id });
      },
      async "GET status"(b, req, q) { return ok(await (await b.get(need(q, "id"))).status()); },
      async "POST event"(b, req, q) {
        const { type, payload } = await readJson(req);
        if (typeof type !== "string") throw bad("type is required");
        await (await b.get(need(q, "id"))).sendEvent({ type, payload });
        return ok(true);
      },
      async "POST control"(b, req, q) {
        const a = need(q, "action");
        if (!["pause", "resume", "terminate", "restart"].includes(a)) throw bad("action: pause, resume, terminate or restart");
        await (await b.get(need(q, "id")))[a]();
        return ok(true);
      },
    },
  },
  browser: {
    is: (b) => typeof b?.fetch === "function",
    ops: { "POST fetch": (b, req, q) => browserFetch(b, req, q), "GET fetch": (b, req, q) => browserFetch(b, req, q) },
  },
  vectorize: {
    is: has("query", "insert", "upsert", "getByIds", "deleteByIds"),
    ops: Object.fromEntries(["describe", "query", "insert", "upsert", "getByIds", "deleteByIds"].map((op) => [`POST ${op}`, async (b, req) => {
      const { args = [] } = await readJson(req);
      if (!Array.isArray(args)) throw bad("args must be a list");
      return ok(await b[op](...args));
    }])),
  },
};

function r2Info(o) {
  if (!o) return null;
  return { key: o.key, size: o.size, etag: o.etag, uploaded: o.uploaded?.toISOString?.() ?? null, contentType: o.httpMetadata?.contentType ?? null, customMetadata: o.customMetadata ?? {} };
}
function r2Headers(o) {
  const h = { etag: o.httpEtag ?? o.etag, "content-type": o.httpMetadata?.contentType ?? "application/octet-stream", "x-size": String(o.size), ...withMeta(o.customMetadata) };
  if (o.uploaded) h["x-uploaded"] = o.uploaded.toISOString();
  return h;
}
const delay = (d) => (d === undefined || d === null ? undefined : Math.max(0, Math.min(43200, Number(d) || 0)));
// Without BRIDGE_D1_EXEC=1: one DML/SELECT statement per call (no DDL, PRAGMA, ATTACH, no `;` chaining).
// A `;` inside a string literal is refused too: put such text in a bound param.
const D1_PLAIN = /^(?:\s|--[^\n]*\n|\/\*[\s\S]*?\*\/)*(select|insert|update|delete|replace|with)\b/i;
function d1Stmt(b, s, env) {
  if (typeof s?.sql !== "string" || !s.sql) throw bad("sql is required");
  if (env.BRIDGE_D1_EXEC !== "1" && (!D1_PLAIN.test(s.sql) || s.sql.replace(/;\s*$/, "").includes(";"))) {
    throw new Fail(403, "d1_exec_off", "only single SELECT/INSERT/UPDATE/DELETE statements (set BRIDGE_D1_EXEC=1 for DDL and scripts)");
  }
  const params = s.params ?? [];
  if (!Array.isArray(params) || params.length > 100) throw bad("params: a list of at most 100 values");
  // D1 has no booleans; objects/arrays would be rejected by the binding with a worse message
  const vals = params.map((p) => (typeof p === "boolean" ? Number(p) : p));
  if (vals.some((p) => p !== null && !["string", "number"].includes(typeof p))) throw bad("params must be strings, numbers, booleans or null");
  return b.prepare(s.sql).bind(...vals);
}
async function d1Run(b, body, mode, env) {
  const st = d1Stmt(b, body, env);
  if (mode === "first") return await st.first();
  if (mode === "run") return await st.run();
  if (mode === "raw") return await st.raw();
  if (mode === "all") return await st.all();
  throw bad("mode: all, first, run or raw");
}
function doStub(b, q) {
  const name = need(q, "name");
  if (name.length > 256) throw bad("name over 256 characters");
  return b.get(b.idFromName(name));
}
function dispatchFetch(ctx, b, req, q) {
  if (!list(ctx.env.BRIDGE_DISPATCH).includes(ctx.name)) throw new Fail(403, "dispatch_not_listed", `${ctx.name} is not in BRIDGE_DISPATCH`);
  const w = need(q, "worker");
  if (!/^[a-z0-9][a-z0-9-]{0,62}$/i.test(w)) throw bad("bad ?worker=");
  return forward(req, q, b.get(w));
}
// ---- Worker Loader: run PHP-supplied source in its own isolate. The code is untrusted, so the options are an
// allow-list: no env, no globalOutbound (always null: no network), no flags. Anything else is refused.
const LOADER = { bytes: 1 << 20, modules: 16, out: 1 << 20 };
const MODULE_NAME = /^[A-Za-z0-9_][A-Za-z0-9_.-]*(\/[A-Za-z0-9_][A-Za-z0-9_.-]*)*\.m?js$/;
const LOADER_KEYS = new Set(["id", "mainModule", "modules", "compatibilityDate", "body"]);
async function loaderFetch(ctx, b, req, q) {
  if (!list(ctx.env.BRIDGE_LOADERS).includes(ctx.name)) throw new Fail(403, "loader_not_listed", `${ctx.name} is not in BRIDGE_LOADERS`);
  const o = await readJson(req, LOADER.bytes + 65536);
  for (const k of Object.keys(o)) {
    if (k === "env" || k === "globalOutbound") throw new Fail(403, "loader_denied", `${k} cannot be set through the bridge: the loaded code gets no bindings and no network`);
    if (!LOADER_KEYS.has(k)) throw bad(`unknown field ${k}`);
  }
  if (typeof o.id !== "string" || !/^[A-Za-z0-9_.:-]{1,128}$/.test(o.id)) throw bad("id must be 1-128 of A-Za-z0-9_.:-");
  const date = o.compatibilityDate ?? "2025-01-01";
  if (typeof date !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(date)) throw bad("compatibilityDate must be YYYY-MM-DD");
  const names = o.modules && typeof o.modules === "object" && !Array.isArray(o.modules) ? Object.keys(o.modules) : null;
  if (!names || !names.length) throw bad("modules must be an object of name: source");
  if (names.length > LOADER.modules) throw bad(`at most ${LOADER.modules} modules`);
  let total = 0;
  for (const n of names) {
    if (n.length > 128 || !MODULE_NAME.test(n)) throw bad(`bad module name ${JSON.stringify(n.slice(0, 40))}: use letters, digits, _ . - and /, ending in .js or .mjs`);
    if (typeof o.modules[n] !== "string") throw bad(`module ${n} must be a string of source`);
    total += enc.encode(o.modules[n]).length;
  }
  if (total > LOADER.bytes) throw new Fail(413, "too_large", `modules over ${LOADER.bytes} bytes`);
  if (typeof o.mainModule !== "string" || !names.includes(o.mainModule)) throw bad("mainModule must be one of modules");
  if (o.body !== undefined && typeof o.body !== "string") throw bad("body must be a string");
  // loaded workers are cached by id: the digest of the code is part of it, so new code under an old id is a new isolate
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", enc.encode(JSON.stringify([date, o.mainModule, names.sort().map((n) => [n, o.modules[n]])]))));
  const id = `${o.id}:${Array.from(digest.slice(0, 12), (x) => x.toString(16).padStart(2, "0")).join("")}`;
  const worker = b.get(id, () => ({ compatibilityDate: date, mainModule: o.mainModule, modules: o.modules, globalOutbound: null }));
  const q2 = new URLSearchParams(q);
  if (!q2.has("method")) q2.set("method", "GET");
  const h = new Headers(req.headers);
  h.delete("content-type"); // the inner type is X-Fwd-Content-Type
  const res = await forward(new Request(req.url, { method: "POST", headers: h, body: o.body === undefined ? undefined : enc.encode(o.body) }), q2, worker.getEntrypoint());
  // the answer is untrusted too: buffer it under a cap rather than stream whatever the code writes
  let out;
  try { out = await readBytes(res, LOADER.out); } catch (e) { if (e instanceof Fail) throw new Fail(502, "loader_output_too_large", `the loaded code answered over ${LOADER.out} bytes`); throw e; }
  const headers = new Headers(res.headers);
  headers.delete("content-length");
  headers.delete("content-encoding");
  return new Response([101, 204, 205, 304].includes(res.status) ? null : out, { status: res.status === 101 ? 502 : res.status, headers });
}
function browserFetch(b, req, q) {
  if (req.headers.get("upgrade")) throw bad("no WebSocket through the bridge");
  return forward(req, q, b);
}

// ---- the cache is not a binding: "cache:NAME" in BRIDGE_BINDINGS exposes caches.open(NAME)
const cacheUrl = (k) => `https://bridge.invalid/${encodeURIComponent(k)}`;
const cacheOps = {
  async "GET get"(c, req, q) {
    const r = await c.match(cacheUrl(key(q, 2048)));
    if (!r) throw new Fail(404, "not_found", "not cached");
    return new Response(r.body, { headers: { "content-type": r.headers.get("content-type") ?? "application/octet-stream", "cache-control": "no-store" } });
  },
  async "POST put"(c, req, q) {
    const ttl = int(q, "ttl", 1, 2592000, 60);
    const headers = { "cache-control": `public, max-age=${ttl}`, "content-type": req.headers.get("content-type") ?? "application/octet-stream" };
    await c.put(cacheUrl(key(q, 2048)), new Response(await readBytes(req, LIM.proxy), { headers }));
    return ok(true);
  },
  async "POST delete"(c, req, q) { return ok(await c.delete(cacheUrl(key(q, 2048)))); },
};

// ---- the other direction: queue(), scheduled() and tail() handlers in the Worker hand their event to PHP.
// POST PHP_URL with the bridge token as the bearer (the PHP side checks it: Workerkit\\Bindings\\Receiver).
// No PHP_URL: nothing happens, false. A non-2xx answer throws, so a queue batch is retried. PHP may answer
// {"retry":[message ids]} to retry only some messages of a batch.
export async function toPhp(env, type, payload) {
  if (!env.PHP_URL) return false;
  const res = await fetch(env.PHP_URL, { method: "POST", headers: { authorization: `Bearer ${env.BRIDGE_TOKEN}`, "content-type": "application/json" }, body: JSON.stringify({ type, ...payload }) });
  if (!res.ok) throw new Error(`PHP answered ${res.status}`);
  return await res.json().catch(() => ({}));
}
export async function queueToPhp(batch, env) {
  const r = await toPhp(env, "queue", { queue: batch.queue, messages: batch.messages.map((m) => ({ id: m.id, body: m.body, timestamp: m.timestamp?.getTime?.() ?? null, attempts: m.attempts })) });
  const retry = new Set(r?.retry ?? []);
  for (const m of batch.messages) retry.has(m.id) ? m.retry() : m.ack();
}
export const tailToPhp = (events, env) => toPhp(env, "tail", { events: events.map((e) => ({ scriptName: e.scriptName, outcome: e.outcome, eventTimestamp: e.eventTimestamp, url: e.event?.request?.url ?? null, status: e.event?.response?.status ?? null, logs: (e.logs ?? []).map((l) => `${l.level}: ${[].concat(l.message).join(" ")}`), exceptions: (e.exceptions ?? []).map((x) => x.message) })) });

const READ_ROUTES = new Set(['kv GET get', 'kv GET list', 'r2 GET get', 'r2 GET head', 'r2 GET list', 'cache GET get']);

export async function bridge(req, env) {
  try {
    const want = env.BRIDGE_TOKEN;
    // refuse when unset: an open bridge would hand every binding to the internet
    if (typeof want !== "string" || want.length < 16) throw new Fail(503, "not_configured", "BRIDGE_TOKEN is not set (at least 16 characters)");
    const m = /^Bearer (.+)$/i.exec(req.headers.get("authorization") ?? "");
    const readTok = typeof env.BRIDGE_READ_TOKEN === "string" && env.BRIDGE_READ_TOKEN.length >= 16 ? env.BRIDGE_READ_TOKEN : null;
    // both compares always run, so which token matched does not show in the timing
    const [isFull, isRead] = m ? await Promise.all([sameToken(m[1], want), readTok ? sameToken(m[1], readTok) : false]) : [false, false];
    if (!isFull && !isRead) throw new Fail(401, "unauthorized", "bad or missing bearer token");
    const readOnly = !isFull;

    const exposed = String(env.BRIDGE_BINDINGS ?? "").split(",").map((s) => s.trim()).filter(Boolean);
    const url = new URL(req.url);
    const parts = url.pathname.split("/");
    if (parts[1] !== "v1") throw new Fail(404, "not_found", "no such route");
    const [, , kind, name, op, ...extra] = parts;

    if (kind === undefined || kind === "") {
      const have = exposed.filter((n) => n.startsWith("cache:") || (env[n] !== null && typeof env[n] === "object") || typeof env[n] === "function");
      return ok({ bindings: have.map((n) => ({ name: n, kind: n.startsWith("cache:") ? "cache" : list(env.BRIDGE_DISPATCH).includes(n) ? "dispatch" : list(env.BRIDGE_LOADERS).includes(n) ? "loader" : Object.keys(kinds).find((k) => kinds[k].is(env[n])) ?? "unknown" })) });
    }
    if (extra.length || !name || !op) throw new Fail(404, "not_found", "use /v1/<kind>/<binding>/<op>");
    const handler = (kind === "cache" ? cacheOps : kinds[kind]?.ops)?.[`${req.method} ${op}`];
    if (!handler) throw new Fail(404, "not_found", `no ${req.method} ${kind}/${op}`);

    if (readOnly && !READ_ROUTES.has(`${kind} ${req.method} ${op}`)) throw new Fail(403, "read_only", "this token may only read (kv get/list, r2 get/head/list, cache get)");
    const bname = decodeURIComponent(name);
    if (!exposed.includes(kind === "cache" ? `cache:${bname}` : bname)) throw new Fail(403, "not_exposed", `binding ${bname} is not exposed`);
    let target;
    if (kind === "cache") target = await caches.open(bname);
    else {
      target = env[bname];
      // only objects: a string is a variable or secret and never leaves through the bridge
      if (target === null || (typeof target !== "object" && typeof target !== "function")) throw new Fail(404, "no_binding", `no binding ${bname}`);
      if (!kinds[kind].is(target)) throw new Fail(400, "wrong_kind", `${bname} is not a ${kind} binding`);
    }
    return await handler.call({ env, name: bname, kind }, target, req, url.searchParams);
  } catch (e) {
    if (e instanceof Fail) return fail(e.status, e.code, e.message, e.status === 401 ? { "www-authenticate": "Bearer" } : undefined);
    return fail(502, "binding_error", String(e?.message ?? e).slice(0, 500));
  }
}

export default { fetch: bridge };
