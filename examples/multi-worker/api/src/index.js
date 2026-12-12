// Three workers: mw-api (this one) calls mw-store over RPC, queues tasks mw-store consumes, and runs a
// workflow whose last step calls mw-notify's named entrypoint.
//   POST /task {"n":4}  -> queue mw-tasks; GET /results -> STORE.results() (the consumer's work)
//   POST /order         -> starts the workflow; GET /order?id=... -> its status and output
import { WorkflowEntrypoint } from "cloudflare:workers";

export class Order extends WorkflowEntrypoint {
  async run(event, step) {
    const total = await step.do("price", async () => event.payload.qty * 5);
    await step.sleep("settle", "1 second");
    return step.do("notify", async () => ({ total, mail: await this.env.MAILER.send(event.payload.to, `order ${event.instanceId}: $${total}`) }));
  }
}

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/") return new Response("mw-api: see the comments in index.js\n");
    if (url.pathname === "/task" && req.method === "POST") { await env.TASKS.send(await req.json()); return new Response("queued\n"); }
    if (url.pathname === "/results") return Response.json(await env.STORE.results());
    if (url.pathname === "/order" && req.method === "POST") {
      const inst = await env.ORDER.create({ params: { qty: 3, to: "ann@example.com" } });
      return Response.json({ id: inst.id });
    }
    if (url.pathname === "/order") return Response.json(await (await env.ORDER.get(url.searchParams.get("id"))).status());
    return new Response("not found\n", { status: 404 });
  },
};
