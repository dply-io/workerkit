export default {
  async fetch(req) {
    const url = new URL(req.url);
    console.log("handling", url.pathname);
    console.warn("a warning", { path: url.pathname });
    if (url.pathname === "/boom") throw new Error("something broke");
    return new Response("ok\n");
  },
};
