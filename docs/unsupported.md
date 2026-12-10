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
