#!/bin/sh
# Cold start of a worker as a pod on OrbStack's local Kubernetes (never another cluster: the context is
# fixed here and the benchmark checks the node name). Needs the image: see workers/deploy/workerd.Dockerfile.
#   sh workers/scripts/bench-pod.sh [runs]
set -e
cd "$(dirname "$0")/../.."
kubectl --context orbstack get namespace dply-workers >/dev/null 2>&1 || kubectl --context orbstack create namespace dply-workers
kubectl --context orbstack proxy --port 8011 >/dev/null 2>&1 &
PX=$!
trap 'kill $PX 2>/dev/null' EXIT
sleep 2
go run ./cmd/workers-bench --driver kube --runs "${1:-10}" --dir workers/examples/kv-counter
