import { WorkflowEntrypoint } from "cloudflare:workers";
import { NonRetryableError } from "cloudflare:workflows";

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
