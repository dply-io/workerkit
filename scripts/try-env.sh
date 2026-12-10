#!/bin/sh
# Runs examples/env-secrets: vars, a .dev.vars secret and version metadata.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/env-secrets --addr 127.0.0.1:18088 --gateway 127.0.0.1:19108 >"${TMPDIR:-/tmp}/try-env.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
curl -s -H 'X-Worker: env-secrets' http://127.0.0.1:18088/; echo
