// GET /?key=alice -> 200 until the key's third request in the window, then 429.
export default {
  async fetch(req, env) {
    // a browser navigating to / gets the demo page; any other client (curl, fetch) gets the API
    if (req.method === "GET" && new URL(req.url).pathname === "/" && (req.headers.get("accept") ?? "").includes("text/html")) return env.ASSETS.fetch(req);
    const key = new URL(req.url).searchParams.get("key") ?? req.headers.get("cf-connecting-ip") ?? "anonymous";
    const { success } = await env.LIMITER.limit({ key });
    return forBrowser(req, success ? new Response(`ok for ${key}\n`) : new Response(`rate limited: ${key}\n`, { status: 429 }), "ratelimit-api");
  },
};

// A browser asking for HTML gets the answer in a small page with a link back to the demo list; other clients get it unchanged.
async function forBrowser(req, res, name) {
  if (!(req.headers.get("accept") ?? "").includes("text/html")) return res;
  const text = (await res.text()).replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[c]);
  const page = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${name} · workerkit demo</title><style>body{margin:0;background:#0b0c0a;color:#e8eae3;font:14px/1.6 ui-sans-serif,system-ui,sans-serif}a{color:#c6ff3d}nav{padding:9px 16px;background:#0d0e10;border-bottom:1px solid #1f2226;font:500 13px ui-monospace,Menlo,monospace}nav a{text-decoration:none}main{max-width:720px;margin:0 auto;padding:32px 20px}pre{background:#11130f;border:1px solid #23261f;padding:14px;white-space:pre-wrap;word-break:break-word;font:13px/1.5 ui-monospace,Menlo,monospace}p{color:#8b9085}</style></head><body><nav><a href="https://base.dply.io/demos">&larr; All demos</a></nav><main><h1>${name}</h1><p>${res.status} (a browser sees this page; curl and fetch get the plain answer)</p><pre>${text}</pre></main></body></html>`;
  return new Response(page, { status: res.status, headers: { "content-type": "text/html; charset=utf-8" } });
}
