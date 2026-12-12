// Files in ./public are served by the host without waking this worker; everything else lands here.
// /api/hello answers itself, /from-assets shows env.assets("ASSETS").fetch().
use serde_json::json;
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    match req.path().as_str() {
        "/api/hello" => Response::from_json(&json!({ "hello": "from the Rust worker" })),
        "/from-assets" => {
            let mut res = env.assets("ASSETS")?.fetch_request(Request::new("http://assets/about", Method::Get)?).await?;
            let html = res.text().await?;
            let title = html.split("<title>").nth(1).and_then(|s| s.split("</title>").next()).unwrap_or("");
            Response::ok(format!("the worker fetched /about from its assets: {}, {} bytes, title \"{title}\"\n", res.status_code(), html.len()))
        }
        _ => Response::error("worker: not found", 404),
    }
}
