#!/bin/sh
# Runs examples/do-facets with a 1 s idle timeout: a facet's storage persists, and an alarm set on the parent
# wakes the sleeping worker.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/do-facets --addr 127.0.0.1:18106 --gateway 127.0.0.1:19134 --idle 1s >"${TMPDIR:-/tmp}/try-facets.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
c() { curl -s -H 'X-Worker: do-facets' "$@"; echo; }
c http://127.0.0.1:18106/; c http://127.0.0.1:18106/
c http://127.0.0.1:18106/alarm
sleep 6
c http://127.0.0.1:18106/
grep -E "woke|sleeping" "${TMPDIR:-/tmp}/try-facets.log"
