// scheduled() records every run in KV; GET / lists them. The host wakes the worker at each matching minute.
use worker::*;

#[event(scheduled)]
async fn scheduled(event: ScheduledEvent, env: Env, _ctx: ScheduleContext) {
    let at = Date::new(DateInit::Millis(event.schedule() as u64)).to_string();
    let _ = env.kv("TICKS").unwrap().put(&format!("{}@{at}", event.cron()), "ran").unwrap().execute().await;
}

#[event(fetch)]
async fn fetch(_req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let keys = env.kv("TICKS")?.list().execute().await?.keys;
    Response::from_json(&keys.into_iter().map(|k| k.name).collect::<Vec<_>>())
}
