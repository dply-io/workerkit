# Self-host workerkit

Run workerkit on your own machine and get the same actors, workflows and streams that run on dply base. No dply account needed.

| | |
|---|---|
| **dply base cloud** | Hosted. No servers to run. See the dply base docs. |
| **Self-host** | Docker Compose, Kubernetes, or a plain Linux box (below). |

Commands below run from the root of the `workerkit` repo (`workers/` in dply-base).

- [Docker Compose](self-host-docker.md): fastest path to a working actor.
- [Kubernetes](self-host-kubernetes.md): StatefulSet + PVC + Service, rendered with kustomize.
- [Any VM with systemd](self-host-vm.md): the `workerkit` binary plus a unit file.
- [Custom](#custom-platforms), [Shutdown and durability](#shutdown-and-durability).

Hetzner, Railway and Render guides: coming.

## What you run

Two programs: `workerkit` (a Go binary, no cgo) and `workerd` (Cloudflare's open-source Workers runtime, Apache-2.0). `workerkit serve TARGET` reads wrangler configs, starts one `workerd` process per app when its first request arrives, and stops it after 10 seconds idle (`--idle`). The next request wakes it again, which takes tens of milliseconds for a small worker.

- **Node**: not needed to run the server. Node 22+ is only for the client library (`js/actors/client.js`) and the check script. A build from source needs Go 1.26.
- **workerd**: found through `WORKERD_BIN` (default: `workerd` on `PATH`). It must be a glibc build (the npm package `@cloudflare/workerd-linux-64` or `-arm64`); the Docker image fetches it for you.
- **Apps**: each is a directory with a `wrangler.toml` (or `.json`/`.jsonc`) whose `main` is one bundled ES module. `TARGET` is one such directory, one config file, or a folder of them. An app is served at `http://<name>.localhost:8787/`, where `<name>` is the `name` in its wrangler config; any request whose `Host` is `<name>.localhost[:port]` reaches it.

## Ports

| Port | Default | What | Expose it? |
|---|---|---|---|
| Requests | `--listen 127.0.0.1:8787` | Your workers, actor routes (`/actors/...`), WebSockets | Yes, behind your TLS proxy. Set `0.0.0.0:8787` inside a container. |
| Binding gateway | `--gateway 127.0.0.1:9100` | KV, queues, D1, R2 and the other bindings, called by workerd | **No.** Keep it on loopback. |
| Admin | `<state>/admin.sock` | `workerkit status \| list \| logs APP \| tail APP` | Unix socket, mode 0600, token in `<state>/admin.token`. |

workerkit has no authentication or TLS on the request port. Put a reverse proxy in front for anything public, and map your own domain names to the `<name>.localhost` `Host` the router expects (for example `proxy_set_header Host my-app.localhost;`).

## What state lives where

Everything is under the state directory (`--state`, env `WORKERKIT_STATE`; default `~/.local/state/workerkit`; `/data` in the image).

| Path | What |
|---|---|
| `root/<app>/` | The deployed copy of each app (rewritten from `TARGET` at every start). |
| `root/.data/<app>/do/` | Durable Object storage (SQLite). **Actor state, `c.db`, workflow history.** |
| `root/.data/<app>/alarms.json` | Pending Durable Object alarms (actor `schedule`, workflow sleeps). |
| key file and secrets stores under `root/` | Encryption key and Secrets Store contents. |
| `admin.sock`, `admin.token` | Operator API. |

KV is **in memory** (lost on restart) unless `VALKEY_ADDR` (and `VALKEY_PASSWORD`) point at a Valkey or Redis. R2, D1 and the rest need their backends set through `R2_S3_ENDPOINT`, `D1_SQLD_URL` and friends; see the per-binding pages. Actors, workflows and streams need none of that: they use only Durable Object storage.

Back up the state directory. Losing it loses every actor.

One rule that bites: **at startup workerkit deletes apps (and their data) that are in the state directory but not in `TARGET`.** Point it at a different `TARGET` on the same state directory and the other apps' Durable Object data goes with them.

Run **one** workerkit per state directory (a second one refuses to start). It does not scale horizontally; scale up, not out.

## Custom platforms

Any platform that can run a container or a Linux process works if it gives you:

1. The `workerkit` binary and a glibc `workerd`, with `WORKERD_BIN` set.
2. Your app directory on the filesystem as `TARGET`.
3. A **persistent, writable volume** for `WORKERKIT_STATE`, owned by the user running workerkit. No volume, no durability.
4. Exactly one instance, with `SIGTERM` delivered on stop and a grace period of at least a few seconds.
5. A TCP route to the request port, with WebSocket upgrades allowed, and a proxy rewriting `Host` to `<name>.localhost`.
6. Outbound internet if your workers fetch anything, and the system CA bundle (workerd exits without one).

## Shutdown and durability

What the code does today (`cmd/workerkit`, `host/process.go`):

- On `SIGTERM` or `SIGINT` workerkit stops every running `workerd` in parallel: `SIGTERM` to its process group, then `SIGKILL` if it has not exited after 2 seconds. It then removes the admin socket and exits 0.
- It does **not** drain: open requests and WebSockets are cut when the process goes away, and there is no hook that tells an actor it is being stopped (`onSleep` does not run on a stop; workerd has no eviction hook).
- Durable Object writes go to SQLite on disk as the actor commits them, not at shutdown. On a clean stop, or a restart of the container, the next start reads the same files. In our check, an actor's SQLite history survived `docker compose restart`, `stop` and `down` + `up`, and a scheduled alarm that had not fired yet fired after the restart.
- A hard kill (`SIGKILL`, power loss) is handled by SQLite's own journal; we have not tested a power-loss case. Durability is only as good as the disk behind the volume.
- The `actors-sync` sidecar that copies actor state to object storage exists only on dply base cloud. Self-hosted durability is the persistent volume plus your own backups of it (stop workerkit, or snapshot the volume, then copy `root/.data`).

Set your platform's stop grace period above the time to stop all apps (2 seconds each in parallel, plus exit); 10 to 15 seconds is plenty.
