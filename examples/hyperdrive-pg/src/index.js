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

// The demo page served at GET /.
const PAGE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>hyperdrive-pg · workerkit demo</title><link rel="icon" href="data:,"><style>:root{--bg:#08090a;--card:#0d0e10;--fg:#ececef;--muted:#8a8f99;--border:#1f2226;--edge:#343840;--signal:#c6ff3d;--on:#0a0b08;--warn:#ffb224;--danger:#ff6b5e;--ring:#c6ff3d;--sans:ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;--mono:ui-monospace,Menlo,Consolas,monospace}
@media(prefers-color-scheme:light){:root{--bg:#f6f6f3;--card:#fff;--fg:#14151a;--muted:#5b616b;--border:#e1e2e5;--edge:#b8bbc2;--ring:#3f6a00;--warn:#8a5600;--danger:#c0392b}}
*{box-sizing:border-box}
html{color-scheme:dark light}
body{margin:0;background:var(--bg) radial-gradient(var(--border) 1px,transparent 1px) 0 0/22px 22px;color:var(--fg);font:15px/1.55 var(--sans);min-height:100vh;display:flex;flex-direction:column}
.w{max-width:880px;margin:0 auto;padding:0 20px;width:100%}
header{border-bottom:1px solid var(--border);background:var(--bg);padding:28px 0 22px}
.tag,h2,label,button,.chips span,footer,.k{font-family:var(--mono);font-size:11px;letter-spacing:.08em;text-transform:uppercase}
.tag{color:var(--signal);margin:0 0 10px}
@media(prefers-color-scheme:light){.tag{color:var(--ring)}}
h1{font-size:clamp(24px,5vw,34px);line-height:1.15;margin:0 0 8px;letter-spacing:-.01em}
.lead{color:var(--muted);margin:0;max-width:60ch}
.chips{margin:14px 0 0;padding:0;display:flex;gap:6px;flex-wrap:wrap}
.chips span{border:1px solid var(--edge);padding:3px 7px;color:var(--muted);border-radius:2px}
main{flex:1;padding-bottom:40px}
.panel{background:var(--card);border:1px solid var(--border);border-radius:2px;padding:16px 18px;margin-top:16px}
.panel>h2{margin:0 0 12px;color:var(--muted);font-weight:500}
.panel p{margin:0 0 10px}.panel p:last-child{margin-bottom:0}
.muted{color:var(--muted);font-size:13px}
a{color:var(--fg);text-underline-offset:3px}
a:hover{color:var(--signal)}
@media(prefers-color-scheme:light){a:hover{color:var(--ring)}}
code,.mono{font-family:var(--mono);font-size:.9em}
.row{display:flex;gap:8px;flex-wrap:wrap;align-items:flex-end;margin-top:10px}
.f{display:flex;flex-direction:column;gap:5px;min-width:0}.f.grow{flex:1 1 200px}
label{color:var(--muted)}
input,select,textarea{background:var(--bg);color:var(--fg);border:1px solid var(--edge);border-radius:2px;padding:8px 10px;font:14px var(--sans);min-width:0;width:100%}
input[type=file]{padding:6px}
input[type=checkbox]{width:auto}
button{background:var(--signal);color:var(--on);border:1px solid var(--signal);border-radius:2px;padding:8px 14px;font-weight:600;cursor:pointer}
button.ghost{background:transparent;color:var(--fg);border-color:var(--edge)}
button.ghost:hover{border-color:var(--fg)}
button.danger{color:var(--danger);border-color:var(--danger)}
button:disabled{opacity:.5;cursor:default}
button:hover:not(.ghost):not(:disabled){filter:brightness(1.08)}
:focus-visible{outline:2px solid var(--ring);outline-offset:2px}
[hidden]{display:none!important}
.items{list-style:none;margin:12px 0 0;padding:0;border-top:1px solid var(--border)}
.items li{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;padding:9px 0;border-bottom:1px solid var(--border)}
.items li>.mono{word-break:break-all}
.items .row{margin:0}
.big{font:600 clamp(44px,12vw,84px)/1 var(--mono);color:var(--signal);margin:6px 0 14px!important;word-break:break-all}
@media(prefers-color-scheme:light){.big{color:var(--ring)}}
.stat{display:flex;gap:22px;flex-wrap:wrap;margin:12px 0 0}.stat b{display:block;font:600 22px var(--mono)}
.k{color:var(--muted)}
.pill{display:inline-block;border:1px solid var(--edge);border-radius:2px;padding:1px 7px;font:11px var(--mono);text-transform:uppercase;letter-spacing:.08em}
.pill.ok{color:var(--signal);border-color:var(--signal)}.pill.warn{color:var(--warn);border-color:var(--warn)}
@media(prefers-color-scheme:light){.pill.ok{color:var(--ring);border-color:var(--ring)}}
pre{background:var(--bg);border:1px solid var(--border);border-radius:2px;padding:10px 12px;margin:0 0 8px;font:12.5px/1.5 var(--mono);white-space:pre-wrap;word-break:break-word;max-height:380px;overflow:auto}
pre:last-child{margin-bottom:0}
table{border-collapse:collapse;width:100%;font-size:14px}th,td{text-align:left;padding:7px 8px;border-bottom:1px solid var(--border);vertical-align:top}th{font:500 11px var(--mono);letter-spacing:.08em;text-transform:uppercase;color:var(--muted)}
footer{border-top:1px solid var(--border);padding:16px 0;color:var(--muted);background:var(--bg)}
footer a{color:var(--muted);text-decoration:none}footer a:hover{color:var(--fg)}
</style></head><body>
<header><div class="w"><p class="tag">workerkit demo &middot; hyperdrive-pg</p><h1>Postgres through Hyperdrive</h1><p class="lead">Connect to a real PostgreSQL database from a Worker and keep notes in it.</p><p class="chips" aria-label="Bindings used"><span>Hyperdrive binding DB</span><span>cloudflare:sockets</span><span>nodejs_compat</span></p></div></header>
<main class="w">
<section class="panel" aria-labelledby="h-what"><h2 id="h-what">What this shows</h2><p>Hyperdrive gives a Worker a ready-made connection to a PostgreSQL database: host, port, user and password arrive on <code>env.DB</code>, and the Worker opens a TCP socket with <code>cloudflare:sockets</code>. This demo carries a tiny Postgres client inside the file so it needs no npm package; a real app would use <code>pg</code> or <code>postgres</code> with <code>env.DB.connectionString</code>.</p><p>&ldquo;Connection&rdquo; asks the database for its version (the password is never sent to the page). Then add notes and list them: they are rows in a <code>notes</code> table.</p></section>
<section class="panel" aria-labelledby="h-c"><h2 id="h-c">Connection</h2>
<div class="row" style="margin-top:0"><button type="button" id="info">Connect and show version</button></div></section>
<section class="panel" aria-labelledby="h-n"><h2 id="h-n">Notes table</h2>
<form id="nf"><div class="row"><div class="f grow"><label for="text">Note</label><input id="text" required value="hello from a Worker" autocomplete="off"></div><button type="submit">Insert row</button></div></form>
<div class="row" style="margin-top:12px"><button type="button" class="ghost" id="reload">Reload rows</button></div>
<table><thead><tr><th scope="col">id</th><th scope="col">text</th></tr></thead><tbody id="rows"><tr><td colspan="2" class="muted">Press &ldquo;Reload rows&rdquo;.</td></tr></tbody></table></section>
<section class="panel" aria-labelledby="h-io"><h2 id="h-io">Request and response</h2>
<pre id="req" aria-label="Last request">No request yet. Use a button above.</pre>
<pre id="res" aria-live="polite" aria-label="Last response"></pre></section>
</main>
<footer><div class="w"><a href="https://github.com/dply-io/workerkit">workerkit &middot; open source</a></div></footer>
<script>
const NEEDS="needs a Hyperdrive config for binding DB: a connection string for a PostgreSQL database (workerkit reads CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_DB; deployed, PUT /workers/<name>/hyperdrive/DB).";
const $=(s)=>document.querySelector(s);
const esc=(s)=>String(s).replace(/[&<>"']/g,(c)=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
const enc=(k)=>k.split("/").map(encodeURIComponent).join("/");
async function call(method,path,body,headers){
  headers=headers||{};
  const has=body!==undefined&&body!==null;
  const bodyNote=!has?"":typeof body==="string"?"\\n\\n"+body:"\\n\\n("+(body.size||0)+" bytes, "+(body.type||"binary")+")";
  $("#req").textContent=method+" "+path+Object.entries(headers).map(([k,v])=>"\\n"+k+": "+v).join("")+bodyNote;
  $("#res").textContent="...";
  let r,text;
  try{r=await fetch(path,{method:method,headers:headers,body:has?body:undefined});text=await r.text();}
  catch(e){$("#res").textContent="network error: "+e.message;return null;}
  let shown=text;try{shown=JSON.stringify(JSON.parse(text),null,2);}catch(e){}
  const hs=[...r.headers].filter(([k])=>/^(x-|content-type|content-length|content-range|etag|cache-control|location)/.test(k)).map(([k,v])=>k+": "+v).join("\\n");
  $("#res").textContent=r.status+" "+(r.statusText||"")+(r.redirected?"   (followed a redirect to "+r.url+")":"")+(hs?"\\n"+hs:"")+"\\n\\n"+shown.slice(0,6000)+(r.status>=500&&typeof NEEDS==="string"&&NEEDS?"\\n\\n-> "+NEEDS:"");
  let json;try{json=JSON.parse(text)}catch(e){}
  return {ok:r.ok,status:r.status,text:text,json:json,headers:r.headers};
}
async function load(){const r=await call("GET","/notes");if(!r||!Array.isArray(r.json))return;
  $("#rows").innerHTML=r.json.length?r.json.map((n)=>'<tr><td class="mono">'+esc(n.id)+'</td><td>'+esc(n.text)+'</td></tr>').join(""):'<tr><td colspan="2" class="muted">No rows yet.</td></tr>';}
$("#info").onclick=()=>call("GET","/",null,{accept:"application/json"});
$("#nf").onsubmit=async(e)=>{e.preventDefault();const r=await call("POST","/notes",JSON.stringify({text:$("#text").value}),{"content-type":"application/json"});if(r&&r.ok)load();};
$("#reload").onclick=load;
</script><script>(function(){var h=location.hostname;if(h.slice(-21)!==".workers.base.dply.io")return;var a=document.createElement("a");a.href="https://base.dply.io/demos";a.innerHTML="&larr; All demos";a.style.cssText="display:block;padding:9px 16px;background:#0d0e10;border-bottom:1px solid #1f2226;color:#c6ff3d;font:500 13px/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;text-decoration:none";document.body.insertBefore(a,document.body.firstChild)})();</script></body></html>
`;
const HTML = { headers: { "content-type": "text/html; charset=utf-8" } };

// GET / (asking for JSON) -> server version and the Hyperdrive binding's fields (never the password);
// POST /notes {"text": "..."} -> insert; GET /notes -> the table. A browser asking for HTML gets the demo page.

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/" && (req.headers.get("accept") ?? "").includes("text/html")) return new Response(PAGE, HTML);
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
