# Self-host: Docker Compose

From the repo root:

```
docker compose -f selfhost/compose.yaml up --build -d
node selfhost/check.mjs            # says one message in an actor, prints the history
```

`selfhost/Dockerfile` builds `workerkit` from this repo and downloads the Apache-2.0 `workerd` binary from npm (`@cloudflare/workerd-linux-<arch>`, pinned by the `WORKERD_VERSION` build arg) during `docker build`, so the build needs internet access. Runtime has none of that.

The example app `examples/actors-chat` is baked into the image and served at `http://actors-chat.localhost:8787/` (open it in a browser for a chat page). Compose publishes the port on `127.0.0.1` only.

Serve your own app: bundle it into one ES module (`main` in its `wrangler.toml`), then

```
APP_DIR=path/to/my-app docker compose -f selfhost/compose.yaml up --build -d
```

`APP_DIR` is relative to the repo root. For several apps, or to layer an app over a published image, use your own Dockerfile: `FROM` the built image, `COPY my-app /apps/my-app`, and `CMD ["serve","/apps","--listen","0.0.0.0:8787"]`.

**State** is the named volume `state` mounted at `/data`. `docker compose down` keeps it; `docker compose down -v` deletes every actor. Logs: `docker compose logs -f`; operator commands: `docker compose exec workerkit workerkit status`.

Restart check:

```
node selfhost/check.mjs
docker compose -f selfhost/compose.yaml restart
node selfhost/check.mjs --no-say   # same messages are still there
```

Read [shutdown and durability](self-host.md#shutdown-and-durability) before relying on it.
