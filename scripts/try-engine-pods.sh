#!/bin/sh
# The engine's Workers API on real pods (OrbStack's Kubernetes only): deploy, wake, sleep (pod gone), wake, delete.
set -e
cd "$(dirname "$0")/../.."
kubectl --context orbstack get namespace dply-workers >/dev/null 2>&1 || kubectl --context orbstack create namespace dply-workers
kubectl --context orbstack proxy --port 8011 >/dev/null 2>&1 &
PX=$!
trap 'kill $PX 2>/dev/null' EXIT
sleep 2
KUBE_PROXY=http://127.0.0.1:8011 go test -count=1 -v -run EngineAPIOnPods ./workersaas 2>&1 | grep -E "^(---|ok|FAIL|\s+engine_pods_test)" 
