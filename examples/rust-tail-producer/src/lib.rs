// Every invocation of this worker is reported to tail-consumer's tail() handler (the JS tail example).
// The consumer can be the JS example or examples/rust-tail-consumer.
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, _env: Env, _ctx: Context) -> Result<Response> {
    console_log!("rust producer saw {}", req.path());
    if req.path() == "/boom" {
        return Err("boom".into());
    }
    Response::ok("produced\n")
}
