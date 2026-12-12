// Worker Loader demo. GET /hello loads a tiny worker from a string and returns its answer; GET /net loads one that
// calls fetch() and reports that the network is blocked. Both scripts are fixed here: nothing a visitor sends is run.
const HELLO = "export default { fetch() { return new Response('hello from a sandbox'); } }";
const NET = "export default { async fetch() { try { await fetch('https://example.com/'); return new Response('reached the internet'); } catch (e) { return new Response('blocked: ' + e.message); } } }";
const SCRIPTS = { "/hello": ["hello-v1", HELLO], "/net": ["net-v1", NET] };

export default {
  async fetch(req, env) {
    const script = SCRIPTS[new URL(req.url).pathname];
    if (!script) return new Response("GET /hello runs a loaded worker; GET /net shows it has no network\n", { status: new URL(req.url).pathname === "/" ? 200 : 404 });
    const worker = env.LOADER.get(script[0], () => ({
      compatibilityDate: "2025-01-01",
      mainModule: "main.js",
      modules: { "main.js": script[1] },
      globalOutbound: null, // the loaded code gets no network
    }));
    return worker.getEntrypoint().fetch(req);
  },
};
