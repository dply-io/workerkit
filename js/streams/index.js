// @workerkit/streams: an append-only stream as an actor, speaking the Durable Streams HTTP protocol
// at /actors/{name}/{key}/request/…  (https://github.com/durable-streams/durable-streams)
import { StreamError, decode, isJson, mime, pad, streamCore } from "./core.js";

const enc = new TextEncoder();
const EPOCH = Date.UTC(2024, 9, 9);
const text = (s, status, headers = {}) => new Response(s, { status, headers });

const waiters = (c) => (c.vars.waiters ??= new Set());
function wake(c) {
  for (const w of [...waiters(c)]) w.release();
  waiters(c).clear();
}
// Held as a pending promise until an append releases it or ms elapses.
function wait(c, ms) {
  return new Promise((resolve) => {
    const w = { release: () => { clearTimeout(w.t); resolve(); } };
    w.t = setTimeout(() => { waiters(c).delete(w); resolve(); }, ms);
    waiters(c).add(w);
  });
}

function cursor(client) {
  const cur = Math.floor((Date.now() - EPOCH) / 20000);
  const n = Number(client);
  return String(Number.isFinite(n) && n >= cur ? n + 1 + Math.floor(Math.random() * 3600) : cur);
}

function producerOf(h) {
  const v = ["Producer-Id", "Producer-Epoch", "Producer-Seq"].map((k) => h.get(k));
  if (v.every((x) => x == null)) return undefined;
  const [id, e, s] = v;
  const epoch = Number(e), seq = Number(s);
  if (!id || e == null || s == null || !Number.isSafeInteger(epoch) || !Number.isSafeInteger(seq) || epoch < 0 || seq < 0)
    throw new StreamError(400, "bad_producer", "Producer-Id, Producer-Epoch and Producer-Seq are required together");
  return { id, epoch, seq };
}

export function stream(opts = {}) {
  const longPollMs = opts.longPollMs ?? 30000;
  const sseMs = opts.sseMs ?? 60000;
  const pageSize = opts.pageSize ?? 100;
  const core = (c) => streamCore(c.sql);

  function append(c, data, o) {
    const r = core(c).append(data, o);
    if (r.records.length) {
      const ct = core(c).info().contentType;
      for (const rec of r.records) c.broadcast?.("record", { offset: rec.offset, data: decode(ct, rec.data) });
      wake(c);
    }
    if (r.closed) wake(c);
    return r;
  }

  const actions = {
    create: (c, o = {}) => core(c).create({ ...opts, ...o }).created,
    // data: for JSON streams a value (arrays flatten one level, as POST does); else a string.
    append(c, data, o = {}) {
      const ct = core(c).info().contentType;
      const r = append(c, isJson(ct) ? JSON.stringify(data) : data, o);
      return { nextOffset: r.nextOffset, duplicate: r.duplicate };
    },
    read(c, from, limit = pageSize) {
      const r = core(c).read(from, Math.min(Math.max(1, Math.trunc(Number(limit)) || 1), pageSize));
      return {
        records: r.records.map((x) => ({ offset: x.offset, data: decode(r.contentType, x.data), at: x.at })),
        nextOffset: r.nextOffset, upToDate: r.upToDate, closed: r.closed,
      };
    },
    info: (c) => core(c).info(),
  };

  async function handle(c, request) {
    const url = new URL(request.url);
    const s = core(c);
    const h = request.headers;
    const closeHdr = h.get("Stream-Closed") === "true";
    switch (request.method) {
      case "PUT": {
        const ttlH = h.get("Stream-TTL");
        const ttl = ttlH == null ? undefined : Number(ttlH);
        if (ttl !== undefined && !(Number.isInteger(ttl) && ttl >= 0)) throw new StreamError(400, "bad_ttl", "bad Stream-TTL");
        if (h.get("Stream-Expires-At")) throw new StreamError(400, "unsupported", "Stream-Expires-At is not supported");
        const body = new Uint8Array(await request.arrayBuffer());
        const contentType = h.get("Content-Type") || opts.contentType || "application/octet-stream";
        const { created } = s.create({ contentType, ttl: ttl || undefined, closed: closeHdr && !body.length });
        let next = s.info().nextOffset;
        if (created && body.length) next = append(c, body, { close: closeHdr }).nextOffset;
        return new Response(null, {
          status: created ? 201 : 200,
          headers: { "Content-Type": contentType, "Stream-Next-Offset": next, Location: request.url, ...(s.info().closed ? { "Stream-Closed": "true" } : {}) },
        });
      }
      case "POST": {
        const body = new Uint8Array(await request.arrayBuffer());
        const seq = h.get("Stream-Seq") ?? undefined;
        const producer = producerOf(h);
        const r = append(c, body, { seq, producer, close: closeHdr, contentType: h.get("Content-Type") || undefined });
        const headers = { "Stream-Next-Offset": r.nextOffset };
        if (r.producer) Object.assign(headers, { "Producer-Epoch": String(r.producer.epoch), "Producer-Seq": String(r.producer.seq) });
        if (r.closed) headers["Stream-Closed"] = "true";
        return new Response(null, { status: producer && !r.duplicate && !closeHdr ? 200 : 204, headers });
      }
      case "HEAD": {
        const i = s.info();
        return new Response(null, {
          headers: { "Content-Type": i.contentType, "Stream-Next-Offset": i.nextOffset, "Cache-Control": "no-store", ...(i.ttl ? { "Stream-TTL": String(i.ttl) } : {}), ...(i.closed ? { "Stream-Closed": "true" } : {}) },
        });
      }
      case "DELETE":
        s.delete();
        wake(c);
        return new Response(null, { status: 204 });
      case "GET":
        return get(c, s, url);
      default:
        return text("method not allowed", 405);
    }
  }

  async function get(c, s, url) {
    const live = url.searchParams.get("live");
    let off = url.searchParams.get("offset") ?? undefined;
    const body = (r) => {
      const parts = r.records.map((x) => x.data);
      if (isJson(r.contentType)) return `[${parts.map((p) => new TextDecoder().decode(p)).join(",")}]`;
      const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
      let at = 0;
      for (const p of parts) { out.set(p, at); at += p.length; }
      return out;
    };
    const hdrs = (r, extra = {}) => ({
      "Content-Type": r.contentType, "Stream-Next-Offset": r.nextOffset, "Cache-Control": "no-store",
      // The writer picks the content type, so a read never runs as a page on the worker's origin.
      "X-Content-Type-Options": "nosniff", "Content-Security-Policy": "sandbox; default-src 'none'",
      ...(r.upToDate ? { "Stream-Up-To-Date": "true" } : {}), ...(r.closed ? { "Stream-Closed": "true" } : {}), ...extra,
    });

    if (live === "sse") {
      // Chunked: spreading a large page into fromCharCode overflows the argument limit.
      const b64of = (b) => { let t = ""; for (let i = 0; i < b.length; i += 0x8000) t += String.fromCharCode(...b.subarray(i, i + 0x8000)); return btoa(t); };
      let r = s.read(off, pageSize);
      const ct = r.contentType;
      const { readable, writable } = new TransformStream();
      const w = writable.getWriter();
      const send = (event, data) => w.write(enc.encode(`event: ${event}\n${data.split(/\r\n|\r|\n/).map((l) => `data: ${l}`).join("\n")}\n\n`));
      const b64 = !(mime(ct).startsWith("text/") || isJson(ct));
      const cur = url.searchParams.get("cursor");
      (async () => {
        try {
          const deadline = Date.now() + sseMs;
          for (let first = true; ; first = false) {
            if (!first) r = s.read(off, pageSize);
            if (r.records.length) {
              const b = body(r);
              await send("data", b64 ? b64of(b) : typeof b === "string" ? b : new TextDecoder().decode(b)); // a JSON page is already a string
            }
            if (first || r.records.length || r.closed) {
              await send("control", JSON.stringify({
                streamNextOffset: r.nextOffset, ...(r.closed ? {} : { streamCursor: cursor(cur) }),
                ...(r.upToDate ? { upToDate: true } : {}), ...(r.closed ? { streamClosed: true } : {}),
              }));
            }
            off = r.nextOffset;
            if (r.closed || Date.now() >= deadline) break;
            if (r.upToDate) await wait(c, deadline - Date.now());
          }
        } catch { /* client went away */ }
        w.close().catch(() => {});
      })();
      return new Response(readable, {
        headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-store", ...(b64 ? { "stream-sse-data-encoding": "base64" } : {}) },
      });
    }

    let r = s.read(off, pageSize);
    if (live === "long-poll") {
      if (off === undefined) throw new StreamError(400, "bad_offset", "offset is required for live reads");
      if (!r.records.length && !r.closed) {
        await wait(c, longPollMs);
        r = s.read(off, pageSize); // the stream may have been deleted while waiting: read() then 404s
      }
      const extra = r.closed ? {} : { "Stream-Cursor": cursor(url.searchParams.get("cursor")) };
      if (!r.records.length) return new Response(null, { status: 204, headers: hdrs({ ...r, upToDate: true }, extra) });
      return new Response(body(r), { headers: hdrs(r, extra) });
    }
    return new Response(body(r), { headers: hdrs(r) });
  }

  return {
    actions,
    onMigrate: (c) => core(c).migrate(),
    onCreate: (c, input) => { if (input) core(c).create({ ...opts, ...input }); },
    async onRequest(c, request) {
      try {
        return await handle(c, request);
      } catch (e) {
        if (e instanceof StreamError) return text(e.message, e.status, { "Content-Type": "text/plain", ...e.headers });
        throw e;
      }
    },
  };
}

export { streamCore, StreamError, pad };
