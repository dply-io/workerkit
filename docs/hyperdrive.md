# Hyperdrive

```toml
[[hyperdrive]]
binding = "DB"
id = "dply-base-demo"
localConnectionString = "postgres://app.demo:pw@127.0.0.1:6432/app"   # local runs only
```

`env.DB.connectionString`, `.host`, `.port`, `.user`, `.password`, `.database` and `.connect()` work as on Cloudflare, so `pg`, `postgres` and `mysql2` run unchanged. The binding hands the worker a placeholder host (`<id>.hyperdrive.local`); workerd routes connections to it to the real database, so the worker never holds a route to anything else, and the host holds the real connection string.

Pointing it at dply base: use the database's connection URL (`postgres://app.<name>:<password>@<name>.base.dply.io:5432/app`, from the dashboard or `POST /databases`). The worker's connection wakes the database like any client. TLS is on for every non-private host (workerd verifies the certificate, so use the real `*.base.dply.io` name), off for loopback and private addresses, and `?sslmode=disable` or `?sslmode=require` overrides it. MySQL (`mysql://`) works the same through the base MySQL gateway.

Where the connection string comes from. On the SaaS host only the stored value counts (`PUT /workers/{name}/hyperdrive/{binding}` with `{"connection_string": "..."}`, write-only like a secret; `DELETE` removes it): `localConnectionString` in `wrangler.toml` is ignored there. The `workerkit` CLI (development on your machine) also reads `CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_<BINDING>` and `localConnectionString`, and may reach loopback. A binding with no usable string is bound to an explanatory string and fails when used.

## Where a worker may connect

A Hyperdrive binding is a raw TCP path out of the worker's pod, so the SaaS host checks the target twice, when the string is stored and again each time the worker starts: the host name is resolved, and every address it resolves to must be public. Loopback, private (RFC 1918), carrier-grade NAT (100.64/10), link-local (including the cloud metadata address 169.254.169.254), unique-local (fc00::/7), unspecified, multicast, reserved and documentation ranges are refused, as is a name with even one such record, and IPv4-mapped IPv6 forms are unwrapped first. The checked IP is written into the worker's config in place of the name, so a DNS change after the check cannot redirect the connection; TLS still verifies the certificate for the original name.

The operator can allow specific private targets, for example the dply base proxy's internal address, with `HYPERDRIVE_ALLOWED` on the engine: a comma-separated list of `CIDR`, `CIDR:port`, `ip:port`, `host` or `host:port`. An entry with a port allows only that port (`10.96.4.7:6432` does not allow Valkey on `10.96.4.7:6379`). The default is empty: nothing private is reachable.

Defence in depth: run the worker pods under an egress NetworkPolicy that allows only DNS, the binding gateway, the public internet minus private ranges, and the base proxy's address and port. The checks above stop a tenant from asking for an internal address; the NetworkPolicy keeps working if a check ever has a hole (W6, Kubernetes driver). The connection string is encrypted at rest with the worker's secrets, never listed (the bindings listing shows `id` only), and written only to the 0600 config that is removed once workerd has loaded it.

Differences: no connection pooling or query caching yet (each worker connection is one database connection; use the pooler hostname when 3.6 lands, and mind `max_connections` on small sizes), `id` is only a label here (the connection string, not the id, decides where it connects).

Sample: `examples/hyperdrive-pg` (a small SCRAM-SHA-256 Postgres client, so it needs no npm packages; it creates a table and inserts and reads rows), `sh scripts/try-hyperdrive.sh`. The script creates a throwaway database `workers-hd-demo` on the local engine (API `127.0.0.1:8090`, proxy `127.0.0.1:6432`; set `ENGINE_TOKEN` if the engine needs one), runs the worker against it, and deletes the database at the end. Tests: `go test ./workerd ./host`.
