// The demo bridge: the generic bridge plus what the bindings need to have something to talk to:
// a queue consumer (logs to LOG), a Durable Object (Counter), and a
// Workflow (Order). Bundle with: node workers/js/bundle.mjs php-bindings/bridge
import { DurableObject, WorkflowEntrypoint } from "cloudflare:workers";
import { bridge } from "../../../../bridge/bridge.js";

export default {
  fetch: bridge,
  async queue(batch, env) {
    for (const m of batch.messages) { await env.LOG.put(`job:${m.body?.run ?? "-"}:${m.id}`, JSON.stringify(m.body), { expirationTtl: 3600 }); m.ack(); }
  },
};

export class Counter extends DurableObject {
  async fetch() { return Response.json({ n: await this.hit() }); }
  async hit(by = 1) {
    const n = ((await this.ctx.storage.get("n")) ?? 0) + by;
    await this.ctx.storage.put("n", n);
    return n;
  }
}

export class Order extends WorkflowEntrypoint {
  async run(event, step) {
    const total = await step.do("price", async () => event.payload.items.reduce((n, i) => n + i.price * i.qty, 0));
    await step.sleep("settle", "1 second");
    return { total };
  }
}
