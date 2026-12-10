// Single file on purpose: a deploy takes one bundled module. The first half is a tiny PostgreSQL
// client (no npm package needed); real apps use `pg` or `postgres` with env.DB.connectionString.
// A tiny PostgreSQL client for Workers (simple query protocol, SCRAM-SHA-256), so the sample
// needs no npm package. Real apps use `pg` or `postgres` with env.DB.connectionString.
import { connect } from "cloudflare:sockets";

const enc = new TextEncoder();
const dec = new TextDecoder();
const b64 = (u8) => btoa(String.fromCharCode(...u8));
const unb64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const cat = (...a) => { const o = new Uint8Array(a.reduce((n, x) => n + x.length, 0)); let i = 0; for (const x of a) { o.set(x, i); i += x.length; } return o; };
const be32 = (n) => new Uint8Array([n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255]);
const msg = (type, body) => cat(type ? enc.encode(type) : new Uint8Array(), be32(body.length + 4), body);
const cstr = (s) => cat(enc.encode(s), new Uint8Array([0]));
const hmac = async (key, data) => new Uint8Array(await crypto.subtle.sign("HMAC", await crypto.subtle.importKey("raw", key, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]), data));

export async function connectPg({ host, port, user, password, database }) {
  const socket = connect({ hostname: host, port });
  const reader = socket.readable.getReader();
  const writer = socket.writable.getWriter();
  let buf = new Uint8Array();
  const read = async (n) => {
    while (buf.length < n) {
      const { value, done } = await reader.read();
      if (done) throw new Error("connection closed");
      buf = cat(buf, value);
    }
    const out = buf.slice(0, n);
    buf = buf.slice(n);
    return out;
  };
  const next = async () => {
    const h = await read(5);
    const len = new DataView(h.buffer).getUint32(1);
    return { type: String.fromCharCode(h[0]), body: await read(len - 4) };
  };
  const fail = (body) => {
    const f = {};
    for (let i = 0; i < body.length && body[i]; ) { const e = body.indexOf(0, i + 1); f[String.fromCharCode(body[i])] = dec.decode(body.slice(i + 1, e)); i = e + 1; }
    return new Error(`${f.S ?? "ERROR"} ${f.C ?? ""}: ${f.M ?? "unknown"}`);
  };

  await writer.write(msg(null, cat(be32(196608), cstr("user"), cstr(user), cstr("database"), cstr(database), cstr("application_name"), cstr("workers-demo"), new Uint8Array([0]))));
  let nonce, clientFirstBare, serverFirst;
  for (;;) {
    const { type, body } = await next();
    if (type === "E") throw fail(body);
    if (type === "Z") break;
    if (type !== "R") continue;
    const code = new DataView(body.buffer, body.byteOffset).getUint32(0);
    if (code === 10) { // SASL: SCRAM-SHA-256
      nonce = b64(crypto.getRandomValues(new Uint8Array(18)));
      clientFirstBare = `n=,r=${nonce}`;
      const first = enc.encode("n,," + clientFirstBare);
      await writer.write(msg("p", cat(cstr("SCRAM-SHA-256"), be32(first.length), first)));
    } else if (code === 11) {
      serverFirst = dec.decode(body.slice(4));
      const p = Object.fromEntries(serverFirst.split(",").map((kv) => [kv[0], kv.slice(2)]));
      if (!p.r.startsWith(nonce)) throw new Error("bad server nonce");
      const salted = new Uint8Array(await crypto.subtle.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt: unb64(p.s), iterations: Number(p.i) }, await crypto.subtle.importKey("raw", enc.encode(password), "PBKDF2", false, ["deriveBits"]), 256));
      const clientKey = await hmac(salted, enc.encode("Client Key"));
      const storedKey = new Uint8Array(await crypto.subtle.digest("SHA-256", clientKey));
      const withoutProof = `c=biws,r=${p.r}`;
      const sig = await hmac(storedKey, enc.encode(`${clientFirstBare},${serverFirst},${withoutProof}`));
      const proof = clientKey.map((b, i) => b ^ sig[i]);
      await writer.write(msg("p", enc.encode(`${withoutProof},p=${b64(proof)}`)));
    } else if (code !== 0 && code !== 12) {
      throw new Error("unsupported authentication method " + code);
    }
  }
  return {
    // Runs one statement and returns the rows as objects of strings (text format).
    async query(sql) {
      await writer.write(msg("Q", cstr(sql)));
      let cols = [], rows = [], error;
      for (;;) {
        const { type, body } = await next();
        if (type === "T") {
          const dv = new DataView(body.buffer, body.byteOffset);
          let o = 2;
          cols = [];
          for (let i = 0; i < dv.getUint16(0); i++) { const e = body.indexOf(0, o); cols.push(dec.decode(body.slice(o, e))); o = e + 1 + 18; }
        } else if (type === "D") {
          const dv = new DataView(body.buffer, body.byteOffset);
          let o = 2;
          const row = {};
          for (const c of cols) { const n = dv.getInt32(o); o += 4; row[c] = n < 0 ? null : dec.decode(body.slice(o, o + n)); o += Math.max(n, 0); }
          rows.push(row);
        } else if (type === "E") error = fail(body);
        else if (type === "Z") break;
      }
      if (error) throw error;
      return rows;
    },
    async end() {
      await writer.write(msg("X", new Uint8Array()));
      await socket.close();
    },
  };
}

// Quotes a value as a SQL literal (the simple protocol has no parameters).
export const lit = (v) => (v === null || v === undefined ? "NULL" : `'${String(v).replaceAll("'", "''")}'`);

// GET / -> server version and the Hyperdrive binding's fields (never the password);
// POST /notes {"text": "..."} -> insert; GET /notes -> the table.

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    const hd = env.DB;
    // Until a connection string is set the binding is only a message (see PUT /workers/{name}/hyperdrive/DB).
    if (typeof hd !== "object") return new Response(`${hd}\n`, { status: 503 });
    const db = await connectPg({ host: hd.host, port: hd.port, user: hd.user, password: hd.password, database: hd.database });
    try {
      if (url.pathname === "/") {
        const [{ version }] = await db.query("select version()");
        return Response.json({ version, host: hd.host, port: hd.port, user: hd.user, database: hd.database, connectionStringHasPassword: hd.connectionString.includes(hd.password) });
      }
      if (url.pathname === "/notes") {
        await db.query("create table if not exists notes (id serial primary key, text text not null, at timestamptz default now())");
        if (req.method === "POST") {
          const { text } = await req.json();
          const [row] = await db.query(`insert into notes (text) values (${lit(text)}) returning id`);
          return Response.json({ id: Number(row.id) });
        }
        return Response.json(await db.query("select id, text from notes order by id"));
      }
      return new Response("not found\n", { status: 404 });
    } finally {
      await db.end().catch(() => {});
    }
  },
};
