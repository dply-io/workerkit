// A Workflow from Rust. workers-rs has no typed Workflows API, so both halves use JS values:
// the class below is a wasm-bindgen export that workerd calls as a WorkflowEntrypoint (run(event, step)),
// and the binding env.ORDER is driven through js-sys (create, get, status).
//   GET /start[?wait=1] -> a new instance (wait=1 pauses on step.waitForEvent until /approve); GET /status?id=...
//   GET /approve?id=... -> instance.sendEvent({type: "approve", payload: {by: "ann"}})
use js_sys::{Function, Object, Promise, Reflect};
use serde_json::json;
use wasm_bindgen::prelude::*;
use wasm_bindgen_futures::JsFuture;
use worker::*;

#[wasm_bindgen]
pub struct OrderFlow { env: JsValue }

#[wasm_bindgen]
impl OrderFlow {
    #[wasm_bindgen(constructor)]
    pub fn new(_ctx: JsValue, env: JsValue) -> OrderFlow { OrderFlow { env } }

    pub async fn run(&self, event: JsValue, step: JsValue) -> std::result::Result<JsValue, JsValue> {
        let total = step_do(&step, "price the order", {
            let items = Reflect::get(&Reflect::get(&event, &"payload".into())?, &"total".into())?;
            move || items.clone()
        }).await?;
        let payload = Reflect::get(&event, &"payload".into())?;
        let approved = if Reflect::get(&payload, &"wait".into())?.is_truthy() {
            let opts = Object::new();
            Reflect::set(&opts, &"type".into(), &"approve".into())?;
            Reflect::set(&opts, &"timeout".into(), &"1 minute".into())?;
            let wait: Function = Reflect::get(&step, &"waitForEvent".into())?.into();
            let ev = JsFuture::from(Promise::from(wait.call2(&step, &"wait for approval".into(), &opts)?)).await?;
            Reflect::get(&Reflect::get(&ev, &"payload".into())?, &"by".into())?
        } else { JsValue::NULL };
        let sleep: Function = Reflect::get(&step, &"sleep".into())?.into();
        JsFuture::from(Promise::from(sleep.call2(&step, &"let it settle".into(), &"2 seconds".into())?)).await?;
        let shipped = step_do(&step, "ship", || "shipped".into()).await?;
        let out = Object::new();
        Reflect::set(&out, &"total".into(), &total)?;
        Reflect::set(&out, &"result".into(), &shipped)?;
        Reflect::set(&out, &"approvedBy".into(), &approved)?;
        let _ = &self.env;
        Ok(out.into())
    }
}

// step.do(name, async () => value)
async fn step_do(step: &JsValue, name: &str, f: impl Fn() -> JsValue + 'static) -> std::result::Result<JsValue, JsValue> {
    let cb = Closure::<dyn Fn() -> Promise>::new(move || Promise::resolve(&f()));
    let r = Reflect::get(step, &"do".into())?.dyn_into::<Function>()?.call2(step, &name.into(), cb.as_ref())?;
    JsFuture::from(Promise::from(r)).await
}

async fn call(binding: &JsValue, method: &str, arg: Option<JsValue>) -> Result<JsValue> {
    let f: Function = Reflect::get(binding, &method.into())?.into();
    let r = match arg { Some(a) => f.call1(binding, &a)?, None => f.call0(binding)? };
    Ok(JsFuture::from(Promise::from(r)).await?)
}

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let order: JsValue = Reflect::get(&env, &"ORDER".into())?;
    let url = req.url()?;
    match url.path() {
        "/start" => {
            let wait = url.query_pairs().any(|(k, _)| k == "wait");
            let opts = serde_wasm_bindgen_free(&json!({ "id": format!("rs-{}", Date::now().as_millis()), "params": { "total": 11, "wait": wait } }))?;
            let inst = call(&order, "create", Some(opts)).await?;
            Response::from_json(&json!({ "id": Reflect::get(&inst, &"id".into())?.as_string() }))
        }
        "/status" => {
            let id = url.query_pairs().find(|(k, _)| k == "id").map(|(_, v)| v.into_owned()).unwrap_or_default();
            let inst = call(&order, "get", Some(id.into())).await?;
            let st = call(&inst, "status", None).await?;
            Response::from_json(&serde_json::from_str::<serde_json::Value>(&String::from(js_sys::JSON::stringify(&st)?)).unwrap())
        }
        "/approve" => {
            let id = url.query_pairs().find(|(k, _)| k == "id").map(|(_, v)| v.into_owned()).unwrap_or_default();
            let inst = call(&order, "get", Some(id.into())).await?;
            call(&inst, "sendEvent", Some(serde_wasm_bindgen_free(&json!({ "type": "approve", "payload": { "by": "ann" } }))?)).await?;
            Response::ok("sent\n")
        }
        _ => Response::error("not found", 404),
    }
}

fn serde_wasm_bindgen_free(v: &serde_json::Value) -> Result<JsValue> {
    Ok(js_sys::JSON::parse(&v.to_string())?)
}
