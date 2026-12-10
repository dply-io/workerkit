#!/bin/sh
# Runs examples/cron-ticker (idle timeout 2 s) across the next minute boundary and prints the runs.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/cron-ticker --addr 127.0.0.1:18087 --gateway 127.0.0.1:19107 --idle 2s >"${TMPDIR:-/tmp}/try-cron.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
wait_s=$((63 - $(date -u +%S | sed "s/^0//")))
echo "waiting ${wait_s}s for the next minute boundary (the worker sleeps meanwhile)"
sleep "$wait_s"
curl -s -H 'X-Worker: cron-ticker' http://127.0.0.1:18087/; echo
grep -E "woke|sleeping" "${TMPDIR:-/tmp}/try-cron.log"
