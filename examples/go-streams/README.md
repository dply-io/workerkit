# go-streams

A Go program that writes to and reads from a Durable Streams log: an append-only log with offsets. It starts a long-poll tail, appends a record to release it, reads the log from the start, and then reads it again over Server-Sent Events. It shows the Go streams SDK (`sdk/go/streams`) beside the actors SDK (the log lives in the `log` actor of [actors-workflow](../actors-workflow)).

## Prerequisites

Go, a `workerd` binary in `WORKERD_BIN`, and a built `workerkit`.

## Run

```
# terminal 1
workerkit serve --dir workers/examples/actors-workflow --addr 127.0.0.1:8100 --gateway 127.0.0.1:9100 --state /tmp/wk-flow
# terminal 2
cd workers && go run ./examples/go-streams -url http://127.0.0.1:8100 -worker actors-workflow
```

Hosted: `-url https://actors.workers.base.dply.io/v1/actors-workflow` with `DPLY_ACTORS_TOKEN`, no `-worker`.

## Output (real run)

```
long-poll tail released by an append: "woke"
read from start: "woke", next offset 0000000000000001, up to date true
sse data: "woke"
```

## Not covered

Producer idempotency keys, closing a stream, JSON-mode streams.
