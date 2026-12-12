// GET /?url=https://example.com&image=1 -> the same for a page you choose; image=1 adds the PNG as base64.
// GET / -> opens a browser session through the binding, loads a page over the DevTools
// protocol, reads its title and takes a screenshot. Real apps use @cloudflare/puppeteer
// (puppeteer.launch(env.BROWSER)); this talks CDP by hand so it needs no npm package.
export default {
  async fetch(req, env) {
    // a browser navigating to / gets the demo page; any other client (curl, fetch) gets the API
    if (req.method === "GET" && new URL(req.url).pathname === "/" && (req.headers.get("accept") ?? "").includes("text/html")) return env.ASSETS.fetch(req);
    const q = new URL(req.url).searchParams;
    const target = q.get("url") ?? "data:text/html,<title>dply base browser</title><h1 style='color:teal'>Hello from a Worker</h1>";
    if (!/^(https?:|data:text\/html,)/.test(target)) return new Response("url must be http(s)\n", { status: 400 });
    const { sessionId } = await (await env.BROWSER.fetch("http://browser/v1/acquire")).json();
    const upgrade = await env.BROWSER.fetch(`http://browser/v1/connectDevtools?browser_session=${sessionId}`, { headers: { Upgrade: "websocket" } });
    const ws = upgrade.webSocket;
    ws.accept();
    let id = 0;
    const pending = new Map();
    const events = [];
    ws.addEventListener("message", (e) => {
      const m = JSON.parse(e.data);
      if (m.id && pending.has(m.id)) {
        pending.get(m.id)(m);
        pending.delete(m.id);
      } else if (m.method) events.push(m);
    });
    const send = (method, params = {}, sessionId) => new Promise((resolve, reject) => {
      const n = ++id;
      pending.set(n, (m) => (m.error ? reject(new Error(`${method}: ${m.error.message}`)) : resolve(m.result)));
      ws.send(JSON.stringify({ id: n, method, params, sessionId }));
    });
    try {
      const { targetId } = await send("Target.createTarget", { url: "about:blank" });
      const { sessionId: page } = await send("Target.attachToTarget", { targetId, flatten: true });
      await send("Page.enable", {}, page);
      await send("Page.navigate", { url: target }, page);
      for (let i = 0; i < 50 && !events.some((e) => e.method === "Page.loadEventFired"); i++) await new Promise((r) => setTimeout(r, 100));
      const title = (await send("Runtime.evaluate", { expression: "document.title" }, page)).result.value;
      const shot = await send("Page.captureScreenshot", { format: "png" }, page);
      return Response.json({ title, screenshotPngBytes: atob(shot.data).length, pngMagic: atob(shot.data).slice(1, 4), ...(q.get("image") && { png: shot.data }) });
    } finally {
      ws.close();
    }
  },
};
