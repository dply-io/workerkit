export default { fetch(req) { return new Response("hello from bob, you asked for " + new URL(req.url).pathname + "\n") } };
