// GET /chat?q=... -> Ai::run text generation; GET /embed?q=a,b -> embeddings.
// (Streaming: Ai::run_bytes returns a ByteStream you can hand to Response::from_stream.)
use serde_json::{json, Value};
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let url = req.url()?;
    let q = url.query_pairs().find(|(k, _)| k == "q").map(|(_, v)| v.into_owned()).unwrap_or("hello".into());
    let ai = env.ai("AI")?;
    match url.path() {
        "/chat" => {
            let out: Value = ai
                .run("@cf/meta/llama-3.1-8b-instruct", json!({
                    "messages": [{ "role": "system", "content": "be brief" }, { "role": "user", "content": q }],
                    "max_tokens": 64,
                }))
                .await?;
            Response::from_json(&out)
        }
        "/embed" => {
            let out: Value = ai.run("@cf/baai/bge-base-en-v1.5", json!({ "text": q.split(',').collect::<Vec<_>>() })).await?;
            Response::from_json(&out)
        }
        _ => Response::error("not found", 404),
    }
}
