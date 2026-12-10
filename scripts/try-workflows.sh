#!/bin/sh
# Runs examples/workflow-demo with a 2 s idle timeout: the workflow retries a step, sleeps 3 s
# (the worker goes to sleep), waits for an approval event, and finishes. The log shows each
# step's code ran once (the retried one three times), never again on replay.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/workflow-demo --addr 127.0.0.1:18096 --gateway 127.0.0.1:19124 --idle 2s >"${TMPDIR:-/tmp}/try-wf.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18096
c() { curl -s -H 'X-Worker: workflow-demo' "$@"; echo; }
ID=$(curl -s -H 'X-Worker: workflow-demo' $U/start | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
echo "started $ID"
sleep 1; c "$U/status?id=$ID"
sleep 7; echo "after the sleep (worker slept meanwhile):"; c "$U/status?id=$ID"
c "$U/approve?id=$ID"
sleep 2; c "$U/status?id=$ID"
c $U/log
grep -E "woke|sleeping" "${TMPDIR:-/tmp}/try-wf.log"
