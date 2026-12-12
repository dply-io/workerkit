export class Counter {
  constructor(state, env) {
    this.state = state;
    this.sql = state.storage.sql;
    this.sql.exec("CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v INTEGER)");
  }
  bump(k) {
    this.sql.exec("INSERT INTO kv (k, v) VALUES (?, 1) ON CONFLICT(k) DO UPDATE SET v = v + 1", k);
    return this.sql.exec("SELECT v FROM kv WHERE k = ?", k).one().v;
  }
  get(k) {
    return this.sql.exec("SELECT v FROM kv WHERE k = ?", k).toArray()[0]?.v ?? 0;
  }
  async fetch(req) {
    const url = new URL(req.url);
    if (url.pathname.startsWith("/hit")) return Response.json({ count: this.bump("count") });
    if (url.pathname.startsWith("/alarm")) {
      await this.state.storage.setAlarm(Date.now() + Number(url.searchParams.get("in") ?? 2) * 1000);
      return new Response("alarm set\n");
    }
    if (url.pathname.startsWith("/state")) return Response.json({ count: this.get("count"), fired: this.get("fired") });
    return new Response("not found\n", { status: 404 });
  }
  async alarm() {
    this.bump("fired");
  }
}
