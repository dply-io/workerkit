// POST /send {"n":1} or {"n":1,"fail":true} -> JOBS.send; POST /batch -> send_batch of three; GET /log -> what the
// consumers did (kept in KV). fail=true is retried once and then lands in the "dead" queue, consumed here too.
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use worker::*;

#[derive(Serialize, Deserialize)]
struct Job { n: u32, #[serde(default)] fail: bool }

#[event(fetch)]
async fn fetch(mut req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let jobs = env.queue("JOBS")?;
    match (req.method(), req.path().as_str()) {
        (Method::Post, "/send") => {
            jobs.send(req.json::<Job>().await?).await?;
            Response::ok("queued\n")
        }
        (Method::Post, "/batch") => {
            let m = |n| MessageBuilder::new(Job { n, fail: false });
            jobs.send_batch(vec![m(10).build(), m(11).build(), m(12).delay_seconds(2).build()]).await?;
            Response::ok("queued 3\n")
        }
        (Method::Get, "/log") => {
            let log = env.kv("LOG")?;
            let mut out = serde_json::Map::new();
            for k in log.list().execute().await?.keys {
                out.insert(k.name.clone(), Value::String(log.get(&k.name).text().await?.unwrap_or_default()));
            }
            Response::from_json(&out)
        }
        _ => Response::error("not found", 404),
    }
}

#[event(queue)]
async fn queue(batch: MessageBatch<Job>, env: Env, _ctx: Context) -> Result<()> {
    let log = env.kv("LOG")?;
    let size = batch.messages()?.len();
    for msg in batch.messages()? {
        let Job { n, fail } = *msg.body();
        if batch.queue() == "dead" {
            log.put(&format!("dead:{n}"), json!({ "attempts": msg.attempts() }).to_string())?.execute().await?;
            msg.ack();
        } else if fail {
            log.put(&format!("failed-attempt:{n}:{}", msg.attempts()), "retrying")?.execute().await?;
            msg.retry();
        } else {
            log.put(&format!("done:{n}"), json!({ "attempts": msg.attempts(), "batchSize": size }).to_string())?.execute().await?;
            msg.ack();
        }
    }
    Ok(())
}
