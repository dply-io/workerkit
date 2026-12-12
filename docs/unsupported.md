# Products dply base does not have

These bindings load, so a wrangler config that declares them still deploys, and throw `<Product> is not supported on dply base` the moment code uses them (any property access on the binding). Same behavior as OpenOrange.

| Product | wrangler key |
|---|---|
| Vectorize | `vectorize` |
| Images | `images` |
| Media Transformations | `media` |
| Stream | `stream` |
| Pipelines | `pipelines` |
| AI Search | `ai_search`, `ai_search_namespaces` |
| mTLS certificates | `mtls_certificates` |
| VPC services | `vpc_services` |
| legacy blobs | `blobs` |

Vectorize (pgvector in dply base), Images, mTLS and AI Search are planned; the rest have no backing planned. A binding listing shows these with type `unsupported`.

Sample: `examples/loader-and-stubs` (`/vectors`, `/images`).

## Actors features workerkit does not have

Not in `@workerkit/actors`, `@workerkit/workflows` or `@workerkit/streams` ([actors.md](actors.md)):

- Multi-node control plane, node pools and peers: actors run in one workerd process per worker, on one host.
- Actor forking (copying a live actor's state into a new actor).
- Client SDKs other than JavaScript: no Swift, Rust or Effect packages.
- Framework hook packages (React and the like); use `createClient` directly.
- A client inside an actor (`c.client`): call another actor with the worker's own Durable Object binding or `createClient`.
- Listing or searching actors by tags or metadata; the [inspector](actors-inspector.md) lists every actor by name and key.
- A raw WebSocket handler and an auth hook for connections beyond `onBeforeConnect`.
- A web inspector UI (the inspector is HTTP only).
- A reliable `onSleep` hook on `workerkit serve` ([actors-state.md](actors-state.md#lifecycle)).
