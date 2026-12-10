#!/bin/sh
# Runs examples/hyperdrive-pg against a dply base database on the local engine (API 127.0.0.1:8090,
# proxy 127.0.0.1:6432): creates database "workers-hd-demo", queries it through Hyperdrive, deletes it.
# ENGINE_TOKEN is sent as the bearer token when set.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
API="${BASE_API:-http://127.0.0.1:8090}"
auth() { [ -n "$ENGINE_TOKEN" ] && echo "Authorization: Bearer $ENGINE_TOKEN" || echo "X-None: 1"; }
DB=workers-hd-demo
curl -s -X DELETE -H "$(auth)" "$API/databases/$DB" >/dev/null 2>&1 || true
curl -s -X POST -H "$(auth)" -H 'Content-Type: application/json' -d "{\"name\":\"$DB\"}" "$API/databases" > "${TMPDIR:-/tmp}/hd-create.json"
URL=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["url"])' "${TMPDIR:-/tmp}/hd-create.json")
# the URL comes back for the public hostname; locally the proxy is on 6432
CONN=$(python3 -c 'import sys,re; u=sys.argv[1]; print(re.sub(r"@[^/]+/", "@127.0.0.1:6432/", u).split("?")[0])' "$URL")
export CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_DB="$CONN"
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/hyperdrive-pg --addr 127.0.0.1:18092 --gateway 127.0.0.1:19120 >"${TMPDIR:-/tmp}/try-hd.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null; curl -s -X DELETE -H "$(auth)" "$API/databases/$DB" >/dev/null 2>&1 || true' EXIT
sleep 1
c() { curl -s -H 'X-Worker: hyperdrive-pg' "$@"; echo; }
c http://127.0.0.1:18092/
c -X POST -d '{"text":"hello from a worker through hyperdrive"}' http://127.0.0.1:18092/notes
c -X POST -d '{"text":"it'"'"'s quoted"}' http://127.0.0.1:18092/notes
c http://127.0.0.1:18092/notes
