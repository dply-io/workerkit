// The "back" worker: a fetch handler, plus RPC methods. In workers-rs an RPC method is a plain #[wasm_bindgen]
// function: worker-build adds every export to the WorkerEntrypoint class it generates.
use wasm_bindgen::prelude::*;
use worker::*;

#[wasm_bindgen]
pub fn add(a: f64, b: f64) -> f64 { a + b }

#[wasm_bindgen]
pub fn boom() -> std::result::Result<(), JsError> { Err(JsError::new("boom from rs-svc-back")) }

#[event(fetch)]
async fn fetch(req: Request, _env: Env, _ctx: Context) -> Result<Response> {
    Response::ok(format!("back says hi to {}\n", req.path()))
}
