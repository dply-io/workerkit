export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/events") return env.CONSUMER.fetch("http://consumer/"); // what tail-consumer recorded
    console.log("handling", url.pathname);
    console.warn("a warning", { path: url.pathname });
    if (url.pathname === "/boom") throw new Error("something broke");
    return new Response("ok\n");
  },
};
