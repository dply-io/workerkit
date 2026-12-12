// The demo page served at GET /.
const PAGE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>d1-users · workerkit demo</title><link rel="icon" href="data:,"><style>:root{--bg:#08090a;--card:#0d0e10;--fg:#ececef;--muted:#8a8f99;--border:#1f2226;--edge:#343840;--signal:#c6ff3d;--on:#0a0b08;--warn:#ffb224;--danger:#ff6b5e;--ring:#c6ff3d;--sans:ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;--mono:ui-monospace,Menlo,Consolas,monospace}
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
<header><div class="w"><p class="tag">workerkit demo &middot; d1-users</p><h1>A users table in D1</h1><p class="lead">SQL from a Worker: add, list, look up and delete rows in a SQLite database.</p><p class="chips" aria-label="Bindings used"><span>D1 database DB</span></p></div></header>
<main class="w">
<section class="panel" aria-labelledby="h-what"><h2 id="h-what">What this shows</h2><p>D1 is SQLite as a service. The Worker creates a <code>users</code> table if it is missing, then runs prepared statements with bound parameters (<code>?</code>), so a name is never pasted into SQL text.</p><p>Add a few users, delete one, then try the buttons at the bottom: <em>batch</em> inserts two rows in one atomic call, and <em>failing batch</em> shows that when the second statement fails the first is rolled back too (no &ldquo;ghost&rdquo; row is left).</p></section>
<section class="panel" aria-labelledby="h-a"><h2 id="h-a">Add a user</h2>
<form id="af"><div class="row"><div class="f grow"><label for="name">Name</label><input id="name" required value="Ada Lovelace" autocomplete="off"></div><button type="submit">Add user</button></div></form></section>
<section class="panel" aria-labelledby="h-u"><h2 id="h-u">Users</h2>
<div class="row" style="margin-top:0"><button type="button" class="ghost" id="reload">Reload</button><button type="button" class="ghost" id="raw">Raw rows</button></div>
<table><thead><tr><th scope="col">id</th><th scope="col">name</th><th scope="col"><span class="sr" style="position:absolute;left:-9999px">actions</span></th></tr></thead><tbody id="rows"><tr><td colspan="3" class="muted">Loading.</td></tr></tbody></table></section>
<section class="panel" aria-labelledby="h-b"><h2 id="h-b">Transactions</h2>
<p class="muted">Both run in one atomic <code>db.batch()</code>.</p>
<div class="row" style="margin-top:0"><button type="button" class="ghost" id="batch">Batch: insert two rows</button><button type="button" class="ghost" id="fail">Failing batch (rolls back)</button></div></section>
<section class="panel" aria-labelledby="h-io"><h2 id="h-io">Request and response</h2>
<pre id="req" aria-label="Last request">No request yet. Use a button above.</pre>
<pre id="res" aria-live="polite" aria-label="Last response"></pre></section>
</main>
<footer><div class="w"><a href="https://github.com/dply-io/workerkit">workerkit &middot; open source</a></div></footer>
<script>
const NEEDS="needs a libSQL sqld server for D1 (set D1_SQLD_URL and D1_SQLD_ADMIN_URL; see docs/workers/d1.md).";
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
async function load(){
  const r=await call("GET","/users");if(!r||!Array.isArray(r.json)){$("#rows").innerHTML='<tr><td colspan="3" class="muted">Could not load users.</td></tr>';return;}
  $("#rows").innerHTML=r.json.length?r.json.map((u)=>'<tr><td class="mono">'+u.id+'</td><td>'+esc(u.name)+'</td><td><button type="button" class="ghost danger" data-d="'+u.id+'">Delete</button></td></tr>').join(""):'<tr><td colspan="3" class="muted">No users yet.</td></tr>';
}
$("#af").onsubmit=async(e)=>{e.preventDefault();const r=await call("POST","/users",JSON.stringify({name:$("#name").value}),{"content-type":"application/json"});if(r&&r.ok)load();};
$("#reload").onclick=load;
$("#raw").onclick=()=>call("GET","/raw");
$("#batch").onclick=async()=>{await call("POST","/batch");};
$("#fail").onclick=()=>call("POST","/fail");
$("#rows").onclick=async(e)=>{const b=e.target.closest("button");if(b&&b.dataset.d){const r=await call("DELETE","/users/"+b.dataset.d);if(r&&r.ok)load();}};
load();
</script><script>(function(){var h=location.hostname;if(h.slice(-21)!==".workers.base.dply.io")return;var a=document.createElement("a");a.href="https://base.dply.io/demos";a.innerHTML="&larr; All demos";a.style.cssText="display:block;padding:9px 16px;background:#0d0e10;border-bottom:1px solid #1f2226;color:#c6ff3d;font:500 13px/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;text-decoration:none";document.body.insertBefore(a,document.body.firstChild)})();</script></body></html>
`;
const HTML = { headers: { "content-type": "text/html; charset=utf-8" } };

// POST /users {name}  -> insert (run), GET /users -> all, GET /users/<id> -> first, DELETE /users/<id>, GET /raw,
// POST /batch (two inserts atomically), POST /fail (a batch that rolls back)
export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/") return new Response(PAGE, HTML);
    await env.DB.exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)");
    if (url.pathname === "/users" && req.method === "POST") {
      const { name } = await req.json();
      const r = await env.DB.prepare("INSERT INTO users (name) VALUES (?1)").bind(name).run();
      return Response.json({ id: r.meta.last_row_id, changes: r.meta.changes });
    }
    if (url.pathname === "/users") {
      const { results } = await env.DB.prepare("SELECT * FROM users ORDER BY id").all();
      return Response.json(results);
    }
    const one = url.pathname.match(/^\/users\/(\d+)$/);
    if (one && req.method === "DELETE") {
      const r = await env.DB.prepare("DELETE FROM users WHERE id = ?").bind(Number(one[1])).run();
      return Response.json({ deleted: r.meta.changes });
    }
    if (one) {
      const row = await env.DB.prepare("SELECT * FROM users WHERE id = ?").bind(Number(one[1])).first();
      return row ? Response.json(row) : new Response("not found\n", { status: 404 });
    }
    if (url.pathname === "/raw") {
      return Response.json(await env.DB.prepare("SELECT id, name FROM users ORDER BY id").raw({ columnNames: true }));
    }
    if (url.pathname === "/batch") {
      const s = env.DB.prepare("INSERT INTO users (name) VALUES (?)");
      const res = await env.DB.batch([s.bind("batch-a"), s.bind("batch-b"), env.DB.prepare("SELECT count(*) AS n FROM users")]);
      return Response.json({ count: res[2].results[0].n });
    }
    if (url.pathname === "/fail") {
      try {
        await env.DB.batch([env.DB.prepare("INSERT INTO users (name) VALUES ('ghost')"), env.DB.prepare("INSERT INTO missing VALUES (1)")]);
      } catch (e) {
        const { n } = await env.DB.prepare("SELECT count(*) AS n FROM users WHERE name = 'ghost'").first();
        return Response.json({ error: String(e.message ?? e).slice(0, 80), ghostRows: n });
      }
    }
    return new Response("not found\n", { status: 404 });
  },
};
