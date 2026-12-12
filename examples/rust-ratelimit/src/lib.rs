// GET /?key=alice -> 200 until the key's third request in the window, then 429.
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let key = req.url()?.query_pairs().find(|(k, _)| k == "key").map(|(_, v)| v.into_owned()).unwrap_or("anonymous".into());
    if env.rate_limiter("LIMITER")?.limit(key.clone()).await?.success {
        Response::ok(format!("ok for {key}\n"))
    } else {
        Ok(Response::error(format!("rate limited: {key}\n"), 429)?)
    }
}
