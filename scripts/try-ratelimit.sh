#!/bin/sh
# Runs examples/ratelimit-api: five requests for one key (3 allowed), then another key.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/ratelimit-api --addr 127.0.0.1:18094 --gateway 127.0.0.1:19122 >"${TMPDIR:-/tmp}/try-ratelimit.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
K=run$$
for i in 1 2 3 4 5; do curl -s -o /dev/null -w "$K request $i: %{http_code}\n" -H 'X-Worker: ratelimit-api' "http://127.0.0.1:18094/?key=$K"; done
curl -s -o /dev/null -w "other key: %{http_code}\n" -H 'X-Worker: ratelimit-api' "http://127.0.0.1:18094/?key=other$K"
