// The service the bridge's BACK binding points at: fetch echoes the request, RPC adds.
import { WorkerEntrypoint } from "cloudflare:workers";

export default class extends WorkerEntrypoint {
  async fetch(req) {
    const u = new URL(req.url);
    return Response.json({ method: req.method, path: u.pathname, query: u.search, body: await req.text(), header: req.headers.get("x-demo") });
  }
  add(a, b) { return a + b; }
  greet(name) { return `hello, ${name}`; }
}
