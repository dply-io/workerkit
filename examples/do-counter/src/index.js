// One Counter object per name, with SQLite storage:
//   GET /hit/<name>       -> increments and returns the count
//   GET /alarm/<name>?in=2 -> sets an alarm that many seconds out
//   GET /state/<name>     -> {count, fired}
//   GET /ws/<name>        -> WebSocket (hibernation API): echoes, prefixed with the count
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
    if (url.pathname.startsWith("/ws")) {
      const pair = new WebSocketPair();
      this.state.acceptWebSocket(pair[1]);
      return new Response(null, { status: 101, webSocket: pair[0] });
    }
    return new Response("not found\n", { status: 404 });
  }
  async alarm() {
    this.bump("fired");
  }
  async webSocketMessage(ws, msg) {
    ws.send(`${this.bump("count")}: ${msg}`);
  }
}

export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("do-counter: an example dply base worker.\n\nOne Counter object per name, with SQLite storage:\nGET /hit/<name>       -> increments and returns the count\nGET /alarm/<name>?in=2 -> sets an alarm that many seconds out\nGET /state/<name>     -> {count, fired}\nGET /ws/<name>        -> WebSocket (hibernation API): echoes, prefixed with the count\n");
    const [, op, name] = new URL(req.url).pathname.split("/");
    if (!name) return new Response("use /hit|alarm|state|ws/<name>\n", { status: 404 });
    return env.COUNTER.get(env.COUNTER.idFromName(name)).fetch(req);
  },
};
