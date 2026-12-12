import { WorkerEntrypoint } from "cloudflare:workers";

// A named entrypoint: the caller's wrangler.toml gives it props (the sender) and an entrypoint name.
export class Mailer extends WorkerEntrypoint {
  async send(to, subject) {
    return `mail from ${this.ctx.props?.from ?? "nobody"} to ${to}: ${subject}`;
  }
}

export default {
  fetch: () => new Response("mw-notify: RPC only (entrypoint Mailer)\n"),
};
