#!/bin/sh
# Runs examples/kv-notes through workerkit and prints each answer.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/kv-notes --addr 127.0.0.1:18082 --gateway 127.0.0.1:19102 >/dev/null 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
c() { curl -s -H 'X-Worker: kv-notes' "$@"; echo; }
for id in a1 a2 a3 b1; do c -X PUT -d "note $id" http://127.0.0.1:18082/notes/$id >/dev/null; done
c http://127.0.0.1:18082/notes/a1
c "http://127.0.0.1:18082/notes?prefix=a"
c -X DELETE http://127.0.0.1:18082/notes/a1
c -o /dev/null -w '%{http_code}' http://127.0.0.1:18082/notes/a1
