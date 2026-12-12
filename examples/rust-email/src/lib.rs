// GET /simple -> a structured message through SendEmailBuilder; GET /raw -> an EmailMessage with hand-written MIME.
use serde_json::json;
use worker::*;

#[event(fetch)]
async fn fetch(req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let url = req.url()?;
    let q = |k: &str, d: &str| url.query_pairs().find(|(a, _)| a == k).map(|(_, v)| v.into_owned()).unwrap_or(d.into());
    let (to, subject, text) = (q("to", "you@example.org"), q("subject", "Hello from a worker"), q("text", "Sent by a Worker through the send_email binding."));
    if to.contains(|c: char| c.is_whitespace() || "<>,;".contains(c)) || subject.contains(['\r', '\n']) {
        return Response::error("bad to or subject", 400);
    }
    let email = env.send_email("EMAIL")?;
    let sent = match url.path() {
        "/simple" => {
            let msg = SendEmailBuilder::builder("hello@example.com", &to, &subject).text(&text).html(&format!("<p>{text}</p>")).build();
            email.send_with_builder(&msg).await
        }
        "/raw" => {
            let raw = format!("From: hello@example.com\r\nTo: {to}\r\nSubject: {subject}\r\nMessage-ID: <raw-{}@example.com>\r\n\r\n{text}\r\n", Date::now().as_millis());
            email.send(&EmailMessage::new("hello@example.com", &to, &raw).map_err(|e| Error::from(e))?).await
        }
        _ => return Response::error("not found", 404),
    };
    match sent {
        Ok(r) => Response::from_json(&json!({ "messageId": r.message_id() })),
        Err(e) => Response::error(format!("send failed: {e:?}"), 502),
    }
}
