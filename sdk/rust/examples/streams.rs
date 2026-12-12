//! Writes to a `@workerkit/streams` actor and reads it back, then tails it live.
//!   WORKERKIT_URL=http://NAME.localhost:8787 cargo run -p workerkit-actors --example streams -- log my-stream
//! (`log` is the actor name in the worker's `use`; the second argument is the stream's key.)
use workerkit_actors::{Client, Data};

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut a = std::env::args().skip(1);
    let (name, key) = (a.next().unwrap_or("log".into()), a.next().unwrap_or("demo".into()));
    let mut c = Client::new(&std::env::var("WORKERKIT_URL")?);
    if let Ok(t) = std::env::var("WORKERKIT_TOKEN") {
        c = c.with_token(t);
    }
    let s = c.stream(&name, key);
    let (created, _) = s.create("text/plain", None)?;
    println!("created: {created}");
    s.append(b"first\n", Default::default())?;
    let tail = s.tail(None, |item, off| println!("tail got {item} (next {off})"));
    std::thread::sleep(std::time::Duration::from_millis(500));
    s.append(b"second\n", Default::default())?;
    let r = s.read("-1", None, None)?;
    if let Data::Bytes(b) = &r.data {
        println!("read: {:?} next={:?} up_to_date={}", String::from_utf8_lossy(b), r.meta.next_offset, r.meta.up_to_date);
    }
    std::thread::sleep(std::time::Duration::from_secs(1));
    tail.stop();
    s.delete()?;
    println!("deleted");
    Ok(())
}
