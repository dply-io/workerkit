#!/bin/sh
# Runs examples/assets-site: files come from the host (the worker stays asleep), the rest from the worker.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/assets-site --addr 127.0.0.1:18093 --gateway 127.0.0.1:19121 >"${TMPDIR:-/tmp}/try-assets.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18093
c() { curl -s -H 'X-Worker: assets-site' "$@"; }
echo "--- files (no wake yet)"; c $U/; c $U/about; c $U/docs/
printf 'redirect /docs -> '; curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' -H 'X-Worker: assets-site' $U/docs
printf 'redirect /old-about -> '; curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' -H 'X-Worker: assets-site' $U/old-about
curl -sI -H 'X-Worker: assets-site' $U/app.css | grep -iE '^(content-type|x-from|cache-control|etag)'
echo "wakes so far: $(grep -c woke "${TMPDIR:-/tmp}/try-assets.log")"
echo "--- worker"; c $U/api/hello; echo; c $U/from-assets
echo "wakes now: $(grep -c woke "${TMPDIR:-/tmp}/try-assets.log")"
