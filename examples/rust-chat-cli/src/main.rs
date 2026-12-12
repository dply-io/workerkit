//! Drives the `actors-chat` example from Rust: an action over HTTP, then live events over a WebSocket.
//!
//!   rust-chat-cli [--url URL] [--token T] [--room lobby] COMMAND
//!     say WHO TEXT     post a message (action over HTTP)
//!     history [N]      print the last N messages (default 20)
//!     watch [SECS]     print messages as they arrive (default 10 s)
//!     chat WHO         history, then live: each stdin line is sent as a message over the socket
//!
//! URL defaults to $WORKERKIT_URL or http://actors-chat.localhost:8787; hosted is
//! https://actors.workers.base.dply.io/v1/<worker> with the project token in $WORKERKIT_TOKEN.

use serde_json::{json, Value};
use std::io::BufRead;
use std::time::Duration;
use workerkit_actors::Client;

fn line(m: &Value) -> String {
    format!("{}: {}", m["who"].as_str().unwrap_or("?"), m["text"].as_str().unwrap_or(""))
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut url = std::env::var("WORKERKIT_URL").unwrap_or_else(|_| "http://actors-chat.localhost:8787".into());
    let mut token = std::env::var("WORKERKIT_TOKEN").ok();
    let mut room = "lobby".to_string();
    let mut rest = vec![];
    let mut args = std::env::args().skip(1);
    while let Some(a) = args.next() {
        match a.as_str() {
            "--url" => url = args.next().ok_or("--url needs a value")?,
            "--token" => token = args.next(),
            "--room" => room = args.next().ok_or("--room needs a value")?,
            _ => rest.push(a),
        }
    }
    let mut client = Client::new(&url);
    if let Some(t) = token {
        client = client.with_token(t);
    }
    let room = client.actor("chat").get_or_create([room]);

    match rest.iter().map(String::as_str).collect::<Vec<_>>().as_slice() {
        ["say", who, text] => println!("{}", line(&room.action("say", [json!(who), json!(text)])?)),
        ["history"] | ["history", _] => {
            let n: u64 = rest.get(1).and_then(|n| n.parse().ok()).unwrap_or(20);
            for m in room.action("history", [json!(n)])?.as_array().into_iter().flatten() {
                println!("{}", line(m));
            }
        }
        ["watch"] | ["watch", _] => {
            let secs: u64 = rest.get(1).and_then(|n| n.parse().ok()).unwrap_or(10);
            let conn = room.connect(None)?;
            conn.on("message", |a| println!("{}", line(&a[0])));
            eprintln!("watching for {secs}s");
            std::thread::sleep(Duration::from_secs(secs));
        }
        ["chat", who] => {
            for m in room.action("history", [json!(20)])?.as_array().into_iter().flatten() {
                println!("{}", line(m));
            }
            let conn = room.connect(None)?;
            conn.on("message", |a| println!("{}", line(&a[0])));
            for l in std::io::stdin().lock().lines() {
                let l = l?;
                if !l.trim().is_empty() {
                    conn.action("say", [json!(who), json!(l)])?;
                }
            }
        }
        _ => {
            eprintln!("usage: rust-chat-cli [--url URL] [--token T] [--room R] say WHO TEXT | history [N] | watch [SECS] | chat WHO");
            std::process::exit(2);
        }
    }
    Ok(())
}
