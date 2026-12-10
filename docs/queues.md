# Queues

```toml
[[queues.producers]]
binding = "JOBS"
queue = "jobs"

[[queues.consumers]]
queue = "jobs"
max_batch_size = 10        # default 5, up to 100
max_batch_timeout = 5      # seconds to wait for a full batch, default 1
max_retries = 3            # default 3: a message gets 4 attempts
retry_delay = 0            # seconds before a retried message is due again
dead_letter_queue = "dead" # another queue of the same tenant
```

Producer: `send` (text, json, bytes, v8; `delaySeconds`) and `sendBatch` (up to 100 messages, 128 KB each). Consumer: the worker's `queue(batch, env, ctx)` handler gets `batch.messages` with `ack()`, `retry({delaySeconds})`, `ackAll()` and `retryAll()`, and `attempts` (1 on the first delivery). A handler that throws retries every message that was not explicitly acked. After the last attempt a message goes to the dead-letter queue, or is dropped without one. A consumer queue can itself be a dead-letter queue (see the sample).

A consumer wakes its worker: when messages are due, the broker starts the sleeping worker, delivers the batch through the worker's entry shim, and the worker sleeps again after the idle time.

Backing: Valkey, one sorted set per queue (message id scored by due time) and a hash per message. A delivery leases the batch for two minutes by pushing its score into the future, so a crashed worker's messages come back (at-least-once). It is a sorted set and not a stream because delays, per-message retry and leases are one `ZADD` each; ids are time-ordered so messages due together stay in order. Without `VALKEY_ADDR` the queues live in memory.

Differences: no per-queue `delivery_delay` setting; no queue pause/purge API; one consumer worker per queue name per tenant; messages are kept 4 days in Valkey, as on Cloudflare's free plan; `backlogBytes` is reported as 0.

How the handler runs: workerd only exposes `queue()` and `scheduled()` through a service binding, so every worker is started as two services: an entry worker (`workerd.EntryJS`) in front of yours. The entry forwards requests untouched and runs your handlers when the host calls its `/__dply/` routes with a per-start secret; those routes are not reachable from outside.

Sample: `examples/queue-jobs`, `sh scripts/try-queues.sh`. Tests: `go test ./queues` (memory; `VALKEY_ADDR` adds Valkey).
