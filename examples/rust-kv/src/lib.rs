// GET / counts requests in KV and greets with a variable, like kv-counter; GET /keys lists the keys.
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let kv = env.kv("KV")?;
    if req.path() == "/keys" {
        let keys = kv.list().execute().await?.keys;
        return Response::from_json(&keys.iter().map(|k| k.name.clone()).collect::<Vec<_>>());
    }
    let n: u64 = kv.get("hits").text().await?.and_then(|s| s.parse().ok()).unwrap_or(0) + 1;
    kv.put("hits", n.to_string())?.execute().await?;
    Response::ok(format!("{} {} (from Rust)\n", env.var("GREETING")?, n))
}
