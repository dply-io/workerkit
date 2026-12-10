#!/bin/sh
# Runs examples/send-email against an SMTP server: Paddock's mail catcher on 127.0.0.1:1025
# by default (look at the messages in its mail UI), or SMTP_URL=smtp://user:pass@host:port.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
export SMTP_URL="${SMTP_URL:-smtp://127.0.0.1:1025}" EMAIL_ALLOW_ANY_FROM="${EMAIL_ALLOW_ANY_FROM:-1}"
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/send-email --addr 127.0.0.1:18099 --gateway 127.0.0.1:19127 >"${TMPDIR:-/tmp}/try-email.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
c() { curl -s -H 'X-Worker: send-email' "$@"; echo; }
c http://127.0.0.1:18099/simple
c http://127.0.0.1:18099/raw
