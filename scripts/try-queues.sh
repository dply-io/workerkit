#!/bin/sh
# Runs examples/queue-jobs: sends jobs, waits for the consumers, prints what they logged.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/queue-jobs --addr 127.0.0.1:18085 --gateway 127.0.0.1:19105 --idle 3s >"${TMPDIR:-/tmp}/try-queues.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18085
c() { curl -s -H 'X-Worker: queue-jobs' "$@"; echo; }
c -X POST -d '{"n":1}' $U/send
c -X POST -d '{"n":2,"fail":true}' $U/send
c -X POST $U/batch
sleep 9
c $U/log
grep -E "woke|sleeping" "${TMPDIR:-/tmp}/try-queues.log" | head -6
