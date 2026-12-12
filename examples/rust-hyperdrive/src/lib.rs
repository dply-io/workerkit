// GET / -> server version (over Hyperdrive::connect(), a raw TCP socket speaking the Postgres wire protocol)
// and the binding's fields (never the password). The client is the smallest one that works: a trust-auth
// startup and one simple query. A real app would bring a driver that runs on a socket (tokio-postgres works).
use serde_json::json;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use worker::*;

async fn read_msg(s: &mut Socket) -> Result<(u8, Vec<u8>)> {
    let mut h = [0u8; 5];
    s.read_exact(&mut h).await.map_err(|e| Error::RustError(e.to_string()))?;
    let mut body = vec![0u8; u32::from_be_bytes([h[1], h[2], h[3], h[4]]) as usize - 4];
    s.read_exact(&mut body).await.map_err(|e| Error::RustError(e.to_string()))?;
    Ok((h[0], body))
}

async fn version(hd: &Hyperdrive) -> Result<String> {
    let mut s = hd.connect()?;
    let mut start = 196608u32.to_be_bytes().to_vec(); // protocol 3.0
    for (k, v) in [("user", hd.user()), ("database", hd.database())] {
        start.extend([k.as_bytes(), b"\0", v.as_bytes(), b"\0"].concat());
    }
    start.push(0);
    let mut msg = ((start.len() + 4) as u32).to_be_bytes().to_vec();
    msg.extend(start);
    s.write_all(&msg).await.map_err(|e| Error::RustError(e.to_string()))?;
    loop {
        match read_msg(&mut s).await? {
            (b'R', b) if b[..4] != [0, 0, 0, 0] => return Err(Error::RustError("this demo client speaks trust auth only".into())),
            (b'Z', _) => break,
            (b'E', b) => return Err(Error::RustError(String::from_utf8_lossy(&b).into())),
            _ => {}
        }
    }
    let q = b"select version()\0";
    s.write_all(&[&[b'Q'][..], &((q.len() + 4) as u32).to_be_bytes(), q].concat()).await.map_err(|e| Error::RustError(e.to_string()))?;
    let mut out = String::new();
    loop {
        match read_msg(&mut s).await? {
            (b'D', b) => out = String::from_utf8_lossy(&b[6..]).into(), // 2 bytes of count, 4 of length
            (b'Z', _) => break,
            (b'E', b) => return Err(Error::RustError(String::from_utf8_lossy(&b).into())),
            _ => {}
        }
    }
    Ok(out)
}

#[event(fetch)]
async fn fetch(_req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let hd = env.hyperdrive("DB")?;
    Response::from_json(&json!({
        "version": version(&hd).await?,
        "host": hd.host(), "port": hd.port(), "user": hd.user(), "database": hd.database(),
        "connectionStringHasPassword": hd.connection_string().contains(&hd.password()),
    }))
}
