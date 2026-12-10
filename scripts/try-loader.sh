#!/bin/sh
# Runs examples/loader-and-stubs: a Worker Loader runs code from a string; unsupported products throw only when used.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/loader-and-stubs --addr 127.0.0.1:18102 --gateway 127.0.0.1:19130 >"${TMPDIR:-/tmp}/try-loader.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
c() { curl -s -H 'X-Worker: loader-and-stubs' "$@"; echo; }
c "http://127.0.0.1:18102/"
c "http://127.0.0.1:18102/run?x=21"
c "http://127.0.0.1:18102/eval"
c "http://127.0.0.1:18102/vectors"
c "http://127.0.0.1:18102/images"
