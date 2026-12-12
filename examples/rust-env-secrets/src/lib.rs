// Variables, a secret (its length only, never the value) and version metadata.
use serde_json::json;
use worker::*;

#[event(fetch)]
async fn fetch(_req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let v: WorkerVersionMetadata = env.get_binding("VERSION")?;
    Response::from_json(&json!({
        "greeting": env.var("GREETING")?.to_string(),
        "features": env.var("FEATURES")?.to_string().split(',').collect::<Vec<_>>(),
        "apiKeyLength": env.secret("API_KEY").ok().map(|s| s.to_string().len()),
        "version": { "id": v.id(), "tag": v.tag(), "timestamp": v.timestamp() },
    }))
}
