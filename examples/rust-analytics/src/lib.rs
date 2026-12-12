// GET /page/<name> records a data point and answers at once: write_data_point does not wait.
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let url = req.url()?;
    let page = url.path().split('/').nth(2).filter(|s| !s.is_empty()).unwrap_or("home").to_string();
    let from = url.query_pairs().find(|(k, _)| k == "from").map(|(_, v)| v.into_owned()).unwrap_or("direct".into());
    let ua = req.headers().get("user-agent")?.unwrap_or("unknown".into());
    AnalyticsEngineDataPointBuilder::new()
        .indexes([page.as_str()])
        .add_blob(ua.as_str())
        .add_blob(from.as_str())
        .add_double(1.0)
        .add_double(0.0)
        .write_to(&env.analytics_engine("HITS")?)?;
    Response::ok(format!("counted {page}\n"))
}
