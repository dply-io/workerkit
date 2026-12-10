#!/bin/sh
# Runs examples/browser-shot against a headless Chrome started here (a shared browser: development only,
# hence BROWSER_ALLOW_SHARED=1). In production set BROWSER_WS_URL to a provider that starts a
# browser per connection.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
PROFILE=$(mktemp -d "${TMPDIR:-/tmp}/chrome-profile-XXXXXX")
"$CHROME" --headless=new --remote-debugging-port=18333 --user-data-dir="$PROFILE" --no-first-run --no-default-browser-check about:blank >"${TMPDIR:-/tmp}/try-chrome.log" 2>&1 &
CH=$!
export BROWSER_CDP_URL=http://127.0.0.1:18333 BROWSER_ALLOW_SHARED=1
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/browser-shot --addr 127.0.0.1:18100 --gateway 127.0.0.1:19128 >"${TMPDIR:-/tmp}/try-browser.log" 2>&1 &
PID=$!
trap 'kill $PID $CH 2>/dev/null' EXIT
for i in $(seq 1 60); do curl -s -o /dev/null http://127.0.0.1:18333/json/version && break; sleep 0.5; done
curl -s -H 'X-Worker: browser-shot' http://127.0.0.1:18100/; echo
