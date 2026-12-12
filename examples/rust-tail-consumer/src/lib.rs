// A Tail Worker in Rust. workers-rs has no #[event(tail)], but worker-build installs every
// #[wasm_bindgen] function the crate exports as a method of the default entrypoint, so an
// exported `tail` is the tail handler: workerd calls it with the array of trace events.
//   GET / -> the events seen so far, as JSON: [{script, outcome, url, logs}]
// The events live in this isolate's memory (no binding reaches an exported fn); a restart empties them.
use std::cell::RefCell;
use wasm_bindgen::prelude::*;
use worker::*;

thread_local! { static SEEN: RefCell<Vec<serde_json::Value>> = RefCell::new(Vec::new()); }

#[wasm_bindgen]
pub fn tail(events: JsValue) -> std::result::Result<(), JsValue> {
    let events: Vec<serde_json::Value> = serde_json::from_str(&String::from(js_sys::JSON::stringify(&events)?)).map_err(|e| JsValue::from_str(&e.to_string()))?;
    SEEN.with(|s| s.borrow_mut().extend(events.iter().map(|e| serde_json::json!({
        "script": e["scriptName"],
        "outcome": e["outcome"],
        "url": e["event"]["request"]["url"],
        "logs": e["logs"].as_array().map(|l| l.iter().map(|x| x["message"].to_string()).collect::<Vec<_>>()).unwrap_or_default(),
    }))));
    Ok(())
}

#[event(fetch)]
async fn fetch(_req: Request, _env: Env, _ctx: Context) -> Result<Response> {
    Response::from_json(&SEEN.with(|s| s.borrow().clone()))
}
