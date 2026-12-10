#!/bin/sh
# Runs examples/r2-files through workerkit against an S3 endpoint (default: the local
# SeaweedFS from neon/docker-compose.s3.yml on :8333; any key works there).
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
export R2_S3_ENDPOINT="${R2_S3_ENDPOINT:-http://127.0.0.1:8333}" R2_S3_BUCKET="${R2_S3_BUCKET:-workers-r2-demo}" R2_S3_MAKE_BUCKET=1
export R2_S3_ACCESS_KEY="${R2_S3_ACCESS_KEY:-local}" R2_S3_SECRET_KEY="${R2_S3_SECRET_KEY:-local}"
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/r2-files --addr 127.0.0.1:18083 --gateway 127.0.0.1:19103 >"${TMPDIR:-/tmp}/try-r2.log" 2>&1 &
PID=$!
trap 'kill $PID 2>/dev/null' EXIT
sleep 1
U=http://127.0.0.1:18083
c() { curl -s -H 'X-Worker: r2-files' "$@"; echo; }
c -X PUT -H 'content-type: text/plain' -d 'hello world' $U/f/demo/hello.txt
c -X PUT -d 'x' $U/f/demo/sub/a
c -X PUT -d 'y' $U/f/demo/sub/b
c $U/f/demo/hello.txt
c -H 'range: bytes=6-10' $U/f/demo/hello.txt
curl -sI -H "X-Worker: r2-files" $U/f/demo/hello.txt | grep -i "^content-length"
c "$U/list?prefix=demo/&delimiter=/"
c -X POST $U/multipart/demo/big
c -X DELETE $U/f/demo/hello.txt
c -o /dev/null -w '%{http_code}' $U/f/demo/hello.txt
for k in demo/sub/a demo/sub/b demo/big; do curl -s -X DELETE -H 'X-Worker: r2-files' $U/f/$k >/dev/null; done
