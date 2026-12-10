#!/bin/sh
# Runs examples/ai-chat against a fake OpenAI-compatible server. For a real endpoint set
# AI_BASE_URL, AI_API_KEY and AI_MODEL_MAP yourself (no keys belong in the repo) and skip the fake.
set -e
. "$(dirname "$0")/workerd-bin.sh"
cd "$(dirname "$0")/.."
python3 scripts/fake-openai.py 18101 &
FAKE=$!
export AI_BASE_URL=http://127.0.0.1:18101 AI_API_KEY=fake-key
export AI_MODEL_MAP='{"*":"local-chat","@cf/baai/bge-base-en-v1.5":"local-embed"}'
go build -o "${TMPDIR:-/tmp}/workerkit-bin" ./cmd/workerkit
"${TMPDIR:-/tmp}/workerkit-bin" serve --dir examples/ai-chat --addr 127.0.0.1:18098 --gateway 127.0.0.1:19126 >"${TMPDIR:-/tmp}/try-ai.log" 2>&1 &
PID=$!
trap 'kill $PID $FAKE 2>/dev/null' EXIT
sleep 1
c() { curl -s -H 'X-Worker: ai-chat' "$@"; echo; }
c "http://127.0.0.1:18098/chat?q=what%20is%20dply"
c "http://127.0.0.1:18098/stream?q=stream%20me"
c "http://127.0.0.1:18098/embed?q=abc,hello"
