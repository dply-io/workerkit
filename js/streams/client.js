// Small reader/writer over the Durable Streams HTTP protocol. Global fetch only.
const isJson = (r) => (r.headers.get("content-type") || "").toLowerCase().startsWith("application/json");

export function openStream(url, { headers = {} } = {}) {
  const at = (q) => (q ? `${url}${url.includes("?") ? "&" : "?"}${q}` : url);
  const f = (method, init = {}, q = "") => fetch(at(q), { method, ...init, headers: { ...headers, ...init.headers } });
  const fail = async (res) => { throw Object.assign(new Error(`${res.status} ${await res.text()}`), { status: res.status }); };
  const meta = (res) => ({
    nextOffset: res.headers.get("Stream-Next-Offset"),
    upToDate: res.headers.get("Stream-Up-To-Date") === "true",
    closed: res.headers.get("Stream-Closed") === "true",
  });
  // data: JSON streams -> array of values; otherwise a Uint8Array.
  const parse = async (res) => (isJson(res) ? await res.json() : new Uint8Array(await res.arrayBuffer()));

  return {
    async create({ contentType = "application/octet-stream", ttl } = {}) {
      const res = await f("PUT", { headers: { "Content-Type": contentType, ...(ttl ? { "Stream-TTL": String(ttl) } : {}) } });
      if (res.status !== 200 && res.status !== 201) await fail(res);
      return { created: res.status === 201, ...meta(res) };
    },
    // body: string | Uint8Array | (JSON streams) a value. opts: {contentType, seq, producer:{id,epoch,seq}, close}
    async append(body, { contentType, seq, producer, close } = {}) {
      let ct = contentType;
      if (body !== undefined && typeof body !== "string" && !(body instanceof Uint8Array)) { body = JSON.stringify(body); ct ??= "application/json"; }
      const res = await f("POST", {
        body,
        headers: {
          ...(ct ? { "Content-Type": ct } : {}), ...(seq != null ? { "Stream-Seq": seq } : {}),
          ...(close ? { "Stream-Closed": "true" } : {}),
          ...(producer ? { "Producer-Id": producer.id, "Producer-Epoch": String(producer.epoch), "Producer-Seq": String(producer.seq) } : {}),
        },
      });
      if (res.status !== 200 && res.status !== 204) await fail(res);
      return { ...meta(res), duplicate: !!producer && res.status === 204 };
    },
    // -> { data, nextOffset, upToDate, closed }; data is an array for JSON streams, else bytes.
    async read(from = "-1", { live, cursor, signal } = {}) {
      const q = `offset=${encodeURIComponent(from)}${live ? `&live=${live}` : ""}${cursor ? `&cursor=${cursor}` : ""}`;
      const res = await f("GET", { signal }, q);
      if (res.status === 204) return { data: undefined, ...meta(res), cursor: res.headers.get("Stream-Cursor") };
      if (res.status !== 200) await fail(res);
      return { data: await parse(res), ...meta(res), cursor: res.headers.get("Stream-Cursor") };
    },
    // Long-polls from `from`; calls onRecord(item, nextOffset) per JSON item (or per chunk). Returns stop().
    tail(from, onRecord) {
      const ac = new AbortController();
      let off = from ?? "now", cursor;
      (async () => {
        let backoff = 250;
        while (!ac.signal.aborted) {
          try {
            const r = await this.read(off, { live: "long-poll", cursor, signal: ac.signal });
            backoff = 250;
            cursor = r.cursor ?? cursor;
            if (r.data !== undefined) for (const x of Array.isArray(r.data) ? r.data : [r.data]) await onRecord(x, r.nextOffset);
            off = r.nextOffset;
            if (r.closed) return;
          } catch (e) {
            if (ac.signal.aborted || e.status === 404) return;
            await new Promise((ok) => setTimeout(ok, backoff));
            backoff = Math.min(backoff * 2, 10000);
          }
        }
      })();
      return () => ac.abort();
    },
    async delete() {
      const res = await f("DELETE");
      if (res.status !== 204) await fail(res);
    },
  };
}
