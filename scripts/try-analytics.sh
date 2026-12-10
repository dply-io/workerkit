#!/bin/sh
# Runs examples/analytics-hits: records page hits, then reads them back with SQL. Needs sqld as for D1
# (see d1.md): D1_SQLD_URL and D1_SQLD_ADMIN_URL default to the local container's ports.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
export D1_SQLD_URL="${D1_SQLD_URL:-http://127.0.0.1:18090}" D1_SQLD_ADMIN_URL="${D1_SQLD_ADMIN_URL:-http://127.0.0.1:18091}"
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/analytics-hits --addr 127.0.0.1:18101 --gateway 127.0.0.1:19129 >"${TMPDIR:-/tmp}/try-analytics.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18101
for p in home pricing home docs home pricing; do curl -s -H 'X-Worker: analytics-hits' "$U/page/$p?from=ad" >/dev/null; done
sleep 1
q() { printf '%s\n  -> ' "$1"; curl -s -X POST --data "$1" $U/_dev/analytics/sql; echo; }
q "SELECT index1 AS page, SUM(_sample_interval) AS hits FROM page_hits GROUP BY index1 ORDER BY hits DESC"
q "SELECT COUNT(*) AS n, blob2 AS source FROM page_hits GROUP BY blob2"
q "SELECT 1; DROP TABLE page_hits"
