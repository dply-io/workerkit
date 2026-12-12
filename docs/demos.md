# Demo gallery

**See them running, with what each is for in plain English: [base.dply.io/demos](https://base.dply.io/demos).**

Every example in `workers/examples`, with what it shows, how to run it locally and how to put it on dply base. Each example folder has its own README with the details.

Local runs need a `workerd` binary in `WORKERD_BIN`; `workerkit dev` serves the example at `http://<name>.localhost:8787/` (see [dev.md](dev.md)). Deploying needs `DPLY_TOKEN` (see [deploy.md](deploy.md)). Bindings and their status are in the [overview](README.md); longer walk-throughs: [hello-actor](example-hello-actor.md), [realtime-cursors](example-realtime-cursors.md), [ai-agent](example-ai-agent.md), [multi-worker](example-multi-worker.md). The client programs use the [Go SDK](sdk-go.md) and the [Rust SDK](sdk-rust.md).

Actor examples are bundled from `src/app.js` to `src/index.js` (`node js/bundle.mjs <name>`); the committed `src/index.js` is what runs.

## Actors and AI

An actor is a small stateful object with its own SQLite, called by name from anywhere.

### hello-actor

The smallest actor: a greeting log per key, stored in SQLite and called over RPC.

- Run: `workerkit dev examples/hello-actor`
- Deploy: `workerkit deploy examples/hello-actor`

### actors-chat

A chat room as an actor: SQLite history, live `message` events over a WebSocket and a welcome timer.

- Run: `workerkit dev examples/actors-chat`
- Deploy: `workerkit deploy examples/actors-chat`

### actors-workflow

An order as a durable workflow (steps, sleep, wait on a queue) beside a Durable Streams log.

- Run: `workerkit dev examples/actors-workflow`
- Deploy: `workerkit deploy examples/actors-workflow`

### realtime-cursors

Multiplayer cursors: one actor per room and a WebSocket per visitor.

- Run: `workerkit dev examples/realtime-cursors`
- Deploy: `workerkit deploy examples/realtime-cursors`

### ai-agent

An AI agent as an actor: conversation and notes in SQLite, tool calling through the `ai` binding.

- Run: `workerkit dev examples/ai-agent`
- Deploy: `workerkit deploy examples/ai-agent`

### ai-chat

Text generation and streaming (server-sent events) through the `ai` binding.

- Run: `workerkit dev examples/ai-chat`
- Deploy: `workerkit deploy examples/ai-chat`

### do-counter

Durable Objects with SQLite storage, alarms and WebSockets.

- Run: `workerkit dev examples/do-counter`
- Deploy: `workerkit deploy examples/do-counter`

### do-facets

One Durable Object class hosting several named sub-objects, each with its own SQLite.

- Run: `workerkit dev examples/do-facets`
- Deploy: `workerkit deploy examples/do-facets`

## Storage and data

### kv-counter

Counts requests in a KV namespace and greets with a variable.

- Run: `workerkit dev examples/kv-counter`
- Deploy: `workerkit deploy examples/kv-counter`

### kv-notes

A small notes API on KV: get, put, list and delete.

- Run: `workerkit dev examples/kv-notes`
- Deploy: `workerkit deploy examples/kv-notes`

### r2-files

Upload, list, range-read and delete files in an R2 bucket.

- Run: `workerkit dev examples/r2-files`
- Deploy: `workerkit deploy examples/r2-files`

### d1-users

A users table in a D1 (SQL) database, queried from a Worker.

- Run: `workerkit dev examples/d1-users`
- Deploy: `workerkit deploy examples/d1-users`

### cache-api

The Cache API: a slow origin cached with `caches.default`, with hits, deletes and a named cache.

- Run: `workerkit dev examples/cache-api`
- Deploy: `workerkit deploy examples/cache-api`

### analytics-hits

Page hits written as Analytics Engine data points and read back with SQL.

- Run: `workerkit dev examples/analytics-hits`
- Deploy: `workerkit deploy examples/analytics-hits`

### hyperdrive-pg

A Worker that queries a dply base Postgres database directly over TCP (Hyperdrive).

- Run: `workerkit dev examples/hyperdrive-pg`
- Deploy: `workerkit deploy examples/hyperdrive-pg`

### secrets-store

Reads a secret from the org-level Secrets Store at call time.

- Run: `workerkit dev examples/secrets-store`
- Deploy: `workerkit deploy examples/secrets-store`

## Platform

### assets-site

A static site served by the host without waking the Worker; the Worker handles only the rest.

- Run: `workerkit dev examples/assets-site`
- Deploy: `workerkit deploy examples/assets-site`

### queue-jobs

A queue producer and consumer with batches, retries and a dead-letter queue.

- Run: `workerkit dev examples/queue-jobs`
- Deploy: `workerkit deploy examples/queue-jobs`

### cron-ticker

A Cron Trigger that runs every minute.

- Run: `workerkit dev examples/cron-ticker`
- Deploy: `workerkit deploy examples/cron-ticker`

### workflow-demo

A Workflow: durable steps with sleeps and retries, started from a request.

- Run: `workerkit dev examples/workflow-demo`
- Deploy: `workerkit deploy examples/workflow-demo`

### ratelimit-api

A rate limit of three requests per minute per key (`429` after that).

- Run: `workerkit dev examples/ratelimit-api`
- Deploy: `workerkit deploy examples/ratelimit-api`

### env-secrets

Reads variables, secrets and version metadata from the environment.

- Run: `workerkit dev examples/env-secrets`
- Deploy: `workerkit deploy examples/env-secrets`

### send-email

Sends mail through the `send_email` binding (a simple message and a raw MIME one).

- Run: `workerkit dev examples/send-email`
- Deploy: `workerkit deploy examples/send-email`

### browser-shot

A Worker drives headless Chrome through the `browser` binding.

- Run: `workerkit dev examples/browser-shot`
- Deploy: `workerkit deploy examples/browser-shot`

### loader-sandbox

The Worker Loader in a sandbox: a loaded script answers, another is shown to have no network. Twins: `go-loader`, `rust-loader` (`/hello`, `/net`) and `php-bindings/php/loader.php`.

- Run: `workerkit dev examples/loader-sandbox`
- Deploy: `workerkit deploy examples/loader-sandbox`

### loader-and-stubs

The Worker Loader, `unsafe_eval`, and what an unsupported binding does when used.

- Run: `workerkit dev examples/loader-and-stubs`
- Deploy: `workerkit deploy examples/loader-and-stubs`

### services

Two Workers: `front` calls `back` by fetch and by RPC (service bindings).

- Run: `workerkit dev examples/services`
- Deploy: `workerkit deploy --example services` (deploys all its Workers)

### dispatch

A platform Worker that runs each customer's own Worker by name (dispatch namespaces).

- Run: `workerkit dev examples/dispatch`
- Deploy: `workerkit deploy --example dispatch` (deploys all its Workers)

### multi-worker

Three Workers: service bindings, a queue one produces and another consumes, and a Workflow.

- Run: `workerkit dev examples/multi-worker`
- Deploy: `workerkit deploy --example multi-worker` (deploys all its Workers)

### tail

A producer whose every invocation is reported to a consumer's `tail()` handler.

- Run: `workerkit dev examples/tail`
- Deploy: `workerkit deploy --example tail` (deploys all its Workers)

## Client SDKs

Programs that talk to actors from outside a Worker. Not deployable; run them beside a local workerkit.

### go-chat-client

Go: one chat action over HTTP, live events and an action over a WebSocket.

- Run: `workerkit serve --dir examples/actors-chat --addr 127.0.0.1:8100 &  cd workers && go run ./examples/go-chat-client -url http://127.0.0.1:8100 -worker actors-chat`
- Deploy: not deployable (a client program).

### go-state-store

A Go web server (with a demo page) that stores its state in an actor, not a database.

- Run: `workerkit serve --dir examples/actors-chat --addr 127.0.0.1:8100 &  cd workers && go run ./examples/go-state-store -actors http://127.0.0.1:8100 -worker actors-chat`
- Deploy: not deployable (a client program).

### go-streams

Go: append to, tail (long-poll) and read (SSE) a Durable Streams log.

- Run: `workerkit serve --dir examples/actors-workflow --addr 127.0.0.1:8100 &  cd workers && go run ./examples/go-streams -url http://127.0.0.1:8100 -worker actors-workflow`
- Deploy: not deployable (a client program).

### go-wasm-worker

Go compiled to WebAssembly and run inside a Worker on workerd.

- Run: `sh examples/go-wasm-worker/run.sh`
- Deploy: not deployable (a client program).

### rust-chat-cli

A Rust command-line chat client: say, history, watch, interactive chat.

- Run: `workerkit serve --dir examples/actors-chat --addr 127.0.0.1:8100 &  cd workers && WORKERKIT_URL=http://actors-chat.localhost:8100 cargo run -p rust-chat-cli -- say ann hi`
- Deploy: not deployable (a client program).

### rust-http-backend

A Rust HTTP server (with a demo page) that stores its state in an actor.

- Run: `workerkit serve --dir examples/actors-chat --addr 127.0.0.1:8100 &  cd workers && WORKERKIT_URL=http://actors-chat.localhost:8100 cargo run -p rust-http-backend`
- Deploy: not deployable (a client program).

## Use dply base from your language

Three complete apps that use a base Postgres, MySQL, SQLite (libSQL) and Valkey database and call an actor, one designed page per feature with a plain "what this shows" box. Each has a from-zero guide (`docs/guide/start-laravel.md`, `start-go.md`, `start-rust.md`) and a README. They run beside a local workerkit like the client examples above (`workerkit serve --dir examples/actors-chat --addr 127.0.0.1:8100`).

### laravel-base (`examples/laravel-base`)

Laravel 12: Eloquent and migrations on Postgres and MySQL, libSQL over its HTTP API, Valkey for cache and sessions, and an actor called with the PHP client in `sdk/php` (`composer require workerkit/actors`).

- Run: `cd examples/laravel-base && composer install && cp .env.example .env && php artisan key:generate && php artisan migrate && php artisan serve`
- Deploy: not deployable here (a client app).

### go-base-tour (`examples/go-base-tour`)

Go: `database/sql` on Postgres and MySQL, libSQL, Valkey with go-redis, and an actor through the [Go SDK](sdk-go.md).

- Run: `cd examples/go-base-tour && cp .env.example .env && go run .`
- Deploy: not deployable (a client app).

### rust-base-tour (`examples/rust-base-tour`)

Rust: blocking Postgres, MySQL, libSQL and Valkey clients (rustls) and an actor through the [Rust SDK](sdk-rust.md).

- Run: `cd examples/rust-base-tour && cp .env.example .env && cargo run`
- Deploy: not deployable (a client app).
