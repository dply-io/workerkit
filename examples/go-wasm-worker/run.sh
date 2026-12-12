#!/bin/sh
# Builds the Go program to WASI and runs it in bare workerd (127.0.0.1:$PORT, default 18095). Needs the Go toolchain
# and a workerd binary (WORKERD_BIN). `workerkit serve` cannot load it yet: see README in docs/workers/sdk-go.md.
#   sh run.sh &  ;  wget -qO- --post-data '{"text":"a b a"}' http://127.0.0.1:${PORT:-18095}/
set -e
cd "$(dirname "$0")"
mkdir -p dist
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -ldflags="-s -w" -o dist/go.wasm ./go
cp shim.js dist/worker.js
cat > dist/config.capnp <<EOF
using Workerd = import "/workerd/workerd.capnp";
const config :Workerd.Config = (
  services = [(name = "main", worker = (modules = [(name = "worker.js", esModule = embed "worker.js"), (name = "./go.wasm", wasm = embed "go.wasm")], compatibilityDate = "2025-01-01"))],
  sockets = [(name = "http", address = "127.0.0.1:${PORT:-18095}", http = (), service = "main")]
);
EOF
cd dist && exec "${WORKERD_BIN:-workerd}" serve config.capnp
