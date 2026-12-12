#!/bin/sh
# Builds a workers-rs example into <example>/dist/: worker.js (worker-build's bundle) + index_bg.wasm.
#   sh workers/scripts/build-rust-worker.sh rust-kv
# Needs rustup's toolchain with the wasm32-unknown-unknown target, and `cargo install worker-build`.
# Output stays out of workers/examples (Go embeds that directory): cargo's target dir is workers/target-wasm.
set -e
here="$(cd "$(dirname "$0")/.." && pwd)"
dir="$here/examples/${1:?usage: build-rust-worker.sh <example>}"
export PATH="$HOME/.cargo/bin:$PATH" CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$here/target-wasm}"
cd "$dir"
worker-build --release >/dev/null 2>&1
mkdir -p dist
cp build/index.js dist/worker.js
cp build/index_bg.wasm dist/index_bg.wasm
rm -rf build
ls -l dist/index_bg.wasm | awk '{print "index_bg.wasm", $5, "bytes"}'
