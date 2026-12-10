export default { fetch(req) { return new Response("hello from acme, you asked for " + new URL(req.url).pathname + "\n") } };
