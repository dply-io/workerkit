//! Client for the Durable Streams HTTP protocol, as served by the `@workerkit/streams` actor.
//! Same operations as the JS `openStream`: create, append, read (optionally long-poll), tail, delete.

use crate::{Error, Result};
use serde_json::Value;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use std::thread;
use std::time::Duration;

/// Stream position and state, from the `Stream-*` response headers.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct Meta {
    pub next_offset: Option<String>,
    pub up_to_date: bool,
    pub closed: bool,
}

/// What a read returned: JSON streams give values, others raw bytes, a 204 gives `None`.
#[derive(Debug, Clone, PartialEq)]
pub enum Data {
    Json(Vec<Value>),
    Bytes(Vec<u8>),
    None,
}

#[derive(Debug, Clone)]
pub struct ReadResult {
    pub data: Data,
    pub meta: Meta,
    pub cursor: Option<String>,
}

#[derive(Clone)]
pub struct Stream {
    url: String,
    headers: Vec<(String, String)>,
    agent: ureq::Agent,
}

struct Res {
    status: u16,
    headers: Vec<(String, String)>,
    body: Vec<u8>,
}
impl Res {
    fn h(&self, k: &str) -> Option<String> {
        self.headers.iter().find(|(n, _)| n.eq_ignore_ascii_case(k)).map(|(_, v)| v.clone())
    }
    fn meta(&self) -> Meta {
        Meta { next_offset: self.h("Stream-Next-Offset"), up_to_date: self.h("Stream-Up-To-Date").as_deref() == Some("true"), closed: self.h("Stream-Closed").as_deref() == Some("true") }
    }
    fn fail(&self) -> Error {
        Error::Actor { code: format!("http_{}", self.status), message: String::from_utf8_lossy(&self.body).into_owned(), metadata: None }
    }
}

/// Producer identity for idempotent appends.
pub struct Producer<'a> {
    pub id: &'a str,
    pub epoch: u64,
    pub seq: u64,
}

#[derive(Default)]
pub struct AppendOptions<'a> {
    pub content_type: Option<&'a str>,
    pub seq: Option<&'a str>,
    pub producer: Option<Producer<'a>>,
    /// Close the stream with this append.
    pub close: bool,
}

impl Stream {
    /// `url` is the stream's full URL, e.g. `http://NAME.localhost:8787/actors/s/%5B%22a%22%5D/request/`.
    pub fn open(url: &str) -> Stream {
        let agent = ureq::Agent::config_builder().http_status_as_error(false).build().into();
        Self::open_with(url, vec![], agent)
    }
    pub fn with_header(mut self, k: &str, v: &str) -> Self {
        self.headers.push((k.into(), v.into()));
        self
    }
    pub(crate) fn open_with(url: &str, headers: Vec<(String, String)>, agent: ureq::Agent) -> Stream {
        Stream { url: url.to_string(), headers, agent }
    }

    fn at(&self, q: &str) -> String {
        if q.is_empty() { self.url.clone() } else { format!("{}{}{q}", self.url, if self.url.contains('?') { '&' } else { '?' }) }
    }

    fn call(&self, method: &str, q: &str, extra: &[(&str, String)], body: Option<&[u8]>) -> Result<Res> {
        let url = self.at(q);
        let t = |e: ureq::Error| Error::Transport(e.to_string());
        macro_rules! go {
            ($req:expr) => {{
                let mut r = $req;
                for (k, v) in self.headers.iter().map(|(k, v)| (k.as_str(), v.as_str())).chain(extra.iter().map(|(k, v)| (*k, v.as_str()))) {
                    r = r.header(k, v);
                }
                r
            }};
        }
        let mut res = match (method, body) {
            ("GET", _) => go!(self.agent.get(&url)).call(),
            ("DELETE", _) => go!(self.agent.delete(&url)).call(),
            ("PUT", b) => go!(self.agent.put(&url)).send(b.unwrap_or(&[])),
            (_, b) => go!(self.agent.post(&url)).send(b.unwrap_or(&[])),
        }
        .map_err(t)?;
        let headers = res.headers().iter().filter_map(|(k, v)| Some((k.to_string(), v.to_str().ok()?.to_string()))).collect();
        let status = res.status().as_u16();
        let body = res.body_mut().read_to_vec().map_err(t)?;
        Ok(Res { status, headers, body })
    }

    /// Creates the stream. `true` if it is new, `false` if it already existed with the same config.
    pub fn create(&self, content_type: &str, ttl_secs: Option<u64>) -> Result<(bool, Meta)> {
        let mut h = vec![("Content-Type", content_type.to_string())];
        if let Some(t) = ttl_secs { h.push(("Stream-TTL", t.to_string())); }
        let r = self.call("PUT", "", &h, None)?;
        if r.status != 200 && r.status != 201 { return Err(r.fail()); }
        Ok((r.status == 201, r.meta()))
    }

    /// Appends raw bytes (a JSON stream wants `application/json`; see [`Stream::append_json`]).
    pub fn append(&self, body: &[u8], o: AppendOptions) -> Result<(Meta, bool)> {
        let mut h = vec![];
        if let Some(c) = o.content_type { h.push(("Content-Type", c.to_string())); }
        if let Some(s) = o.seq { h.push(("Stream-Seq", s.to_string())); }
        if o.close { h.push(("Stream-Closed", "true".to_string())); }
        let dup = o.producer.is_some();
        if let Some(p) = &o.producer {
            h.push(("Producer-Id", p.id.to_string()));
            h.push(("Producer-Epoch", p.epoch.to_string()));
            h.push(("Producer-Seq", p.seq.to_string()));
        }
        let r = self.call("POST", "", &h, Some(body))?;
        if r.status != 200 && r.status != 204 { return Err(r.fail()); }
        Ok((r.meta(), dup && r.status == 204)) // second: the producer's append was a duplicate
    }

    /// Appends one JSON value to a JSON stream (an array appends each element).
    pub fn append_json(&self, v: &Value) -> Result<Meta> {
        Ok(self.append(v.to_string().as_bytes(), AppendOptions { content_type: Some("application/json"), ..Default::default() })?.0)
    }

    /// Reads from `from` (`"-1"` = the start, `"now"` = the end). `live`: pass `Some("long-poll")` to
    /// wait for new data (the server answers 204 after its poll window if there is none).
    pub fn read(&self, from: &str, live: Option<&str>, cursor: Option<&str>) -> Result<ReadResult> {
        let mut q = format!("offset={}", crate::enc(from));
        if let Some(l) = live { q.push_str(&format!("&live={l}")); }
        if let Some(c) = cursor { q.push_str(&format!("&cursor={c}")); }
        let r = self.call("GET", &q, &[], None)?;
        let cursor = r.h("Stream-Cursor");
        let meta = r.meta();
        if r.status == 204 { return Ok(ReadResult { data: Data::None, meta, cursor }); }
        if r.status != 200 { return Err(r.fail()); }
        let json = r.h("Content-Type").is_some_and(|c| c.to_lowercase().starts_with("application/json"));
        let data = if json {
            match serde_json::from_slice(&r.body).map_err(|e| Error::Transport(e.to_string()))? {
                Value::Array(a) => Data::Json(a),
                v => Data::Json(vec![v]),
            }
        } else {
            Data::Bytes(r.body)
        };
        Ok(ReadResult { data, meta, cursor })
    }

    /// Long-polls from `from` (`None` = now) on a background thread, calling `on_record(item, next_offset)`
    /// for each JSON item (or byte chunk, as a string). Stops on `Tail::stop()` (after the current poll
    /// returns), when the stream closes, or when it is deleted.
    pub fn tail(&self, from: Option<&str>, on_record: impl Fn(Value, &str) + Send + 'static) -> Tail {
        let stop = Arc::new(AtomicBool::new(false));
        let (s, flag, mut off) = (self.clone(), stop.clone(), from.unwrap_or("now").to_string());
        let handle = thread::spawn(move || {
            let (mut cursor, mut backoff) = (None::<String>, 250u64);
            // "now" must be pinned to a real offset first: a long-poll from "now" that wakes on an
            // append resolves "now" after it and would skip that record.
            if off == "now" {
                match s.read("now", None, None) {
                    Ok(r) => off = r.meta.next_offset.unwrap_or(off),
                    Err(_) => return,
                }
            }
            while !flag.load(Ordering::SeqCst) {
                match s.read(&off, Some("long-poll"), cursor.as_deref()) {
                    Ok(r) => {
                        backoff = 250;
                        cursor = r.cursor.or(cursor);
                        let next = r.meta.next_offset.clone().unwrap_or_else(|| off.clone());
                        match r.data {
                            Data::Json(v) => v.into_iter().for_each(|x| on_record(x, &next)),
                            Data::Bytes(b) => on_record(Value::String(String::from_utf8_lossy(&b).into_owned()), &next),
                            Data::None => {}
                        }
                        off = next;
                        if r.meta.closed { return; }
                    }
                    Err(Error::Actor { code, .. }) if code == "http_404" => return,
                    Err(_) => {
                        thread::sleep(Duration::from_millis(backoff));
                        backoff = (backoff * 2).min(10_000);
                    }
                }
            }
        });
        Tail { stop, handle: Some(handle) }
    }

    pub fn delete(&self) -> Result<()> {
        let r = self.call("DELETE", "", &[], None)?;
        if r.status != 204 { return Err(r.fail()); }
        Ok(())
    }
}

/// A running [`Stream::tail`].
pub struct Tail {
    stop: Arc<AtomicBool>,
    handle: Option<thread::JoinHandle<()>>,
}
impl Tail {
    /// Asks the tail to stop and waits for it (up to the end of the current long-poll).
    pub fn stop(mut self) {
        self.stop.store(true, Ordering::SeqCst);
        if let Some(h) = self.handle.take() { let _ = h.join(); }
    }
}
impl Drop for Tail {
    fn drop(&mut self) { self.stop.store(true, Ordering::SeqCst); }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;
    use std::io::{Read, Write};
    use std::net::TcpListener;

    fn serve(replies: Vec<String>) -> (String, thread::JoinHandle<Vec<String>>) {
        let l = TcpListener::bind("127.0.0.1:0").unwrap();
        let url = format!("http://{}/actors/s/%5B%22a%22%5D/request/", l.local_addr().unwrap());
        let h = thread::spawn(move || {
            let mut seen = vec![];
            for r in replies {
                let (mut s, _) = l.accept().unwrap();
                let mut buf = vec![0u8; 8192];
                let n = s.read(&mut buf).unwrap();
                seen.push(String::from_utf8_lossy(&buf[..n]).into_owned());
                s.write_all(r.as_bytes()).unwrap();
            }
            seen
        });
        (url, h)
    }
    fn reply(status: &str, headers: &str, body: &str) -> String {
        format!("HTTP/1.1 {status}\r\n{headers}content-length: {}\r\nconnection: close\r\n\r\n{body}", body.len())
    }

    #[test]
    fn create_append_read_roundtrip() {
        let (url, h) = serve(vec![
            reply("201 Created", "Stream-Next-Offset: 0\r\n", ""),
            reply("204 No Content", "Stream-Next-Offset: 1\r\n", ""),
            reply("200 OK", "Content-Type: application/json\r\nStream-Next-Offset: 2\r\nStream-Up-To-Date: true\r\n", r#"[{"n":1},{"n":2}]"#),
            reply("204 No Content", "Stream-Next-Offset: 2\r\nStream-Up-To-Date: true\r\n", ""),
        ]);
        let s = Stream::open(&url).with_header("Authorization", "Bearer t");
        let (created, _) = s.create("application/json", Some(60)).unwrap();
        assert!(created);
        assert_eq!(s.append_json(&json!({"n": 1})).unwrap().next_offset.as_deref(), Some("1"));
        let r = s.read("-1", None, None).unwrap();
        assert_eq!(r.data, Data::Json(vec![json!({"n": 1}), json!({"n": 2})]));
        assert!(r.meta.up_to_date);
        assert_eq!(s.read("2", Some("long-poll"), Some("5")).unwrap().data, Data::None);
        let seen = h.join().unwrap();
        assert!(seen[0].starts_with("PUT /actors/s/%5B%22a%22%5D/request/ "), "{}", seen[0]);
        assert!(seen[0].contains("stream-ttl: 60") && seen[0].contains("authorization: Bearer t"), "{}", seen[0]);
        assert!(seen[2].starts_with("GET /actors/s/%5B%22a%22%5D/request/?offset=-1 "), "{}", seen[2]);
        assert!(seen[3].contains("?offset=2&live=long-poll&cursor=5"), "{}", seen[3]);
    }

    #[test]
    fn errors_carry_status_and_body() {
        let (url, _h) = serve(vec![reply("404 Not Found", "", "no such stream")]);
        let e = Stream::open(&url).read("-1", None, None).unwrap_err();
        assert_eq!(e, Error::Actor { code: "http_404".into(), message: "no such stream".into(), metadata: None });
    }
}
