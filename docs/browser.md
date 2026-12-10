# Browser Rendering

```toml
[browser]
binding = "BROWSER"
```

`env.BROWSER` speaks the binding's `/v1` protocol: `acquire` starts a session, `connectDevtools?browser_session=<id>` upgrades to a WebSocket that is a Chrome DevTools Protocol connection to a browser, `sessions`, `limits`, `history`, `close`. Clients written for the Cloudflare binding (`@cloudflare/puppeteer`, `@cloudflare/playwright`: `puppeteer.launch(env.BROWSER)`) use exactly these calls. The sample drives CDP by hand and needs no npm package.

Backing: a CDP provider the operator runs; the gateway bridges the WebSocket to it byte for byte, never forwarding the worker's token. A worker holds at most 2 sessions at once (`BROWSER_MAX_SESSIONS`); an acquired session not connected within 60 s is dropped, and a session ends when its connection closes.

**Isolation is the provider's job.** A worker that connects gets the whole browser behind the connection, so the provider must start a fresh browser per WebSocket connection (browserless and similar services do): set `BROWSER_WS_URL=ws://provider:3000?token=...`, and the token stays on the host. A single shared Chrome (`BROWSER_CDP_URL=http://host:9222`) shows every tenant every other tenant's pages and cookies, so it is refused unless `BROWSER_ALLOW_SHARED=1`, which is for development only. With neither variable set the binding answers "not configured".

Differences: only the `/v1` calls above (no `/v1/devtools/browser/...` REST helpers); sessions have no keep-alive extension; `close` cannot cut a live connection (close the WebSocket); the provider decides timeouts and resource limits, so set them there.

Sample: `examples/browser-shot`, `sh scripts/try-browser.sh` (starts a headless Chrome from `/Applications`, loads a page, reads its title, takes a PNG). Tests: `go test ./browser` (a stand-in provider; checks the byte bridge, that the tenant's token is not forwarded and the provider's own is, cross-tenant sessions, limits).
