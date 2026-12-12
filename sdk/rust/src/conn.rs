//! WebSocket connection: events in, actions out, reconnect with backoff (250 ms doubling to 10 s)
//! and re-subscribe, like the JS client. One background thread owns the socket.

use crate::{actor_error, Error, Result};
use serde_json::{json, Value};
use std::collections::HashMap;
use std::io;
use std::net::TcpStream;
use std::sync::mpsc::{channel, Receiver, Sender, TryRecvError};
use std::sync::{Arc, Condvar, Mutex};
use std::thread;
use std::time::{Duration, Instant};
use tungstenite::client::IntoClientRequest;
use tungstenite::http::header::{HeaderValue, AUTHORIZATION};
use tungstenite::{stream::MaybeTlsStream, Message, WebSocket};

type EventCb = Arc<dyn Fn(&[Value]) + Send + Sync>;
type HookCb = Arc<dyn Fn() + Send + Sync>;
const ACTION_TIMEOUT: Duration = Duration::from_secs(30);

enum Cmd {
    Frame(String),
    Close,
}

#[derive(Default)]
struct State {
    listeners: HashMap<String, Vec<(u64, EventCb)>>,
    pending: HashMap<u64, Sender<Result<Value>>>,
    on_open: Vec<HookCb>,
    on_close: Vec<HookCb>,
    open: bool,
    closed: bool,
    next_id: u64,
}

struct Inner {
    st: Mutex<State>,
    cv: Condvar,
    tx: Mutex<Sender<Cmd>>,
}

impl Inner {
    fn send(&self, v: Value) {
        let _ = self.tx.lock().unwrap().send(Cmd::Frame(v.to_string()));
    }
}

/// A live connection to one actor. Closed on drop.
pub struct Conn {
    inner: Arc<Inner>,
}

/// Returned by [`Conn::on`]; `unsubscribe()` removes that callback.
pub struct Subscription {
    inner: Arc<Inner>,
    event: String,
    id: u64,
}

impl Subscription {
    pub fn unsubscribe(self) {
        let mut st = self.inner.st.lock().unwrap();
        if let Some(v) = st.listeners.get_mut(&self.event) {
            v.retain(|(i, _)| *i != self.id);
            if v.is_empty() {
                st.listeners.remove(&self.event);
                if st.open {
                    self.inner.send(json!({ "t": "unsub", "event": self.event }));
                }
            }
        }
    }
}

impl Conn {
    /// Connects (first attempt synchronously, so a bad URL or refusal is an error here) and
    /// keeps the connection alive in the background.
    /// `auth` is sent as `Authorization: Bearer <auth>` on the upgrade, never in the URL.
    pub(crate) fn open(url: String, auth: Option<String>) -> Result<Conn> {
        let (tx, rx) = channel();
        let inner = Arc::new(Inner { st: Mutex::default(), cv: Condvar::new(), tx: Mutex::new(tx) });
        let first = dial(&url, auth.as_deref())?;
        let i2 = inner.clone();
        thread::spawn(move || run(i2, url, auth, rx, first));
        Ok(Conn { inner })
    }

    /// Subscribes to an event: `conn.on("message", |args| ...)`. Re-subscribed after a reconnect.
    pub fn on(&self, event: &str, cb: impl Fn(&[Value]) + Send + Sync + 'static) -> Subscription {
        let mut st = self.inner.st.lock().unwrap();
        st.next_id += 1;
        let id = st.next_id;
        let fresh = !st.listeners.contains_key(event);
        st.listeners.entry(event.to_string()).or_default().push((id, Arc::new(cb)));
        if fresh && st.open {
            self.inner.send(json!({ "t": "sub", "event": event }));
        }
        Subscription { inner: self.inner.clone(), event: event.to_string(), id }
    }

    pub fn on_open(&self, cb: impl Fn() + Send + Sync + 'static) {
        self.inner.st.lock().unwrap().on_open.push(Arc::new(cb));
    }
    pub fn on_close(&self, cb: impl Fn() + Send + Sync + 'static) {
        self.inner.st.lock().unwrap().on_close.push(Arc::new(cb));
    }

    /// Calls an action over the socket; waits for the connection (up to 30 s) and the result.
    pub fn action(&self, name: &str, args: impl AsRef<[Value]>) -> Result<Value> {
        let (rtx, rrx) = channel();
        let deadline = Instant::now() + ACTION_TIMEOUT;
        let id = {
            let mut st = self.inner.st.lock().unwrap();
            while !st.open || st.closed {
                if st.closed {
                    return Err(Error::Closed("connection_closed".into()));
                }
                let left = deadline.saturating_duration_since(Instant::now());
                if left.is_zero() {
                    return Err(Error::Closed("connection_lost".into()));
                }
                st = self.inner.cv.wait_timeout(st, left).unwrap().0;
            }
            st.next_id += 1;
            let id = st.next_id;
            st.pending.insert(id, rtx);
            id
        };
        self.inner.send(json!({ "t": "action", "id": id, "name": name, "args": args.as_ref() }));
        match rrx.recv_timeout(ACTION_TIMEOUT) {
            Ok(r) => r,
            Err(_) => {
                self.inner.st.lock().unwrap().pending.remove(&id);
                Err(Error::Closed("connection_lost".into()))
            }
        }
    }

    pub fn close(&self) {
        let mut st = self.inner.st.lock().unwrap();
        st.closed = true;
        for (_, p) in st.pending.drain() {
            let _ = p.send(Err(Error::Closed("connection_closed".into())));
        }
        drop(st);
        let _ = self.inner.tx.lock().unwrap().send(Cmd::Close);
        self.inner.cv.notify_all();
    }
}

impl Drop for Conn {
    fn drop(&mut self) {
        self.close();
    }
}

type Ws = WebSocket<MaybeTlsStream<TcpStream>>;

fn dial(url: &str, auth: Option<&str>) -> Result<Ws> {
    let err = |e: &dyn std::fmt::Display| Error::Transport(e.to_string());
    let mut req = url.into_client_request().map_err(|e| err(&e))?;
    if let Some(t) = auth {
        req.headers_mut().insert(AUTHORIZATION, HeaderValue::from_str(&format!("Bearer {t}")).map_err(|e| err(&e))?);
    }
    // 0 redirects: a redirect must never carry the token to another host.
    let (mut ws, _) = tungstenite::client::connect_with_config(req, None, 0).map_err(|e| err(&e))?;
    let tcp = match ws.get_mut() {
        MaybeTlsStream::Plain(s) => s,
        MaybeTlsStream::Rustls(s) => s.get_mut(),
        _ => return Err(Error::Transport("unsupported stream".into())),
    };
    // A short read timeout lets one thread interleave reading with sending queued frames.
    tcp.set_read_timeout(Some(Duration::from_millis(50))).map_err(|e| Error::Transport(e.to_string()))?;
    Ok(ws)
}

fn run(inner: Arc<Inner>, url: String, auth: Option<String>, rx: Receiver<Cmd>, first: Ws) {
    let mut next = Some(first);
    let mut attempt = 0u32;
    loop {
        let ws = match next.take() {
            Some(w) => Some(w),
            None => dial(&url, auth.as_deref()).ok(),
        };
        if let Some(mut ws) = ws {
            attempt = 0;
            while rx.try_recv().is_ok() {} // frames queued for a dead socket are stale
            session(&inner, &mut ws, &rx);
            let hooks = {
                let mut st = inner.st.lock().unwrap();
                st.open = false;
                for (_, p) in st.pending.drain() {
                    let _ = p.send(Err(Error::Closed("connection_lost".into())));
                }
                if st.closed { return; }
                st.on_close.clone()
            };
            hooks.iter().for_each(|h| h());
        }
        // back off, waking early if closed
        let end = Instant::now() + Duration::from_millis((250u64 << attempt.min(6)).min(10_000));
        attempt += 1;
        while Instant::now() < end {
            if inner.st.lock().unwrap().closed { return; }
            thread::sleep(Duration::from_millis(25));
        }
        if inner.st.lock().unwrap().closed { return; }
    }
}

/// Runs until the socket dies or the Conn is closed.
fn session(inner: &Arc<Inner>, ws: &mut Ws, rx: &Receiver<Cmd>) {
    let hooks = {
        let mut st = inner.st.lock().unwrap();
        for ev in st.listeners.keys() {
            if ws.send(Message::text(json!({ "t": "sub", "event": ev }).to_string())).is_err() { return; }
        }
        st.open = true;
        inner.cv.notify_all();
        st.on_open.clone()
    };
    hooks.iter().for_each(|h| h());
    loop {
        loop {
            match rx.try_recv() {
                Ok(Cmd::Frame(s)) => if ws.send(Message::text(s)).is_err() { return; },
                Ok(Cmd::Close) => { let _ = ws.close(None); let _ = ws.flush(); return; }
                Err(TryRecvError::Empty) => break,
                Err(TryRecvError::Disconnected) => return,
            }
        }
        match ws.read() {
            Ok(Message::Text(t)) => dispatch(inner, &t),
            Ok(Message::Close(_)) => return,
            Ok(_) => {}
            Err(tungstenite::Error::Io(e)) if matches!(e.kind(), io::ErrorKind::WouldBlock | io::ErrorKind::TimedOut) => {}
            Err(_) => return,
        }
    }
}

fn dispatch(inner: &Inner, text: &str) {
    let Ok(m) = serde_json::from_str::<Value>(text) else { return };
    match m["t"].as_str() {
        Some("event") => {
            let cbs: Vec<EventCb> = {
                let st = inner.st.lock().unwrap();
                m["event"].as_str().and_then(|e| st.listeners.get(e)).map(|v| v.iter().map(|(_, c)| c.clone()).collect()).unwrap_or_default()
            };
            let args = m["args"].as_array().cloned().unwrap_or_default();
            cbs.iter().for_each(|cb| cb(&args));
        }
        Some("result") => {
            let Some(id) = m["id"].as_u64() else { return };
            let Some(p) = inner.st.lock().unwrap().pending.remove(&id) else { return };
            let _ = p.send(if m["ok"] == json!(true) { Ok(m.get("value").cloned().unwrap_or(Value::Null)) } else { Err(actor_error(&m["error"])) });
        }
        _ => {}
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::net::TcpListener;
    use std::sync::atomic::{AtomicUsize, Ordering};

    /// A fake actor socket: sends init, on `sub` replies with an event, on `action` replies with a result.
    fn fake_server(drop_first: bool) -> (String, thread::JoinHandle<()>) {
        let l = TcpListener::bind("127.0.0.1:0").unwrap();
        let url = format!("ws://{}/actors/chat/x/connect", l.local_addr().unwrap());
        let h = thread::spawn(move || {
            for n in 0..2 {
                let (s, _) = l.accept().unwrap();
                let mut ws = tungstenite::accept(s).unwrap();
                ws.send(Message::text(r#"{"t":"init","connId":"c"}"#)).unwrap();
                if drop_first && n == 0 {
                    continue; // drop the socket: client must reconnect
                }
                while let Ok(Message::Text(t)) = ws.read() {
                    let m: Value = serde_json::from_str(&t).unwrap();
                    match m["t"].as_str().unwrap() {
                        "sub" => ws.send(Message::text(json!({"t":"event","event":m["event"],"args":["hi",1]}).to_string())).unwrap(),
                        "action" if m["name"] == "boom" => ws.send(Message::text(json!({"t":"result","id":m["id"],"ok":false,"error":{"code":"user_error","message":"bad"}}).to_string())).unwrap(),
                        "action" => ws.send(Message::text(json!({"t":"result","id":m["id"],"ok":true,"value":m["args"]}).to_string())).unwrap(),
                        _ => {}
                    }
                }
                return;
            }
        });
        (url, h)
    }

    #[test]
    fn events_and_actions_over_the_socket() {
        let (url, _h) = fake_server(false);
        let c = Conn::open(url, None).unwrap();
        let (tx, rx) = channel();
        c.on("message", move |a| tx.send(a.to_vec()).unwrap());
        assert_eq!(rx.recv_timeout(Duration::from_secs(5)).unwrap(), vec![json!("hi"), json!(1)]);
        assert_eq!(c.action("echo", [json!("x")]).unwrap(), json!(["x"]));
        match c.action("boom", []).unwrap_err() {
            Error::Actor { code, message, .. } => assert_eq!((code.as_str(), message.as_str()), ("user_error", "bad")),
            e => panic!("{e:?}"),
        }
        c.close();
        assert_eq!(c.action("echo", []).unwrap_err().code(), "connection_closed");
    }

    #[test]
    fn reconnects_and_resubscribes() {
        let (url, _h) = fake_server(true);
        let c = Conn::open(url, None).unwrap();
        let n = Arc::new(AtomicUsize::new(0));
        let n2 = n.clone();
        c.on("message", move |_| { n2.fetch_add(1, Ordering::SeqCst); });
        let t = Instant::now();
        while n.load(Ordering::SeqCst) == 0 && t.elapsed() < Duration::from_secs(10) {
            thread::sleep(Duration::from_millis(50));
        }
        assert!(n.load(Ordering::SeqCst) >= 1, "no event after reconnect");
        assert_eq!(c.action("echo", [json!(2)]).unwrap(), json!([2]));
    }

    #[test]
    fn unsubscribe_stops_the_callback() {
        let (url, _h) = fake_server(false);
        let c = Conn::open(url, None).unwrap();
        let n = Arc::new(AtomicUsize::new(0));
        let n2 = n.clone();
        let s = c.on("message", move |_| { n2.fetch_add(1, Ordering::SeqCst); });
        thread::sleep(Duration::from_millis(500));
        s.unsubscribe();
        let before = n.load(Ordering::SeqCst);
        c.on("message", |_| {}); // resubscribes: server sends another event, our removed cb must not see it
        thread::sleep(Duration::from_millis(500));
        assert_eq!(n.load(Ordering::SeqCst), before);
    }
}
