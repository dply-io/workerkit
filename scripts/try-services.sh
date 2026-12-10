#!/bin/sh
# Runs two workers (examples/services/front and back); front calls back by fetch and RPC.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/services/front --dir examples/services/back --addr 127.0.0.1:18089 --gateway 127.0.0.1:19109 --idle 3s >"${TMPDIR:-/tmp}/try-services.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
for p in fetch add types greet exports boom; do curl -s -H 'X-Worker: svc-front' http://127.0.0.1:18089/$p; echo; done
grep -E "woke" "${TMPDIR:-/tmp}/try-services.log"
