#!/bin/sh
# Runs examples/tail: the producer logs and throws, the consumer's tail() handler receives each invocation.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/tail/producer --dir examples/tail/consumer --addr 127.0.0.1:18104 --gateway 127.0.0.1:19132 >"${TMPDIR:-/tmp}/try-tail.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18104
curl -s -H 'X-Worker: tail-producer' $U/hello; curl -s -o /dev/null -w 'boom -> %{http_code}\n' -H 'X-Worker: tail-producer' $U/boom
sleep 2
curl -s -H 'X-Worker: tail-consumer' $U/ | python3 -c 'import json,sys; [print(json.dumps(e)) for e in sorted(json.load(sys.stdin), key=lambda e: e["url"])]'
