// The Browser Rendering binding has no typed API in workers-rs: it is a Fetcher. GET / acquires a session,
// opens its DevTools WebSocket and asks the browser for its version over CDP.
use futures_util::StreamExt;
use serde_json::{json, Value};
use wasm_bindgen::JsCast;
use worker::*;

#[event(fetch)]
async fn fetch(_req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let raw = js_sys::Reflect::get(&env, &"BROWSER".into())?;
    let browser: Fetcher = raw.unchecked_into(); // the class name is not "Fetcher", so no get_binding type check
    let mut acquired = browser.fetch("http://browser/v1/acquire", None).await?;
    let session = acquired.json::<Value>().await?["sessionId"].as_str().unwrap_or_default().to_string();

    let headers = Headers::new();
    headers.set("Upgrade", "websocket")?;
    let mut init = RequestInit::new();
    init.with_headers(headers);
    let res = browser.fetch(format!("http://browser/v1/connectDevtools?browser_session={session}"), Some(init)).await?;
    let ws = res.websocket().ok_or("no websocket")?;
    ws.accept()?;
    let mut events = ws.events()?;
    ws.send_with_str(json!({ "id": 1, "method": "Browser.getVersion" }).to_string())?;
    while let Some(ev) = events.next().await {
        if let WebsocketEvent::Message(m) = ev? {
            let v: Value = serde_json::from_str(&m.text().unwrap_or_default())?;
            if v["id"] == 1 {
                ws.close(None, None::<String>)?;
                return Response::from_json(&json!({ "session": session, "product": v["result"]["product"] }));
            }
        }
    }
    Response::error("no answer", 502)
}
