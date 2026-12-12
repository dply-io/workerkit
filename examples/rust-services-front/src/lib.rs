// GET /fetch -> BACK.fetch (typed Fetcher), /add -> RPC add, /boom -> an error thrown across the binding.
// workers-rs has no RPC client, so RPC goes through js-sys: the service binding is a JS object with the methods.
use js_sys::{Function, Promise, Reflect};
use serde_json::json;
use wasm_bindgen_futures::JsFuture;
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    match req.path().as_str() {
        "/fetch" => env.service("BACK")?.fetch("http://back/some/path", None).await,
        "/add" | "/boom" => {
            let back = Reflect::get(&env, &"BACK".into())?;
            let method = &req.path()[1..];
            let f: Function = Reflect::get(&back, &method.into())?.into();
            let call = if method == "add" { f.call2(&back, &2.into(), &40.into()) } else { f.call0(&back) };
            match JsFuture::from(Promise::from(call?)).await {
                Ok(v) => Response::from_json(&json!({ "sum": v.as_f64() })),
                Err(e) => Response::ok(format!("caught: {}\n", Reflect::get(&e, &"message".into())?.as_string().unwrap_or_default())),
            }
        }
        _ => Response::error("not found", 404),
    }
}
