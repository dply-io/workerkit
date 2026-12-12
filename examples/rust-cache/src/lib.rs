// GET /slow?n=1 -> a "slow origin" answer cached 60 s in the default cache; GET /named?n=1 -> the same in
// caches.open("mine"); DELETE /slow?n=1 -> cache.delete.
use std::sync::atomic::{AtomicU32, Ordering::SeqCst};
use worker::*;

static ORIGIN_CALLS: AtomicU32 = AtomicU32::new(0); // lives as long as the worker process stays awake

#[event(fetch)]
async fn fetch(req: Request, _env: Env, ctx: Context) -> Result<Response> {
    let url = req.url()?;
    let named = url.path() == "/named";
    let open = move || async move { if named { Cache::open("mine".into()).await } else { Cache::default() } };
    let cache = open().await;
    let key = format!("{}/slow?{}", url.origin().ascii_serialization(), url.query().unwrap_or(""));
    if req.method() == Method::Delete {
        return Response::ok(format!("{:?}", cache.delete(&key, true).await?));
    }
    if let Some(mut hit) = cache.get(&key, true).await? {
        let mut r = Response::ok(hit.text().await?)?;
        r.headers_mut().set("x-source", "cache")?;
        r.headers_mut().set("x-origin-calls", &ORIGIN_CALLS.load(SeqCst).to_string())?;
        return Ok(r);
    }
    let calls = ORIGIN_CALLS.fetch_add(1, SeqCst) + 1;
    let n = url.query_pairs().find(|(k, _)| k == "n").map(|(_, v)| v.into_owned()).unwrap_or_default();
    let body = format!("computed n={n} at {}\n", Date::now().to_string());
    let mut stored = Response::ok(&body)?;
    stored.headers_mut().set("cache-control", "public, max-age=60")?;
    let k = key.clone();
    ctx.wait_until(async move { let _ = open().await.put(&k, stored).await; });
    let mut r = Response::ok(body)?;
    r.headers_mut().set("x-source", "origin")?;
    r.headers_mut().set("x-origin-calls", &calls.to_string())?;
    Ok(r)
}
