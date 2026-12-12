#!/bin/sh
# Builds a Go worker example: build.sh <example dir>  (run from anywhere; the dir holds go/ and wrangler.toml)
#   .dist/go.wasm   the Go program (GOOS=js GOARCH=wasm, standard toolchain, stdlib only)
#   .dist/worker.js Go's wasm_exec.js + shim.js + the example's own JS glue (<dir>/glue/*.js: Durable Object,
#                  WorkflowEntrypoint or WorkerEntrypoint classes, which Go cannot define)
# .dist/ is generated and not committed (a dot directory, so the examples package does not embed it).
set -e
here="$(cd "$(dirname "$0")" && pwd)"
cd "${1:?usage: build.sh <example dir>}"
mkdir -p .dist
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o .dist/go.wasm ./go
cat "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$here/shim.js" $(ls glue/*.js 2>/dev/null) > .dist/worker.js
ls -l .dist/go.wasm | awk '{print "go.wasm", $5, "bytes"}'
