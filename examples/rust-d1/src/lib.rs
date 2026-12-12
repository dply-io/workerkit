// POST /users {name}, GET /users, GET /users/<id>, DELETE /users/<id>, POST /batch (atomic), GET /fail (rolls back)
use serde::Deserialize;
use serde_json::{json, Value};
use worker::*;

#[derive(Deserialize)]
struct NewUser { name: String }

#[event(fetch)]
async fn fetch(mut req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let db = env.d1("DB")?;
    db.exec("CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)").await?;
    let path = req.path();
    let id = path.strip_prefix("/users/").and_then(|s| s.parse::<f64>().ok());
    match (req.method(), path.as_str()) {
        (Method::Post, "/users") => {
            let NewUser { name } = req.json().await?;
            let r = db.prepare("INSERT INTO users (name) VALUES (?1)").bind(&[name.into()])?.run().await?;
            let meta = r.meta()?.unwrap();
            Response::from_json(&json!({ "id": meta.last_row_id, "changes": meta.changes }))
        }
        (Method::Get, "/users") => {
            let rows: Vec<Value> = db.prepare("SELECT * FROM users ORDER BY id").all().await?.results()?;
            Response::from_json(&rows)
        }
        (Method::Delete, _) if id.is_some() => {
            let r = db.prepare("DELETE FROM users WHERE id = ?").bind(&[id.unwrap().into()])?.run().await?;
            Response::from_json(&json!({ "deleted": r.meta()?.unwrap().changes }))
        }
        (Method::Get, _) if id.is_some() => {
            match db.prepare("SELECT * FROM users WHERE id = ?").bind(&[id.unwrap().into()])?.first::<Value>(None).await? {
                Some(row) => Response::from_json(&row),
                None => Response::error("not found", 404),
            }
        }
        (Method::Post, "/batch") => {
            let res = db
                .batch(vec![
                    db.prepare("INSERT INTO users (name) VALUES (?)").bind(&["batch-a".into()])?,
                    db.prepare("INSERT INTO users (name) VALUES (?)").bind(&["batch-b".into()])?,
                    db.prepare("SELECT count(*) AS n FROM users"),
                ])
                .await?;
            let rows: Vec<Value> = res[2].results()?;
            Response::from_json(&json!({ "count": rows[0]["n"] }))
        }
        (Method::Get, "/fail") => {
            let r = db
                .batch(vec![
                    db.prepare("INSERT INTO users (name) VALUES ('ghost')"),
                    db.prepare("INSERT INTO missing VALUES (1)"),
                ])
                .await;
            let ghost: Value = db.prepare("SELECT count(*) AS n FROM users WHERE name = 'ghost'").first(None).await?.unwrap();
            Response::from_json(&json!({ "failed": r.is_err(), "ghostRows": ghost["n"] }))
        }
        _ => Response::error("not found", 404),
    }
}
