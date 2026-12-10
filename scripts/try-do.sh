#!/bin/sh
# Runs examples/do-counter with a 2 s idle timeout: counts survive the worker sleeping,
# and an alarm set before sleeping fires after the next wake.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/do-counter --addr 127.0.0.1:18086 --gateway 127.0.0.1:19106 --idle 2s >"${TMPDIR:-/tmp}/try-do.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18086
c() { curl -s -H 'X-Worker: do-counter' "$@"; echo; }
c $U/hit/a; c $U/hit/a; c $U/hit/b
c "$U/alarm/a?in=4"
echo "-- sleeping 8 s: the worker sleeps after 2 s idle, the alarm comes due at 4 s while it is asleep"
sleep 8
grep -c sleeping "${TMPDIR:-/tmp}/try-do.log" | sed 's/^/sleeps so far: /'
c $U/state/a
sleep 1
c $U/state/a
c $U/state/b
python3 "$(dirname "$0")/wsecho.py" 127.0.0.1 18086 /ws/a do-counter hello again
grep -E "woke|sleeping" "${TMPDIR:-/tmp}/try-do.log"
