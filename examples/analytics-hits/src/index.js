// GET /page/<name> records a data point and answers at once: writeDataPoint does not wait.
// Read them back with SQL (see scripts/try-analytics.sh).
export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    const page = url.pathname.split("/")[2] ?? "home";
    const started = Date.now();
    env.HITS.writeDataPoint({
      indexes: [page],
      blobs: [req.headers.get("user-agent") ?? "unknown", url.searchParams.get("from") ?? "direct"],
      doubles: [1, Date.now() - started],
    });
    return new Response(`counted ${page}\n`);
  },
};
