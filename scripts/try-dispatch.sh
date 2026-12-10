#!/bin/sh
# Runs examples/dispatch: a platform worker dispatches to customer workers by name.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/dispatch/platform --dir examples/dispatch/acme --dir examples/dispatch/bob --addr 127.0.0.1:18105 --gateway 127.0.0.1:19133 >"${TMPDIR:-/tmp}/try-dispatch.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
for p in acme/index bob/pricing nobody/x; do curl -s -H 'X-Worker: dispatch-platform' "http://127.0.0.1:18105/$p"; done
