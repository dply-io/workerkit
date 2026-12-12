// A customer worker for the dispatch demo: reached by name through the bridge's DISPATCH namespace.
export default { fetch: (req) => new Response(`hello from a customer worker: ${new URL(req.url).pathname}\n`) };
