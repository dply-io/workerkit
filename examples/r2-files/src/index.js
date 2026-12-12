// The demo page served at GET /.
const PAGE = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>r2-files · workerkit demo</title><link rel="icon" href="data:,"><style>:root{--bg:#08090a;--card:#0d0e10;--fg:#ececef;--muted:#8a8f99;--border:#1f2226;--edge:#343840;--signal:#c6ff3d;--on:#0a0b08;--warn:#ffb224;--danger:#ff6b5e;--ring:#c6ff3d;--sans:ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;--mono:ui-monospace,Menlo,Consolas,monospace}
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
<header><div class="w"><p class="tag">workerkit demo &middot; r2-files</p><h1>Files in R2</h1><p class="lead">Upload, list, preview, download and delete files in an object bucket.</p><p class="chips" aria-label="Bindings used"><span>R2 bucket FILES</span></p></div></header>
<main class="w">
<section class="panel" aria-labelledby="h-what"><h2 id="h-what">What this shows</h2><p>R2 stores whole files (&ldquo;objects&rdquo;) by key, like a folder tree without folders. This demo uploads the file you pick straight into the bucket, lists the bucket (two keys per page, with optional &ldquo;folders&rdquo;), reads the first bytes with an HTTP <code>Range</code> request, downloads the whole file, and deletes it.</p><p>Choose a file, give it a key (a path such as <code>photos/cat.jpg</code> works) and press Upload.</p></section>
<section class="panel" aria-labelledby="h-u"><h2 id="h-u">Upload</h2>
<form id="uf"><div class="row"><div class="f grow"><label for="file">File</label><input id="file" type="file" required></div>
<div class="f grow"><label for="key">Key (optional, defaults to the file name)</label><input id="key" autocomplete="off" placeholder="demo/hello.txt"></div>
<button type="submit">Upload</button></div></form>
<div class="row"><button type="button" class="ghost" id="mp">Multipart upload demo (5 MiB + tail)</button></div></section>
<section class="panel" aria-labelledby="h-l"><h2 id="h-l">Bucket</h2>
<form id="lf"><div class="row"><div class="f"><label for="prefix">Prefix</label><input id="prefix" autocomplete="off" placeholder="demo/"></div>
<div class="f"><label for="dl">Group by</label><select id="dl"><option value="">nothing (flat list)</option><option value="/">folders ( / )</option></select></div>
<button type="submit" class="ghost">List</button></div></form>
<ul class="items" id="list"><li class="muted">Press &ldquo;List&rdquo;.</li></ul>
<div class="row"><button type="button" class="ghost" id="more" hidden>Load more</button></div></section>
<section class="panel" aria-labelledby="h-io"><h2 id="h-io">Request and response</h2>
<pre id="req" aria-label="Last request">No request yet. Use a button above.</pre>
<pre id="res" aria-live="polite" aria-label="Last response"></pre></section>
</main>
<footer><div class="w"><a href="https://github.com/dply-io/workerkit">workerkit &middot; open source</a></div></footer>
<script>
const NEEDS="needs an S3 endpoint for R2 (set R2_S3_ENDPOINT, R2_S3_ACCESS_KEY, R2_S3_SECRET_KEY and R2_S3_BUCKET; see docs/workers/r2.md).";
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
function item(label,html){const li=document.createElement("li");li.innerHTML='<span class="mono">'+label+'</span><span class="row">'+html+'</span>';$("#list").append(li);}
async function load(append){
  const p=new URLSearchParams();if($("#prefix").value)p.set("prefix",$("#prefix").value);if($("#dl").value)p.set("delimiter",$("#dl").value);if(append&&cursor)p.set("cursor",cursor);
  const r=await call("GET","/list?"+p);if(!r||!r.json||!r.json.keys)return;
  if(!append)$("#list").innerHTML="";
  for(const f of r.json.prefixes||[])item(esc(f)+' <span class="pill">folder</span>','<button type="button" class="ghost" data-p="'+esc(f)+'">Open</button>');
  for(const k of r.json.keys)item(esc(k),'<button type="button" class="ghost" data-peek="'+esc(k)+'">Peek 64 bytes</button><a class="pill" href="/f/'+esc(enc(k))+'" download="'+esc(k.split("/").pop())+'">Download</a><button type="button" class="ghost danger" data-d="'+esc(k)+'">Delete</button>');
  if(!append&&!$("#list").children.length)$("#list").innerHTML='<li class="muted">Bucket is empty.</li>';
  cursor=r.json.truncated?r.json.cursor:null;$("#more").hidden=!cursor;
}
$("#uf").onsubmit=async(e)=>{e.preventDefault();const f=$("#file").files[0];if(!f)return;const key=$("#key").value||f.name;
  const r=await call("PUT","/f/"+enc(key),f,{"content-type":f.type||"application/octet-stream"});if(r&&r.ok)load(false);};
$("#mp").onclick=async()=>{const r=await call("POST","/multipart/demo/big.bin");if(r&&r.ok)load(false);};
$("#lf").onsubmit=(e)=>{e.preventDefault();load(false);};
$("#more").onclick=()=>load(true);
$("#list").onclick=async(e)=>{const b=e.target.closest("button");if(!b)return;
  if(b.dataset.p){$("#prefix").value=b.dataset.p;load(false);}
  if(b.dataset.peek)await call("GET","/f/"+enc(b.dataset.peek),null,{range:"bytes=0-63"});
  if(b.dataset.d){const r=await call("DELETE","/f/"+enc(b.dataset.d));if(r&&r.ok)load(false);}};
</script><script>(function(){var h=location.hostname;if(h.slice(-21)!==".workers.base.dply.io")return;var a=document.createElement("a");a.href="https://base.dply.io/demos";a.innerHTML="&larr; All demos";a.style.cssText="display:block;padding:9px 16px;background:#0d0e10;border-bottom:1px solid #1f2226;color:#c6ff3d;font:500 13px/1.2 ui-monospace,SFMono-Regular,Menlo,monospace;text-decoration:none";document.body.insertBefore(a,document.body.firstChild)})();</script></body></html>
`;
const HTML = { headers: { "content-type": "text/html; charset=utf-8" } };

// PUT /f/<key> (body), GET /f/<key> (Range works), HEAD /f/<key>, DELETE /f/<key>,
// GET /list?prefix=&delimiter=&cursor=, POST /multipart/<key> (a 5 MiB part + a tail)
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response(PAGE, HTML);
    const url = new URL(req.url);
    const key = decodeURIComponent(url.pathname.split("/").slice(2).join("/"));
    if (url.pathname.startsWith("/f/")) {
      if (req.method === "PUT") {
        const o = await env.FILES.put(key, req.body, {
          httpMetadata: { contentType: req.headers.get("content-type") ?? "application/octet-stream" },
          customMetadata: { by: "r2-files" },
        });
        return Response.json({ key: o.key, size: o.size, etag: o.etag });
      }
      if (req.method === "HEAD") {
        const o = await env.FILES.head(key);
        return o ? new Response(null, { headers: { "content-length": String(o.size), etag: o.httpEtag } }) : new Response(null, { status: 404 });
      }
      if (req.method === "GET") {
        const o = await env.FILES.get(key, { range: req.headers });
        if (!o) return new Response("not found\n", { status: 404 });
        const h = new Headers();
        o.writeHttpMetadata(h);
        h.set("etag", o.httpEtag);
        return new Response(o.body, { headers: h, status: req.headers.has("range") ? 206 : 200 });
      }
      if (req.method === "DELETE") {
        await env.FILES.delete(key);
        return new Response("deleted\n");
      }
    }
    if (url.pathname === "/list") {
      const l = await env.FILES.list({
        prefix: url.searchParams.get("prefix") ?? undefined,
        delimiter: url.searchParams.get("delimiter") ?? undefined,
        cursor: url.searchParams.get("cursor") ?? undefined,
        limit: 2,
      });
      return Response.json({ keys: l.objects.map((o) => o.key), prefixes: l.delimitedPrefixes, truncated: l.truncated, cursor: l.cursor });
    }
    if (url.pathname.startsWith("/multipart/") && req.method === "POST") {
      const up = await env.FILES.createMultipartUpload(key);
      const p1 = await up.uploadPart(1, new Uint8Array(5 * 1024 * 1024).fill(97));
      const p2 = await up.uploadPart(2, new TextEncoder().encode("tail"));
      const o = await up.complete([p1, p2]);
      return Response.json({ size: o.size, etag: o.etag });
    }
    return new Response("not found\n", { status: 404 });
  },
};
