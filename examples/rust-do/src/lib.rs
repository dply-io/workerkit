// One Counter object per name, with SQLite storage (a #[durable_object] class):
//   GET /hit/<name>        -> increments and returns the count
//   GET /alarm/<name>?in=2 -> sets an alarm that many seconds out
//   GET /state/<name>      -> {count, fired}
//   GET /ws/<name>         -> WebSocket (hibernation API): echoes, prefixed with the count
//   GET /facet/<name>      -> bumps the Child facet inside that Counter, {facetCount, count}
use serde::Deserialize;
use serde_json::json;
use js_sys::{Function, Object, Reflect};
use wasm_bindgen::prelude::*;
use wasm_bindgen_futures::JsFuture;
use worker::*;

#[durable_object]
pub struct Counter {
    state: State,
}

#[derive(Deserialize)]
struct Row { v: i64 }

// A facet: a Durable Object class that runs inside a Counter, with its own SQLite database.
#[durable_object]
pub struct Child {
    state: State,
}

impl DurableObject for Child {
    fn new(state: State, _env: Env) -> Self {
        state.storage().sql().exec("CREATE TABLE IF NOT EXISTS n (v INTEGER)", None).unwrap();
        Self { state }
    }

    async fn fetch(&self, _req: Request) -> Result<Response> {
        let sql = self.state.storage().sql();
        sql.exec("INSERT INTO n VALUES (1)", None)?;
        let rows: Vec<Row> = sql.exec("SELECT COUNT(*) AS v FROM n", None)?.to_array()?;
        Response::from_json(&json!({ "facetCount": rows.first().map(|r| r.v).unwrap_or(0) }))
    }
}

// workers-rs has no facets API, so reach ctx.facets through the state's JS object:
// ctx.facets.get("kid", () => ({ class: ctx.exports.Child })).fetch(url)
async fn facet_fetch(state: &State, name: &str) -> std::result::Result<String, JsValue> {
    let ctx: &JsValue = state.as_raw().as_ref();
    let class = Reflect::get(&Reflect::get(ctx, &"exports".into())?, &"Child".into())?;
    let opts = Object::new();
    Reflect::set(&opts, &"class".into(), &class)?;
    let start = Closure::<dyn Fn() -> JsValue>::new(move || opts.clone().into());
    let facets = Reflect::get(ctx, &"facets".into())?;
    let get: Function = Reflect::get(&facets, &"get".into())?.into();
    let stub = get.call2(&facets, &name.into(), start.as_ref())?;
    let fetch: Function = Reflect::get(&stub, &"fetch".into())?.into();
    let res = JsFuture::from(js_sys::Promise::from(fetch.call1(&stub, &"http://facet/bump".into())?)).await?;
    let text: Function = Reflect::get(&res, &"text".into())?.into();
    Ok(JsFuture::from(js_sys::Promise::from(text.call0(&res)?)).await?.as_string().unwrap_or_default())
}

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
        if url_path.starts_with("/facet") {
            let body = facet_fetch(&self.state, "kid").await?;
            let mut j: serde_json::Value = serde_json::from_str(&body).map_err(|e| Error::RustError(e.to_string()))?;
            j["count"] = json!(self.get("count")?);
            return Response::from_json(&j);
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
        return Response::error("use /hit|alarm|state|facet|ws/<name>", 404);
    };
    env.durable_object("COUNTER")?.get_by_name(name)?.fetch_with_request(req).await
}
