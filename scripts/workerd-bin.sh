# Sourced by the try-*.sh scripts: find a workerd binary when WORKERD_BIN is not set
# (the darwin one that came with the OpenOrange install in ../eval/orange, else PATH).
if [ -z "$WORKERD_BIN" ]; then
  for f in "$(dirname "$0")"/../../eval/orange/node_modules/.pnpm/@cloudflare+workerd-*/node_modules/@cloudflare/workerd-*/bin/workerd; do
    [ -x "$f" ] && WORKERD_BIN="$(cd "$(dirname "$f")" && pwd)/workerd"
  done
  export WORKERD_BIN
fi
