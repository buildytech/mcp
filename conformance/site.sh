#!/usr/bin/env bash
# Builds a BuildY starter, runs it in managed mode on PostgreSQL with one preset's demo content,
# mints throwaway tokens for the contract presets with the site's own CLI, and runs the conformance
# suite against it. Used by this repository's compat workflow and by the starters' CI.
#
#   DATABASE_URL=postgres://site:site@127.0.0.1:5432/site_blog \
#     conformance/site.sh <go|rust> <starter-dir> <preset> [port] [report.json]
#
# The database must be empty. Tokens live in this process only and are never printed.
set -euo pipefail

LANG_="${1:?usage: conformance/site.sh <go|rust> <starter-dir> <preset> [port] [report.json]}"
DIR="$(cd "${2:?starter dir}" && pwd)"
PRESET="${3:?preset}"
PORT="${4:-18790}"
REPORT="${5:-}"
HERE="$(cd "$(dirname "$0")/.." && pwd)"
: "${DATABASE_URL:?DATABASE_URL must point at an empty PostgreSQL database}"

case "$LANG_" in
  go) (cd "$DIR" && go build -o site .) && BIN="$DIR/site" ;;
  rust)
    (cd "$DIR" && cargo build --features laravel-rust/database-postgres,fasty-admin/postgres)
    BIN="${CARGO_TARGET_DIR:-$DIR/target}/debug/site"
    ;;
  *) echo "unknown starter language $LANG_" >&2; exit 2 ;;
esac

DATA="$(mktemp -d)"
export DATABASE_URL DB_CONNECTION=postgres BUILDY_MANAGED=1 BUILDY_LOCALE=en APP_PRESET="$PRESET" APP_DATA_DIR="$DATA" SERVER_PORT="$PORT"
cd "$DIR"
"$BIN" dev >"$DATA/site.log" 2>&1 &
PID=$!
cleanup() {
  kill "$PID" 2>/dev/null || true
  pkill -P "$PID" 2>/dev/null || true
  rm -rf "$DATA"
}
trap cleanup EXIT
for _ in $(seq 1 300); do curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
if ! curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then
  echo "the site did not start"; tail -n 60 "$DATA/site.log"; exit 1
fi

scopes() { bun -e "const c=require('$HERE/contract/tools.json');console.log(c.presets.find(p=>p.id==='$1').scopes.join(','))"; }
mint() {
  "$BIN" managed:token-create --name "conformance-$1" --scopes "$(scopes "$1")" --days 1 2>>"$DATA/site.log" |
    grep '^{' | bun -e 'const j=JSON.parse(await Bun.stdin.text());process.stdout.write(j.token)'
}
export MCP_BASE_URL="http://127.0.0.1:$PORT"
MCP_TOKEN_EDITOR="$(mint editor)"
MCP_TOKEN_RECOMMENDED="$(mint recommended)"
MCP_TOKEN_READ="$(mint read)"
export MCP_TOKEN_EDITOR MCP_TOKEN_RECOMMENDED MCP_TOKEN_READ
[[ -n "$REPORT" ]] && export MCP_REPORT="$REPORT"
rc=0
(cd "$HERE" && bun conformance/run.ts) || rc=$?
if [[ "$rc" != 0 ]]; then echo "--- site log"; tail -n 40 "$DATA/site.log"; fi
exit "$rc"
