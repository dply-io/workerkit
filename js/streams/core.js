// Pure stream logic over a SQL handle: anything with exec(sql, ...binds) -> { toArray() }.
// Offsets are opaque strings to clients: the record count so far, zero-padded (sortable, no reserved chars).
const enc = new TextEncoder();
const dec = new TextDecoder();
export const pad = (n) => String(n).padStart(16, "0");
export const mime = (ct) => String(ct || "").split(";")[0].trim().toLowerCase();
export const isJson = (ct) => mime(ct) === "application/json";
const isText = (ct) => mime(ct).startsWith("text/") || isJson(ct);
// Only text or bytes: anything else (a number would allocate that many zero bytes) is refused.
export const toBytes = (d) => {
  if (typeof d === "string") return enc.encode(d);
  if (d instanceof Uint8Array) return d;
  if (d instanceof ArrayBuffer) return new Uint8Array(d);
  if (ArrayBuffer.isView(d)) return new Uint8Array(d.buffer, d.byteOffset, d.byteLength);
  throw new StreamError(400, "bad_record", "a record must be a string or bytes");
};
export const MAX_RECORD_BYTES = 1 << 20;

export class StreamError extends Error {
  constructor(status, code, message, headers = {}) {
    super(message || code);
    this.status = status;
    this.code = code;
    this.headers = headers;
  }
}

// Record bytes -> JS value for actions/WebSocket: JSON parsed, text as string, binary as base64.
export function decode(ct, data) {
  const b = toBytes(data);
  if (isJson(ct)) return JSON.parse(dec.decode(b));
  if (isText(ct)) return dec.decode(b);
  let s = "";
  for (const x of b) s += String.fromCharCode(x);
  return btoa(s);
}

export function streamCore(sql, { now = Date.now } = {}) {
  const q = (s, ...b) => sql.exec(s, ...b).toArray();
  const tailOf = () => q("SELECT COALESCE(MAX(offset),0) AS n FROM _wk_stream_records")[0].n;
  const wipe = () => {
    for (const t of ["_wk_stream_records", "_wk_stream_meta", "_wk_stream_producers"]) q(`DELETE FROM ${t}`);
  };
  const touch = (m) => {
    if (m.ttl) q("UPDATE _wk_stream_meta SET expires_at=? WHERE id=1", now() + m.ttl * 1000);
  };
  function meta() {
    const m = q("SELECT * FROM _wk_stream_meta WHERE id=1")[0];
    if (m && m.expires_at && m.expires_at <= now()) {
      wipe();
      return undefined;
    }
    return m;
  }
  function need() {
    const m = meta();
    if (!m) throw new StreamError(404, "stream_not_found", "stream not found");
    return m;
  }
  const closedErr = () =>
    new StreamError(409, "stream_closed", "stream is closed", { "Stream-Closed": "true", "Stream-Next-Offset": pad(tailOf()) });

  return {
    migrate() {
      q("CREATE TABLE IF NOT EXISTS _wk_stream_meta (id INTEGER PRIMARY KEY CHECK (id = 1), content_type TEXT NOT NULL, ttl INTEGER, expires_at INTEGER, closed INTEGER NOT NULL DEFAULT 0, last_seq TEXT, created_at INTEGER)");
      q("CREATE TABLE IF NOT EXISTS _wk_stream_records (offset INTEGER PRIMARY KEY, data BLOB NOT NULL, content_type TEXT, at INTEGER)");
      q("CREATE TABLE IF NOT EXISTS _wk_stream_producers (id TEXT PRIMARY KEY, epoch INTEGER NOT NULL, seq INTEGER NOT NULL)");
    },

    // -> { created, meta }. Same config again is fine (created: false); different config is 409.
    create({ contentType = "application/octet-stream", ttl, closed = false } = {}) {
      const m = meta();
      if (m) {
        if (mime(m.content_type) !== mime(contentType) || (m.ttl || null) !== (ttl || null) || !!m.closed !== !!closed)
          throw new StreamError(409, "stream_exists", "stream exists with a different configuration");
        return { created: false, meta: m };
      }
      const t = now();
      q("INSERT INTO _wk_stream_meta (id, content_type, ttl, expires_at, closed, created_at) VALUES (1,?,?,?,?,?)",
        contentType, ttl || null, ttl ? t + ttl * 1000 : null, closed ? 1 : 0, t);
      return { created: true, meta: meta() };
    },

    // opts: { seq, producer: {id, epoch, seq}, close, contentType }
    // -> { records: [{offset, data}], nextOffset, duplicate, closed, producer? }
    append(data, { seq, producer, close = false, contentType } = {}) {
      const m = need();
      const body = toBytes(data);
      if (body.length > MAX_RECORD_BYTES) throw new StreamError(413, "record_too_large", `a record is at most ${MAX_RECORD_BYTES} bytes`);
      const empty = body.length === 0;
      if (m.closed) {
        if (close && empty) return { records: [], nextOffset: pad(tailOf()), duplicate: false, closed: true };
        throw closedErr();
      }
      if (empty && !close) throw new StreamError(400, "empty_body", "empty body");
      if (!empty && contentType && mime(contentType) !== mime(m.content_type))
        throw new StreamError(409, "content_type_mismatch", "content type does not match the stream");

      let producerOut;
      if (producer) {
        const p = q("SELECT epoch, seq FROM _wk_stream_producers WHERE id=?", producer.id)[0];
        if (p && producer.epoch < p.epoch)
          throw new StreamError(403, "stale_epoch", "stale producer epoch", { "Producer-Epoch": String(p.epoch) });
        if (!p || producer.epoch > p.epoch) {
          if (producer.seq !== 0) throw new StreamError(400, "bad_producer_seq", "a new producer epoch must start at seq 0");
        } else if (producer.seq <= p.seq) {
          return { records: [], nextOffset: pad(tailOf()), duplicate: true, closed: !!m.closed, producer: { epoch: p.epoch, seq: p.seq } };
        } else if (producer.seq > p.seq + 1) {
          throw new StreamError(409, "producer_seq_gap", "producer sequence gap", {
            "Producer-Expected-Seq": String(p.seq + 1), "Producer-Received-Seq": String(producer.seq),
          });
        }
        producerOut = { epoch: producer.epoch, seq: producer.seq };
      }
      // ponytail: byte-wise compare is JS UTF-16 order; identical for ASCII seqs.
      if (seq !== undefined && m.last_seq != null && !(seq > m.last_seq))
        throw new StreamError(409, "seq_regression", "Stream-Seq must increase");

      let chunks = [];
      if (!empty) {
        if (isJson(m.content_type)) {
          let v;
          try { v = JSON.parse(dec.decode(body)); } catch { throw new StreamError(400, "bad_json", "invalid JSON"); }
          if (Array.isArray(v)) {
            if (!v.length) throw new StreamError(400, "empty_array", "empty JSON array");
            chunks = v.map((x) => enc.encode(JSON.stringify(x)));
          } else chunks = [enc.encode(JSON.stringify(v))];
        } else chunks = [body];
      }
      let off = tailOf();
      const t = now();
      const records = chunks.map((d) => {
        off += 1;
        q("INSERT INTO _wk_stream_records (offset, data, content_type, at) VALUES (?,?,?,?)", off, d, m.content_type, t);
        return { offset: pad(off), data: d };
      });
      if (producer)
        q("INSERT INTO _wk_stream_producers (id, epoch, seq) VALUES (?,?,?) ON CONFLICT(id) DO UPDATE SET epoch=excluded.epoch, seq=excluded.seq", producer.id, producer.epoch, producer.seq);
      if (seq !== undefined) q("UPDATE _wk_stream_meta SET last_seq=? WHERE id=1", seq);
      if (close) q("UPDATE _wk_stream_meta SET closed=1 WHERE id=1");
      touch(m);
      return { records, nextOffset: pad(off), duplicate: false, closed: close, producer: producerOut };
    },

    // from: undefined | "-1" (start) | "now" (tail) | an offset we minted
    read(from, limit = 100) {
      const m = need();
      const tail = tailOf();
      let start;
      if (from === undefined || from === "" || from === "-1") start = 0;
      else if (from === "now") start = tail;
      else if (/^\d{16}$/.test(from)) start = Number(from);
      else throw new StreamError(400, "bad_offset", "malformed offset");
      const records = q("SELECT offset, data, at FROM _wk_stream_records WHERE offset > ? ORDER BY offset LIMIT ?", start, limit)
        .map((r) => ({ offset: pad(r.offset), data: toBytes(r.data), at: r.at }));
      const last = records.length ? Number(records[records.length - 1].offset) : start;
      const upToDate = last >= tail;
      touch(m);
      return { records, nextOffset: pad(last), upToDate, closed: !!m.closed && upToDate, contentType: m.content_type };
    },

    info() {
      const m = need();
      return { contentType: m.content_type, ttl: m.ttl, closed: !!m.closed, nextOffset: pad(tailOf()), createdAt: m.created_at };
    },

    exists: () => !!meta(),
    delete() {
      need();
      wipe();
    },
  };
}
