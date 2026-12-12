#!/bin/sh
# Runs the bridge locally with everything the demos use, in the foreground (Ctrl-C stops all):
#   WORKERD_BIN=/path/to/workerd sh workers/examples/php-bindings/serve.sh
# Then: BRIDGE_URL=http://127.0.0.1:8787 BRIDGE_TOKEN=local-demo-token-0123456789 php workers/examples/php-bindings/php/kv.php
# R2 needs `minio` on PATH (else FILES is unreachable); AI answers from scripts/fake-openai.py.
# D1 needs libSQL sqld (D1_SQLD_URL, D1_SQLD_ADMIN_URL), Email needs SMTP_URL, Browser needs Chromium: without them those calls report an error.
set -e
here=$(cd "$(dirname "$0")" && pwd)
root=$here/../..
port=${BRIDGE_PORT:-8787}
tmp=$(mktemp -d /tmp/wkphp.XXXXXX)   # short: the admin unix socket path has a length limit
trap 'kill $(jobs -p) 2>/dev/null; rm -rf "$tmp"' EXIT INT TERM
export WORKERKIT_LOCAL_OUTBOUND=${WORKERKIT_LOCAL_OUTBOUND:-$([ -n "$PHP_URL" ] && echo 1)}   # a local PHP_URL is on loopback, which workerd's fetch refuses by default
export BRIDGE_TOKEN=${BRIDGE_TOKEN:-local-demo-token-0123456789}
(cd "$root" && go build -o "$tmp/workerkit" ./cmd/workerkit)
mkdir "$tmp/app" && cp -R "$here/bridge" "$here/back" "$here/customer" "$root/examples/actors-chat" "$tmp/app/"
printf 'BRIDGE_TOKEN=%s\nSECRETS_STORE__prod__php_demo_key=a-demo-secret\n' "$BRIDGE_TOKEN" > "$tmp/app/bridge/.dev.vars"
[ -z "$PHP_URL" ] || printf 'PHP_URL=%s\n' "$PHP_URL" >> "$tmp/app/bridge/.dev.vars"   # PHP receives queue, cron and tail events
python3 "$root/scripts/fake-openai.py" $((port + 20)) &
export AI_BASE_URL=http://127.0.0.1:$((port + 20)) AI_API_KEY=fake-key AI_MODEL_MAP='{"*":"local-chat","@cf/baai/bge-base-en-v1.5":"local-embed"}'
if command -v minio >/dev/null; then
  MINIO_ROOT_USER=minioadmin MINIO_ROOT_PASSWORD=minioadmin minio server "$tmp/s3" --address 127.0.0.1:$((port + 21)) --console-address 127.0.0.1:$((port + 22)) >"$tmp/minio.log" 2>&1 &
  python3 - "$((port + 21))" <<'PY'   # workerkit creates the bucket at start, so wait for minio
import socket, sys, time
for _ in range(60):
    try: socket.create_connection(("127.0.0.1", int(sys.argv[1])), 1).close(); break
    except OSError: time.sleep(0.5)
PY
  export R2_S3_ENDPOINT=http://127.0.0.1:$((port + 21)) R2_S3_ACCESS_KEY=minioadmin R2_S3_SECRET_KEY=minioadmin R2_S3_BUCKET=wkphp R2_S3_MAKE_BUCKET=1
fi
echo "bridge on http://127.0.0.1:$port (header X-Worker: php-bridge), token $BRIDGE_TOKEN"
"$tmp/workerkit" serve "$tmp/app" --listen 127.0.0.1:$port --gateway 127.0.0.1:$((port + 1)) --state "$tmp/state" --idle 600s &
wait $!
