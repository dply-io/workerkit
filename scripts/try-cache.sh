#!/bin/sh
# Runs examples/cache-api: the second request for the same URL is served from the Cache API.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/cache-api --addr 127.0.0.1:18097 --gateway 127.0.0.1:19125 >"${TMPDIR:-/tmp}/try-cache.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
g() { curl -s -D - -H 'X-Worker: cache-api' "$@" | grep -iE '^(x-source|x-origin-calls|computed)' | tr -d '\r' | tr '\n' ' '; echo; }
echo "1st:"; g "http://127.0.0.1:18097/slow?n=1"
echo "2nd:"; g "http://127.0.0.1:18097/slow?n=1"
echo "other url:"; g "http://127.0.0.1:18097/slow?n=2"
echo "delete:"; curl -s -X DELETE -H 'X-Worker: cache-api' "http://127.0.0.1:18097/slow?n=1"; echo
echo "after delete:"; g "http://127.0.0.1:18097/slow?n=1"
echo "named cache, twice:"; g "http://127.0.0.1:18097/named?n=9"; g "http://127.0.0.1:18097/named?n=9"
