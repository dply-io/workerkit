#!/bin/sh
# Runs examples/d1-users through workerkit against sqld (libSQL) started with namespaces:
#   docker run -d --rm --name wk-sqld -p 127.0.0.1:18090:8080 -p 127.0.0.1:18091:9090 \
#     ghcr.io/tursodatabase/libsql-server:latest sqld --http-listen-addr 0.0.0.0:8080 \
#     --admin-listen-addr 0.0.0.0:9090 --enable-namespaces
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
export D1_SQLD_URL="${D1_SQLD_URL:-http://127.0.0.1:18090}" D1_SQLD_ADMIN_URL="${D1_SQLD_ADMIN_URL:-http://127.0.0.1:18091}"
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/d1-users --addr 127.0.0.1:18084 --gateway 127.0.0.1:19104 >"${TMPDIR:-/tmp}/try-d1.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18084
c() { curl -s -H 'X-Worker: d1-users' "$@"; echo; }
c -X POST -d '{"name":"ann"}' $U/users
c -X POST -d '{"name":"bob"}' $U/users
c $U/users
c $U/users/2
c $U/raw
c -X POST $U/batch
c $U/fail
