// A tiny platform: /<customer>/... runs that customer's own worker (customers--<name>, e.g. the JS dispatch example's).
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let url = req.url()?;
    let mut parts = url.path().trim_start_matches('/').splitn(2, '/');
    let Some(customer) = parts.next().filter(|c| !c.is_empty()) else { return Response::error("use /<customer>/...", 404) };
    let rest = parts.next().unwrap_or("");
    match env.dynamic_dispatcher("DISPATCHER")?.get(customer)?.fetch(format!("http://customer/{rest}"), None).await {
        Ok(r) => Ok(r),
        Err(e) => Response::error(format!("{e}"), 404),
    }
}
