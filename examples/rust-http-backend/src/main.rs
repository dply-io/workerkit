//! A Rust HTTP backend that keeps its state in a workerkit actor (the `actors-chat` example).
//!
//!   GET  /rooms/:room/messages    -> the room's history (actor action `history`)
//!   POST /rooms/:room/messages    {"who":"ann","text":"hi"}  -> the stored message (action `say`)
//!
//!   GET  /                       -> a demo page that uses the two routes above
//!
//! The backend itself is stateless: restart it and the rooms are still there.
//! Env: WORKERKIT_URL (default http://actors-chat.localhost:8787), WORKERKIT_TOKEN, PORT (default 3000).

use serde_json::{json, Value};
use std::io::Read;
use std::thread;
use tiny_http::{Header, Method, Request, Response, Server};
use workerkit_actors::{Client, Error};

fn reply(req: Request, status: u16, body: Value) {
    let h = Header::from_bytes("content-type", "application/json").unwrap();
    let _ = req.respond(Response::from_string(body.to_string()).with_status_code(status).with_header(h));
}

const PAGE: &str = include_str!("../page.html");

fn handle(client: &Client, mut req: Request) {
    let path = req.url().to_string();
    if path == "/" && req.method() == &Method::Get {
        let h = Header::from_bytes("content-type", "text/html; charset=utf-8").unwrap();
        let _ = req.respond(Response::from_string(PAGE).with_header(h));
        return;
    }
    let parts: Vec<&str> = path.trim_matches('/').split('/').collect();
    let ["rooms", room, "messages"] = parts.as_slice() else { return reply(req, 404, json!({"error": "not found"})) };
    let room = client.actor("chat").get_or_create([*room]);
    let result = match req.method() {
        Method::Get => room.action("history", [json!(50)]),
        Method::Post => {
            let mut raw = vec![];
            let _ = req.as_reader().take(1 << 20).read_to_end(&mut raw); // 1 MiB cap
            match serde_json::from_slice::<Value>(&raw) {
                Ok(b) if b["who"].is_string() && b["text"].is_string() => room.action("say", [b["who"].clone(), b["text"].clone()]),
                _ => return reply(req, 400, json!({"error": "want {\"who\":..., \"text\":...}"})),
            }
        }
        _ => return reply(req, 405, json!({"error": "method not allowed"})),
    };
    match result {
        Ok(v) => reply(req, 200, v),
        Err(Error::Actor { code, message, .. }) => reply(req, 400, json!({"error": code, "message": message})),
        Err(e) => reply(req, 502, json!({"error": e.to_string()})),
    }
}

fn main() {
    let url = std::env::var("WORKERKIT_URL").unwrap_or_else(|_| "http://actors-chat.localhost:8787".into());
    let port = std::env::var("PORT").unwrap_or_else(|_| "3000".into());
    let mut client = Client::new(&url);
    if let Ok(t) = std::env::var("WORKERKIT_TOKEN") {
        client = client.with_token(t);
    }
    let server = Server::http(format!("127.0.0.1:{port}")).expect("bind");
    eprintln!("listening on http://127.0.0.1:{port}, actors at {url}");
    for req in server.incoming_requests() {
        let c = client.clone();
        thread::spawn(move || handle(&c, req));
    }
}
