#!/bin/sh
# Cold-start check for the local stack: serve examples/kv-counter with a 2 s idle timeout,
# send a request to the sleeping worker N times and print time-to-first-200 for each.
#   WORKERD_BIN=/path/to/workerd VALKEY_ADDR=127.0.0.1:16379 sh scripts/coldstart.sh [N]
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
N=${1:-6}
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
LOG="${TMPDIR:-/tmp}/workerkit-coldstart.log"
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/kv-counter --addr 127.0.0.1:18080 --gateway 127.0.0.1:19100 --idle 2s >"$LOG" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
i=0
while [ $i -lt "$N" ]; do
  curl -s -o /dev/null -w "cold request $((i+1)): %{time_total}s  body: " -H 'X-Worker: kv-counter' http://127.0.0.1:18080/
  curl -s -H 'X-Worker: kv-counter' http://127.0.0.1:18080/
  curl -s -o /dev/null -w "warm: %{time_total}s\n" -H 'X-Worker: kv-counter' http://127.0.0.1:18080/
  [ $i -eq 0 ] && ps -axo rss,command | awk '/[w]orkerd serve/ {printf "awake workerd RSS: %.0f MB\n", $1/1024}'
  sleep 4 # idle 2 s + reaper tick: the worker is asleep again
  i=$((i+1))
done
grep -E "woke|sleeping" "$LOG"
