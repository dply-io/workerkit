// One Counter object per name, with SQLite storage (a #[durable_object] class):
//   GET /hit/<name>        -> increments and returns the count
//   GET /alarm/<name>?in=2 -> sets an alarm that many seconds out
//   GET /state/<name>      -> {count, fired}
//   GET /ws/<name>         -> WebSocket (hibernation API): echoes, prefixed with the count
use serde::Deserialize;
use serde_json::json;
use worker::*;

#[durable_object]
pub struct Counter {
    state: State,
}

#[derive(Deserialize)]
struct Row { v: i64 }

impl Counter {
    fn bump(&self, k: &str) -> Result<i64> {
        let sql = self.state.storage().sql();
        sql.exec("INSERT INTO kv (k, v) VALUES (?, 1) ON CONFLICT(k) DO UPDATE SET v = v + 1", vec![k.into()])?;
        Ok(self.get(k)?)
    }
    fn get(&self, k: &str) -> Result<i64> {
        let rows: Vec<Row> = self.state.storage().sql().exec("SELECT v FROM kv WHERE k = ?", vec![k.into()])?.to_array()?;
        Ok(rows.first().map(|r| r.v).unwrap_or(0))
    }
}

impl DurableObject for Counter {
    fn new(state: State, _env: Env) -> Self {
        state.storage().sql().exec("CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v INTEGER)", None).unwrap();
        Self { state }
    }

    async fn fetch(&self, req: Request) -> Result<Response> {
        let url = req.url()?;
        let url_path = url.path();
        if url_path.starts_with("/hit") {
            return Response::from_json(&json!({ "count": self.bump("count")? }));
        }
        if url_path.starts_with("/alarm") {
            let secs: i64 = url.query_pairs().find(|(k, _)| k == "in").and_then(|(_, v)| v.parse().ok()).unwrap_or(2);
            self.state.storage().set_alarm(std::time::Duration::from_secs(secs as u64)).await?;
            return Response::ok("alarm set\n");
        }
        if url_path.starts_with("/state") {
            return Response::from_json(&json!({ "count": self.get("count")?, "fired": self.get("fired")? }));
        }
        if url_path.starts_with("/ws") {
            let pair = WebSocketPair::new()?;
            self.state.accept_web_socket(&pair.server);
            return Response::from_websocket(pair.client);
        }
        Response::error("not found", 404)
    }

    async fn alarm(&self) -> Result<Response> {
        self.bump("fired")?;
        Response::ok("fired")
    }

    async fn websocket_message(&self, ws: WebSocket, message: WebSocketIncomingMessage) -> Result<()> {
        if let WebSocketIncomingMessage::String(m) = message {
            ws.send_with_str(format!("{}: {m}", self.bump("count")?))?;
        }
        Ok(())
    }
}

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let url = req.url()?;
    let mut parts = url.path().split('/').skip(1);
    let (Some(_op), Some(name)) = (parts.next(), parts.next()) else {
        return Response::error("use /hit|alarm|state|ws/<name>", 404);
    };
    env.durable_object("COUNTER")?.get_by_name(name)?.fetch_with_request(req).await
}
