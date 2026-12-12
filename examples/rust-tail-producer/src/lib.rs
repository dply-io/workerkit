// Every invocation of this worker is reported to tail-consumer's tail() handler (the JS tail example).
// workers-rs cannot be the consumer: it has no #[event(tail)]. Producing events needs nothing special.
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, _env: Env, _ctx: Context) -> Result<Response> {
    console_log!("rust producer saw {}", req.path());
    if req.path() == "/boom" {
        return Err("boom".into());
    }
    Response::ok("produced\n")
}
