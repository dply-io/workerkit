// The secret is never returned: the answer is its length and a SHA-256 fingerprint (first 8 hex chars).
use serde_json::json;
use worker::*;

#[event(fetch)]
async fn fetch(_req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let key = env.secret_store("STRIPE_KEY")?.get().await?.ok_or("secret missing")?;
    let digest = wasm_bindgen_futures::JsFuture::from(
        web_sys_digest(key.as_bytes())?
    ).await.map_err(Error::from)?;
    let hex: String = js_sys::Uint8Array::new(&digest).to_vec().iter().map(|b| format!("{b:02x}")).collect();
    Response::from_json(&json!({ "binding": "STRIPE_KEY", "length": key.len(), "hash_prefix": &hex[..8] }))
}

// crypto.subtle.digest through js-sys: workers-rs has no hashing helper, and a Worker has no web-sys here.
fn web_sys_digest(data: &[u8]) -> Result<js_sys::Promise> {
    let crypto = js_sys::Reflect::get(&js_sys::global(), &"crypto".into())?;
    let subtle = js_sys::Reflect::get(&crypto, &"subtle".into())?;
    let f: js_sys::Function = js_sys::Reflect::get(&subtle, &"digest".into())?.into();
    Ok(f.call2(&subtle, &"SHA-256".into(), &js_sys::Uint8Array::from(data))?.into())
}
