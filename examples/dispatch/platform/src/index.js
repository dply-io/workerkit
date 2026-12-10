// A tiny platform: /<customer>/... runs that customer's own worker. Customers' workers are ordinary
// workers deployed as customers--<name>.
export default {
  async fetch(req, env) {
    const [, customer, ...rest] = new URL(req.url).pathname.split("/");
    if (!customer) return new Response("use /<customer>/...\n", { status: 404 });
    try {
      const worker = env.DISPATCHER.get(customer);
      return await worker.fetch(new Request("http://customer/" + rest.join("/"), req));
    } catch (e) {
      return new Response(`${e.message}\n`, { status: 404 });
    }
  },
};
