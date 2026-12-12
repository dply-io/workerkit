// PUT /f/<key> (body), GET /f/<key>, HEAD /f/<key>, DELETE /f/<key>, GET /list?prefix=&delimiter=&cursor=
use serde_json::json;
use worker::*;

#[event(fetch)]
async fn fetch(mut req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let bucket = env.bucket("FILES")?;
    let url = req.url()?;
    let path = url.path().to_string();
    if let Some(key) = path.strip_prefix("/f/") {
        match req.method() {
            Method::Put => {
                let ct = req.headers().get("content-type")?.unwrap_or("application/octet-stream".into());
                let o = bucket
                    .put(key, req.bytes().await?)
                    .http_metadata(HttpMetadata { content_type: Some(ct), ..Default::default() })
                    .custom_metadata([("by".to_string(), "rust-r2".to_string())])
                    .execute()
                    .await?
                    .ok_or("put returned no object")?;
                return Response::from_json(&json!({ "key": o.key(), "size": o.size(), "etag": o.etag() }));
            }
            Method::Head => {
                return match bucket.head(key).await? {
                    Some(o) => {
                        let h = Headers::new();
                        h.set("content-length", &o.size().to_string())?;
                        h.set("etag", &o.http_etag())?;
                        Ok(Response::empty()?.with_headers(h))
                    }
                    None => Response::error("not found", 404),
                };
            }
            Method::Get => {
                let Some(o) = bucket.get(key).execute().await? else { return Response::error("not found", 404) };
                let h = Headers::new();
                o.write_http_metadata(h.clone())?;
                h.set("etag", &o.http_etag())?;
                let body = o.body().ok_or_else(|| Error::RustError("no body".into()))?;
                return Ok(Response::from_bytes(body.bytes().await?)?.with_headers(h));
            }
            Method::Delete => {
                bucket.delete(key).await?;
                return Response::ok("deleted\n");
            }
            _ => {}
        }
    }
    if path == "/list" {
        let q: std::collections::HashMap<_, _> = url.query_pairs().into_owned().collect();
        let mut l = bucket.list().limit(2);
        if let Some(p) = q.get("prefix") { l = l.prefix(p); }
        if let Some(d) = q.get("delimiter") { l = l.delimiter(d); }
        if let Some(c) = q.get("cursor") { l = l.cursor(c); }
        let l = l.execute().await?;
        return Response::from_json(&json!({
            "keys": l.objects().iter().map(|o| o.key()).collect::<Vec<_>>(),
            "prefixes": l.delimited_prefixes(),
            "truncated": l.truncated(),
            "cursor": l.cursor(),
        }));
    }
    Response::error("not found", 404)
}
