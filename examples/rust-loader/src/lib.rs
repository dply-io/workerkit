// Worker Loader from Rust (no typed API in workers-rs, so the binding is driven through js-sys):
// GET /?x=21 loads a tiny worker from source, with no network, and calls it. GET /hello and GET /net are the
// loader-sandbox demo: two fixed scripts, the second tries fetch() and is blocked.
use js_sys::{Function, Reflect, JSON};
use wasm_bindgen::{prelude::*, JsCast};
use worker::*;

const CODE: &str = "export default { fetch(req) { return new Response(String(Number(new URL(req.url).searchParams.get('x')) * 2)); } }";

const HELLO: &str = "export default { fetch() { return new Response('hello from a sandbox'); } }";
const NET: &str = "export default { async fetch() { try { await fetch('https://example.com/'); return new Response('reached the internet'); } catch (e) { return new Response('blocked: ' + e.message); } } }";

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let (id, code) = match req.path().as_str() {
        "/hello" => ("hello-v1", HELLO),
        "/net" => ("net-v1", NET),
        _ => ("doubler-v1", CODE),
    };
    let loader = Reflect::get(&env, &"LOADER".into())?;
    let opts = JSON::parse(&serde_json::json!({
        "compatibilityDate": "2025-01-01",
        "mainModule": "main.js",
        "modules": { "main.js": code },
        "globalOutbound": null, // the loaded code gets no network
    }).to_string())?;
    let make = Closure::once_into_js(move || opts);
    let worker = Reflect::get(&loader, &"get".into())?.dyn_into::<Function>()?.call2(&loader, &id.into(), &make)?;
    let entry = Reflect::get(&worker, &"getEntrypoint".into())?.dyn_into::<Function>()?.call0(&worker)?;
    let fetcher: Fetcher = entry.unchecked_into();
    fetcher.fetch(req.url()?.to_string(), None).await
}
