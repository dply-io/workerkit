// The demo page served at GET /.
const PAGE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>kv-notes · workerkit demo</title><link rel="icon" href="data:,"><style>:root{--bg:#08090a;--card:#0d0e10;--fg:#ececef;--muted:#8a8f99;--border:#1f2226;--edge:#343840;--signal:#c6ff3d;--on:#0a0b08;--warn:#ffb224;--danger:#ff6b5e;--ring:#c6ff3d;--sans:ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;--mono:ui-monospace,Menlo,Consolas,monospace}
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
<header><div class="w"><p class="tag">workerkit demo &middot; kv-notes</p><h1>Notes on KV</h1><p class="lead">Write, read, list and delete small notes in a key-value store.</p><p class="chips" aria-label="Bindings used"><span>KV namespace NOTES</span></p></div></header>
<main class="w">
<section class="panel" aria-labelledby="h-what"><h2 id="h-what">What this shows</h2><p>KV is a global key-value store: you put a value under a key and read it back later from any request. This demo stores each note as a key, keeps the time it was saved as metadata, and lets notes expire after an hour (<code>expirationTtl</code>).</p><p>Save a note, list them, view one, delete one. Listing returns two keys per page on purpose, so you can see how cursors work: press &ldquo;Load more&rdquo;.</p></section>
<section class="panel" aria-labelledby="h-w"><h2 id="h-w">Write a note</h2>
<form id="wf"><div class="row"><div class="f"><label for="id">Note id</label><input id="id" required pattern="[A-Za-z0-9_.\\-]+" value="shopping" autocomplete="off"></div>
<div class="f grow"><label for="text">Text</label><input id="text" required value="milk, eggs, coffee" autocomplete="off"></div>
<button type="submit">Save note</button></div></form></section>
<section class="panel" aria-labelledby="h-l"><h2 id="h-l">Notes</h2>
<form id="lf"><div class="row"><div class="f"><label for="prefix">Id starts with</label><input id="prefix" autocomplete="off"></div><button type="submit" class="ghost">List notes</button></div></form>
<ul class="items" id="list"><li class="muted">Press &ldquo;List notes&rdquo;.</li></ul>
<div class="row"><button type="button" class="ghost" id="more" hidden>Load more</button></div></section>
<section class="panel" aria-labelledby="h-io"><h2 id="h-io">Request and response</h2>
<pre id="req" aria-label="Last request">No request yet. Use a button above.</pre>
<pre id="res" aria-live="polite" aria-label="Last response"></pre></section>
</main>
<footer><div class="w"><a href="https://github.com/dply-io/workerkit">workerkit &middot; open source</a></div></footer>
<script>
const NEEDS="needs a KV backend (VALKEY_ADDR, or the in-memory default under workerkit dev).";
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
let cursor=null;
async function load(append){
  const p=new URLSearchParams();if($("#prefix").value)p.set("prefix",$("#prefix").value);if(append&&cursor)p.set("cursor",cursor);
  const r=await call("GET","/notes?"+p);if(!r||!r.json||!r.json.keys)return;
  if(!append)$("#list").innerHTML="";
  for(const k of r.json.keys){const li=document.createElement("li");const at=k.metadata&&k.metadata.at?new Date(k.metadata.at).toLocaleTimeString():"";
    li.innerHTML='<span class="mono">'+esc(k.name)+' <span class="muted">'+esc(at)+'</span></span><span class="row"><button type="button" class="ghost" data-v="'+esc(k.name)+'">View</button><button type="button" class="ghost danger" data-d="'+esc(k.name)+'">Delete</button></span>';
    $("#list").append(li);}
  if(!append&&!r.json.keys.length)$("#list").innerHTML='<li class="muted">No notes.</li>';
  cursor=r.json.list_complete?null:r.json.cursor;$("#more").hidden=!cursor;
}
$("#wf").onsubmit=async(e)=>{e.preventDefault();const r=await call("PUT","/notes/"+encodeURIComponent($("#id").value),$("#text").value,{"content-type":"text/plain"});if(r&&r.ok)load(false);};
$("#lf").onsubmit=(e)=>{e.preventDefault();load(false);};
$("#more").onclick=()=>load(true);
$("#list").onclick=async(e)=>{const b=e.target.closest("button");if(!b)return;
  if(b.dataset.v)await call("GET","/notes/"+encodeURIComponent(b.dataset.v));
  if(b.dataset.d){const r=await call("DELETE","/notes/"+encodeURIComponent(b.dataset.d));if(r&&r.ok)load(false);}};
</script><script>(function(){var h=location.hostname;if(h.slice(-21)!==".workers.base.dply.io")return;var a=document.createElement("a");a.href="https://base.dply.io/demos";a.innerHTML="&larr; All demos";a.style.cssText="display:block;padding:9px 16px;background:#0d0e10;border-bottom:1px solid #1f2226;color:#c6ff3d;font:500 13px/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;text-decoration:none";document.body.insertBefore(a,document.body.firstChild)})();</script></body></html>
`;
const HTML = { headers: { "content-type": "text/html; charset=utf-8" } };

// PUT /notes/<id> (body = text), GET /notes/<id>, DELETE /notes/<id>, GET /notes?prefix=a&cursor=...
export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/") return new Response(PAGE, HTML);
    const id = url.pathname.match(/^\/notes\/(.+)$/)?.[1];
    if (id && req.method === "PUT") {
      await env.NOTES.put(id, await req.text(), { metadata: { at: Date.now() }, expirationTtl: 3600 });
      return new Response("ok\n");
    }
    if (id && req.method === "GET") {
      const { value, metadata } = await env.NOTES.getWithMetadata(id);
      return value === null ? new Response("not found\n", { status: 404 }) : Response.json({ value, metadata });
    }
    if (id && req.method === "DELETE") {
      await env.NOTES.delete(id);
      return new Response("ok\n");
    }
    if (url.pathname === "/notes") {
      const list = await env.NOTES.list({ prefix: url.searchParams.get("prefix") ?? "", cursor: url.searchParams.get("cursor") ?? undefined, limit: 2 });
      return Response.json(list);
    }
    return new Response("not found\n", { status: 404 });
  },
};
