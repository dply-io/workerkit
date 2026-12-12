#!/bin/sh
exec "$(dirname "$0")/../../../sdk/go/worker/build.sh" "$(dirname "$0")"
