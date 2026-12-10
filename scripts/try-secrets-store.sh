#!/bin/sh
# Runs examples/secrets-store: the binding reads a secret from the org's store (set from .dev.vars locally).
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/secrets-store --addr 127.0.0.1:18103 --gateway 127.0.0.1:19131 >"${TMPDIR:-/tmp}/try-ss.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
curl -s -H 'X-Worker: secrets-store' http://127.0.0.1:18103/; echo
