//! Client for workerkit actors, the same shape as the JS `@workerkit/actors/client`:
//!
//! ```no_run
//! use serde_json::json;
//! let client = workerkit_actors::Client::new("http://actors-chat.localhost:8787");
//! let room = client.actor("chat").get_or_create(["lobby"]);
//! let msg = room.action("say", [json!("ann"), json!("hi")]).unwrap();
//! let conn = room.connect(None).unwrap();
//! conn.on("message", |args| println!("{:?}", args));
//! ```
//!
//! Blocking and dependency-light (`ureq` + `tungstenite`, no async runtime). Hosted: pass
//! `https://actors.workers.base.dply.io/v1/<worker>` and [`Client::with_token`].

mod conn;
mod streams;

pub use conn::{Conn, Subscription};
pub use streams::{Data, Meta, Stream};

use serde::de::DeserializeOwned;
use serde_json::{json, Value};
use std::fmt;

/// What can go wrong. `Actor` is an error the actor (or the gateway) reported: its `code`
/// is e.g. `user_error`, `actor_not_found`, `action_not_found`, `unauthorized`.
#[derive(Debug, Clone, PartialEq)]
pub enum Error {
    Actor { code: String, message: String, metadata: Option<Value> },
    /// Could not reach the server, or it answered with something that is not the actor protocol.
    Transport(String),
    /// The connection was closed (`connection_lost` / `connection_closed` on the JS client).
    Closed(String),
}

impl Error {
    pub fn code(&self) -> &str {
        match self {
            Error::Actor { code, .. } => code,
            Error::Transport(_) => "transport",
            Error::Closed(c) => c,
        }
    }
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Error::Actor { code, message, .. } => write!(f, "{code}: {message}"),
            Error::Transport(m) => write!(f, "transport: {m}"),
            Error::Closed(c) => write!(f, "{c}: connection closed"),
        }
    }
}
impl std::error::Error for Error {}
pub type Result<T> = std::result::Result<T, Error>;

pub(crate) fn actor_error(e: &Value) -> Error {
    let s = |k: &str, d: &str| e.get(k).and_then(Value::as_str).unwrap_or(d).to_string();
    Error::Actor { code: s("code", "error"), message: s("message", "error"), metadata: e.get("metadata").cloned() }
}

/// JS `encodeURIComponent`.
pub(crate) fn enc(s: &str) -> String {
    let mut o = String::new();
    for b in s.bytes() {
        if b.is_ascii_alphanumeric() || b"-_.!~*'()".contains(&b) {
            o.push(b as char)
        } else {
            o.push_str(&format!("%{b:02X}"))
        }
    }
    o
}

/// An actor key: a list of strings. Accepts `"a"`, `["a", "b"]`, `vec![..]`, `()` (empty key).
pub trait IntoKey {
    fn into_key(self) -> Vec<String>;
}
impl IntoKey for () {
    fn into_key(self) -> Vec<String> { vec![] }
}
impl IntoKey for &str {
    fn into_key(self) -> Vec<String> { vec![self.to_string()] }
}
impl IntoKey for String {
    fn into_key(self) -> Vec<String> { vec![self] }
}
impl<S: ToString> IntoKey for Vec<S> {
    fn into_key(self) -> Vec<String> { self.iter().map(|s| s.to_string()).collect() }
}
impl<S: ToString, const N: usize> IntoKey for [S; N] {
    fn into_key(self) -> Vec<String> { self.iter().map(|s| s.to_string()).collect() }
}
impl<S: ToString> IntoKey for &[S] {
    fn into_key(self) -> Vec<String> { self.iter().map(|s| s.to_string()).collect() }
}

/// Entry point. Cheap to clone.
#[derive(Clone)]
pub struct Client {
    pub(crate) base: String,
    pub(crate) token: Option<String>,
    pub(crate) agent: ureq::Agent,
}

impl Client {
    /// `url` is the worker (`http://NAME.localhost:8787`) or, hosted, `https://<gateway>/v1/<worker>`.
    pub fn new(url: &str) -> Self {
        let agent: ureq::Agent = ureq::Agent::config_builder().http_status_as_error(false).build().into();
        Client { base: url.trim_end_matches('/').to_string(), token: None, agent }
    }

    /// A project token for the hosted gateway: sent as a Bearer header on HTTP and on the WebSocket upgrade.
    pub fn with_token(mut self, token: impl Into<String>) -> Self {
        self.token = Some(token.into());
        self
    }

    /// The actor namespace `name` (the key of `use` in the worker's `setup()`).
    pub fn actor(&self, name: &str) -> Namespace {
        Namespace { client: self.clone(), name: name.to_string() }
    }

    /// A [`Stream`] hosted by the `@workerkit/streams` actor `name` at `key`.
    pub fn stream(&self, name: &str, key: impl IntoKey) -> Stream {
        let url = format!("{}/actors/{}/{}/request/", self.base, enc(name), enc(&key_json(&key.into_key())));
        let headers = self.token.iter().map(|t| ("Authorization".to_string(), format!("Bearer {t}"))).collect();
        Stream::open_with(&url, headers, self.agent.clone())
    }
}

pub(crate) fn key_json(key: &[String]) -> String {
    serde_json::to_string(key).expect("strings serialize")
}

/// `client.actor("chat")`.
pub struct Namespace {
    client: Client,
    name: String,
}

impl Namespace {
    /// Creates the actor on first call (optionally with `input` for its `onCreate`).
    pub fn get_or_create(&self, key: impl IntoKey) -> Handle {
        self.handle(key.into_key(), None, true)
    }
    pub fn get_or_create_with_input(&self, key: impl IntoKey, input: Value) -> Handle {
        self.handle(key.into_key(), Some(input), true)
    }
    /// Never creates: the first call fails with `actor_not_found` if the actor does not exist.
    pub fn get(&self, key: impl IntoKey) -> Handle {
        self.handle(key.into_key(), None, false)
    }
    /// Same as `get_or_create`: an existing actor is simply returned.
    pub fn create(&self, key: impl IntoKey, input: Option<Value>) -> Handle {
        self.handle(key.into_key(), input, true)
    }
    fn handle(&self, key: Vec<String>, input: Option<Value>, create: bool) -> Handle {
        let root = format!("/actors/{}/{}", enc(&self.name), enc(&key_json(&key)));
        Handle { client: self.client.clone(), name: self.name.clone(), key, root, input, create }
    }
}

/// One actor, by name and key. Nothing is sent until the first call.
pub struct Handle {
    client: Client,
    pub name: String,
    pub key: Vec<String>,
    root: String,
    input: Option<Value>,
    create: bool,
}

impl Handle {
    fn post(&self, path: &str, body: Value) -> Result<Value> {
        let url = format!("{}{}{}", self.client.base, self.root, path);
        let mut req = self.client.agent.post(&url).header("content-type", "application/json");
        if let Some(t) = &self.client.token {
            req = req.header("authorization", &format!("Bearer {t}"));
        }
        let mut res = req.send(body.to_string().as_bytes()).map_err(|e| Error::Transport(e.to_string()))?;
        let status = res.status();
        let text = res.body_mut().read_to_string().map_err(|e| Error::Transport(e.to_string()))?;
        let j: Value = serde_json::from_str(&text).map_err(|_| Error::Transport(format!("HTTP {status}")))?;
        if j["ok"] == json!(true) {
            Ok(j.get("value").cloned().unwrap_or(Value::Null))
        } else {
            Err(actor_error(&j["error"]))
        }
    }

    /// Calls an action over HTTP: `room.action("say", [json!("ann"), json!("hi")])`.
    pub fn action(&self, name: &str, args: impl AsRef<[Value]>) -> Result<Value> {
        let body = json!({ "args": args.as_ref(), "input": self.input, "create": self.create });
        self.post(&format!("/action/{}", enc(name)), body)
    }

    /// `action`, with the result deserialized.
    pub fn action_as<T: DeserializeOwned>(&self, name: &str, args: impl AsRef<[Value]>) -> Result<T> {
        serde_json::from_value(self.action(name, args)?).map_err(|e| Error::Transport(e.to_string()))
    }

    /// Puts `body` on the actor's queue `queue`. With `wait_ms`, returns what the consumer passed
    /// to `complete()`; without, `null` once it is queued.
    pub fn send(&self, queue: &str, body: Value, wait_ms: Option<u64>) -> Result<Value> {
        self.post(&format!("/queue/{}", enc(queue)), json!({ "body": body, "wait": wait_ms }))
    }

    /// Opens a WebSocket: live events plus actions. `params` reaches the actor's `onBeforeConnect`.
    pub fn connect(&self, params: Option<Value>) -> Result<Conn> {
        let c = &self.client;
        let mut qs = vec![];
        if let Some(p) = params {
            qs.push(format!("params={}", enc(&p.to_string())));
        }
        let base = c.base.replacen("http", "ws", 1); // http->ws, https->wss
        let q = if qs.is_empty() { String::new() } else { format!("?{}", qs.join("&")) };
        Conn::open(format!("{base}{}/connect{q}", self.root), c.token.clone())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::{Read, Write};
    use std::net::TcpListener;

    /// One-shot HTTP server: answers the next request with `reply`, returns the request text.
    fn serve_once(reply: &'static str) -> (String, std::thread::JoinHandle<String>) {
        let l = TcpListener::bind("127.0.0.1:0").unwrap();
        let url = format!("http://{}", l.local_addr().unwrap());
        let h = std::thread::spawn(move || {
            let (mut s, _) = l.accept().unwrap();
            let mut buf = vec![0u8; 8192];
            let mut got = String::new();
            loop {
                let n = s.read(&mut buf).unwrap();
                got.push_str(&String::from_utf8_lossy(&buf[..n]));
                if let Some(i) = got.find("\r\n\r\n") {
                    let len = got[..i].to_lowercase().split("content-length: ").nth(1).map_or(0, |r| r.split("\r\n").next().unwrap().parse().unwrap());
                    if got.len() >= i + 4 + len { break; }
                }
            }
            let body = reply;
            write!(s, "HTTP/1.1 200 OK\r\ncontent-type: application/json\r\ncontent-length: {}\r\nconnection: close\r\n\r\n{body}", body.len()).unwrap();
            got
        });
        (url, h)
    }

    #[test]
    fn enc_matches_encode_uri_component() {
        assert_eq!(enc(r#"["a b","é"]"#), "%5B%22a%20b%22%2C%22%C3%A9%22%5D");
        assert_eq!(enc("a-_.!~*'()"), "a-_.!~*'()");
    }

    #[test]
    fn action_posts_args_and_token_and_returns_value() {
        let (url, h) = serve_once(r#"{"ok":true,"value":{"id":1}}"#);
        let c = Client::new(&url).with_token("tok");
        let v = c.actor("chat").get_or_create(["r"]).action("say", [json!("ann"), json!("hi")]).unwrap();
        assert_eq!(v, json!({"id": 1}));
        let req = h.join().unwrap();
        assert!(req.starts_with("POST /actors/chat/%5B%22r%22%5D/action/say HTTP/1.1"), "{req}");
        assert!(req.to_lowercase().contains("authorization: bearer tok"));
        assert!(req.ends_with(r#"{"args":["ann","hi"],"create":true,"input":null}"#), "{req}");
    }

    #[test]
    fn actor_errors_carry_code_and_message() {
        let (url, _h) = serve_once(r#"{"ok":false,"error":{"code":"actor_not_found","message":"nope","metadata":{"x":1}}}"#);
        let e = Client::new(&url).actor("chat").get("r").action("say", []).unwrap_err();
        assert_eq!(e, Error::Actor { code: "actor_not_found".into(), message: "nope".into(), metadata: Some(json!({"x": 1})) });
    }

    #[test]
    fn get_does_not_create_and_queue_sends_wait() {
        let (url, h) = serve_once(r#"{"ok":true,"value":7}"#);
        let a = Client::new(&url).actor("q").get(["k"]);
        assert_eq!(a.send("jobs", json!({"n": 1}), Some(500)).unwrap(), json!(7));
        assert!(h.join().unwrap().ends_with(r#"{"body":{"n":1},"wait":500}"#));
    }

    #[test]
    fn non_protocol_reply_is_a_transport_error() {
        let (url, _h) = serve_once("<html>");
        let e = Client::new(&url).actor("chat").get_or_create(()).action("x", []).unwrap_err();
        assert!(matches!(e, Error::Transport(_)));
    }
}
