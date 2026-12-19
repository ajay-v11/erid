#!/usr/bin/env bash
# One command for local development: the Go server and the Vite app together,
# on a separate local database (.dev-data/), never the real one.
# Open http://localhost:5173. Ctrl-C stops both.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export ERID_ADDR=127.0.0.1:8080
export ERID_ORIGIN=http://localhost:5173
export ERID_DATA_DIR="$ROOT/.dev-data"
export ERID_BACKUP_SECRETS_FILE=/dev/null   # never back up dev data
export ERID_MASTER_KEY_FILE="$ERID_DATA_DIR/master.key"   # dev-only key, seals dev API keys
mkdir -p "$ERID_DATA_DIR"
[ -f "$ERID_MASTER_KEY_FILE" ] || (cd "$ROOT/server" && go run ./cmd/erid master-key init >/dev/null)
[ -d "$ROOT/node_modules" ] || (cd "$ROOT" && pnpm install)

(cd "$ROOT/server" && go run ./cmd/erid serve) &
SERVER=$!
trap 'kill $SERVER 2>/dev/null; wait $SERVER 2>/dev/null' EXIT INT TERM
until curl -fsS http://127.0.0.1:8080/healthz >/dev/null 2>&1; do sleep 0.5; done
echo
echo "  Erid (dev) → http://localhost:5173"
echo "  Pair this browser:  make dev-pair CODE=<code shown>"
echo "  Then setup code:    make dev-setup"
echo
cd "$ROOT" && pnpm dev
