import { WorkflowEntrypoint } from "cloudflare:workers";
import { NonRetryableError } from "cloudflare:workflows";

// A workflow: steps are durable (a finished step is not run again when the workflow resumes),
// it sleeps without holding a worker awake, retries a flaky step, and waits for an event.
export class OrderFlow extends WorkflowEntrypoint {
  async run(event, step) {
    const total = await step.do("price the order", async () => {
      await count(this.env, "ran:price");
      return event.payload.items.reduce((n, i) => n + i.price * i.qty, 0);
    });
    const charge = await step.do("charge the card", { retries: { limit: 3, delay: "1 second", backoff: "constant" } }, async (ctx) => {
      await count(this.env, "ran:charge");
      if (ctx.attempt < 3) throw new Error(`card processor busy (attempt ${ctx.attempt})`);
      return { ok: true, total, attempts: ctx.attempt };
    });
    await step.sleep("let the bank settle", "3 seconds");
    const approval = await step.waitForEvent("wait for approval", { type: "approval", timeout: "1 minute" });
    if (!approval.payload.approved) throw new NonRetryableError("order rejected");
    await step.do("ship", async () => {
      await count(this.env, "ran:ship");
    });
    return { orderId: event.instanceId, charge, approvedBy: approval.payload.by };
  }
}

const count = async (env, k) => env.LOG.put(k, String(Number((await env.LOG.get(k)) ?? 0) + 1));

export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("workflow-demo: an example dply base worker.\n\nA workflow: steps are durable (a finished step is not run again when the workflow resumes),\nit sleeps without holding a worker awake, retries a flaky step, and waits for an event.\n");
    const url = new URL(req.url);
    if (url.pathname === "/start") {
      const inst = await env.ORDER.create({ id: "demo-" + Date.now(), params: { items: [{ price: 5, qty: 2 }, { price: 3, qty: 1 }] } });
      return Response.json({ id: inst.id });
    }
    const id = url.searchParams.get("id");
    if (url.pathname === "/status") return Response.json(await (await env.ORDER.get(id)).status());
    if (url.pathname === "/approve") {
      await (await env.ORDER.get(id)).sendEvent({ type: "approval", payload: { approved: url.searchParams.get("no") === null, by: "tom" } });
      return new Response("sent\n");
    }
    if (url.pathname === "/log") {
      const out = {};
      for (const k of (await env.LOG.list()).keys) out[k.name] = await env.LOG.get(k.name);
      return Response.json(out);
    }
    return new Response("not found\n", { status: 404 });
  },
};
