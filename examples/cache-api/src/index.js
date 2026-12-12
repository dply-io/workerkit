// The demo page served at GET /.
const PAGE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>cache-api · workerkit demo</title><link rel="icon" href="data:,"><style>:root{--bg:#08090a;--card:#0d0e10;--fg:#ececef;--muted:#8a8f99;--border:#1f2226;--edge:#343840;--signal:#c6ff3d;--on:#0a0b08;--warn:#ffb224;--danger:#ff6b5e;--ring:#c6ff3d;--sans:ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;--mono:ui-monospace,Menlo,Consolas,monospace}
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
<header><div class="w"><p class="tag">workerkit demo &middot; cache-api</p><h1>The Cache API</h1><p class="lead">Store a response once, then serve it from cache until it expires or you evict it.</p><p class="chips" aria-label="Bindings used"><span>caches.default</span><span>caches.open("mine")</span></p></div></header>
<main class="w">
<section class="panel" aria-labelledby="h-what"><h2 id="h-what">What this shows</h2><p>The Cache API lets a Worker keep a finished <code>Response</code> and hand it back later without redoing the work. Here the &ldquo;slow origin&rdquo; is a function that stamps the time; its answer is cached for 60 seconds, keyed by the <code>n</code> you choose.</p><p>Press Fetch twice with the same <code>n</code>: the first is a <span class="pill warn">miss</span> (origin runs, the counter goes up), the second a <span class="pill ok">hit</span> (same timestamp, counter unchanged). Evict, and the next fetch is a miss again. Use a different <code>n</code>, or the named cache, and each has its own entry.</p></section>
<section class="panel" aria-labelledby="h-t"><h2 id="h-t">Try it</h2>
<form id="cf"><div class="row"><div class="f"><label for="n">Cache key (n)</label><input id="n" value="1" required autocomplete="off" style="width:9ch"></div>
<div class="f"><label for="c">Cache</label><select id="c"><option value="/slow">caches.default</option><option value="/named">caches.open("mine")</option></select></div>
<button type="submit">Fetch</button><button type="button" class="ghost danger" id="evict">Evict this entry</button></div></form>
<div class="stat"><div><span class="k">Last answer from</span><b id="src">&ndash;</b></div><div><span class="k">Origin calls so far</span><b id="calls">&ndash;</b></div></div>
<p class="mono" id="body" style="margin-top:12px;word-break:break-all"></p>
<h2 style="margin:18px 0 6px;color:var(--muted);font-weight:500">History</h2><ol id="log" class="muted" style="margin:0;padding-left:20px"></ol>
<p class="muted">The origin counter lives in the Worker's memory, so it restarts from 0 when the Worker has been asleep.</p></section>
<section class="panel" aria-labelledby="h-io"><h2 id="h-io">Request and response</h2>
<pre id="req" aria-label="Last request">No request yet. Use a button above.</pre>
<pre id="res" aria-live="polite" aria-label="Last response"></pre></section>
</main>
<footer><div class="w"><a href="https://github.com/dply-io/workerkit">workerkit &middot; open source</a></div></footer>
<script>
const NEEDS="needs the Cache API (workerd's cache service; not available on every host).";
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
function note(t){const li=document.createElement("li");li.textContent=t;$("#log").prepend(li);}
$("#cf").onsubmit=async(e)=>{e.preventDefault();const r=await call("GET",$("#c").value+"?n="+encodeURIComponent($("#n").value));if(!r||!r.ok)return;
  const hit=r.headers.get("x-source")==="cache";$("#src").textContent=hit?"cache (hit)":"origin (miss)";$("#calls").textContent=r.headers.get("x-origin-calls");$("#body").textContent=r.text.trim();
  note((hit?"HIT  ":"MISS ")+$("#c").value+"?n="+$("#n").value);};
$("#evict").onclick=async()=>{const r=await call("DELETE",$("#c").value+"?n="+encodeURIComponent($("#n").value));if(r)note("EVICT "+$("#c").value+"?n="+$("#n").value+" -> "+r.text.trim());};
</script><script>(function(){var h=location.hostname;if(h.slice(-21)!==".workers.base.dply.io")return;var a=document.createElement("a");a.href="https://base.dply.io/demos";a.innerHTML="&larr; All demos";a.style.cssText="display:block;padding:9px 16px;background:#0d0e10;border-bottom:1px solid #1f2226;color:#c6ff3d;font:500 13px/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;text-decoration:none";document.body.insertBefore(a,document.body.firstChild)})();</script></body></html>
`;
const HTML = { headers: { "content-type": "text/html; charset=utf-8" } };

// GET /slow?n=1 -> a "slow origin" response cached for 60 s in caches.default;
// GET /named -> the same through caches.open("mine"); DELETE /slow?n=1 -> cache.delete.
let originCalls = 0; // lives as long as the worker process stays awake

export default {
  async fetch(req, env, ctx) {
    const url = new URL(req.url);
    if (url.pathname === "/") return new Response(PAGE, HTML);
    const cache = url.pathname === "/named" ? await caches.open("mine") : caches.default;
    if (req.method === "DELETE") return new Response(String(await cache.delete(new Request(url.origin + "/slow" + url.search))));
    const key = new Request(url.origin + "/slow" + url.search);
    const hit = await cache.match(key);
    if (hit) return new Response(await hit.text(), { headers: { "x-source": "cache", "x-origin-calls": String(originCalls) } });
    originCalls++;
    const res = new Response(`computed n=${url.searchParams.get("n")} at ${new Date().toISOString()}\n`, { headers: { "cache-control": "public, max-age=60" } });
    ctx.waitUntil(cache.put(key, res.clone()));
    return new Response(await res.text(), { headers: { "x-source": "origin", "x-origin-calls": String(originCalls) } });
  },
};
