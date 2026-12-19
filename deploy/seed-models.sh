#!/usr/bin/env bash
# Set up Erid's AI models from the Mac: providers and their keys, the
# catalogue, each profile's model and fallback, the monthly budget and the
# USD→INR rate. Safe to run again: it updates what exists.
#
#   deploy/seed-models.sh <ssh-host>     the server (runs `erid models ...` over ssh)
#   deploy/seed-models.sh --dev          the local `make dev` database (.dev-data/)
#
# Keys come from this Mac's environment: SARVAM_API_KEY, DEEPSEEK_API_KEY,
# XAI_API_KEY, ANTHROPIC_API_KEY. Each is piped over stdin, never put on a
# command line, printed or written to a file. An unset one is skipped; a
# provider saved by an earlier run keeps its key.
#
# Prices are per million tokens, as billed: Sarvam in rupees (before GST),
# the rest in US dollars. Checked 2026-12-19:
#   Sarvam deepseekv4.1-flash-1214  ₹14 in, ₹0.25 cached, ₹55 out (tin, Sarvam /v2/models)
#   DeepSeek deepseek-v4-flash      $0.30 in, $0.006 cached, $1.20 out (peak; api-docs.deepseek.com)
#   xAI grok-4.3 / grok-4.20        $1.25 in, $0.20 cached, $2.50 out (under 200k prompt; docs.x.ai)
#   Claude opus/sonnet/haiku 5.5    $4/$0.20/$20, $2/$0.10/$10, $0.10/$0.01/$0.50 (platform.claude.com)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

BUDGET_INR=500
USD_INR=92   # mid-December 2026; change any time with `erid models set-rate`

case "${1:-}" in
  "" | -h | --help)
    sed -n '2,10p' "$0"; exit 2 ;;
  --dev)
    export ERID_ORIGIN=http://localhost:5173 ERID_DATA_DIR="$ROOT/.dev-data" \
      ERID_BACKUP_SECRETS_FILE=/dev/null ERID_MASTER_KEY_FILE="$ROOT/.dev-data/master.key"
    mkdir -p "$ERID_DATA_DIR"
    TMP="$(mktemp -d)"; BIN="$TMP/erid"
    trap 'rm -f "$BIN"; rmdir "$TMP"' EXIT
    (cd "$ROOT/server" && go build -o "$BIN" ./cmd/erid)
    [ -f "$ERID_MASTER_KEY_FILE" ] || "$BIN" master-key init >/dev/null
    erid() { "$BIN" models "$@"; }
    WHERE="the local dev database" ;;
  *)
    HOST="$1"
    # /usr/local/bin/erid on the server runs as the erid user with
    # /etc/erid/erid.env (deploy/erid-cli). Arguments are shell-quoted for
    # the remote shell; stdin passes through ssh and sudo.
    erid() { ssh "ubuntu@$HOST" "erid models $(printf '%q ' "$@")"; }
    WHERE="$HOST" ;;
esac

echo "== AI models on $WHERE"

# provider <name> <kind> <base-url> <env var>
provider() {
  local name="$1" kind="$2" url="$3" var="$4"
  if [ -n "${!var:-}" ]; then
    printenv "$var" | erid add-provider "$name" "$kind" "$url"
    erid test "$name" </dev/null || echo "   (check the $name key; the rest goes on)"
  else
    echo "-- $var is not set: skipping the $name key"
  fi
}
provider sarvam    sarvam    https://api.sarvam.ai/v2     SARVAM_API_KEY
provider deepseek  openai    https://api.deepseek.com     DEEPSEEK_API_KEY
provider xai       openai    https://api.x.ai/v1          XAI_API_KEY
provider anthropic anthropic https://api.anthropic.com/v1 ANTHROPIC_API_KEY

PROVIDERS="$(erid providers </dev/null | awk 'NR > 1 { print $2 }')"
have() { grep -qx "$1" <<<"$PROVIDERS"; }

if have sarvam; then
  # Thinking off, like the DeepSeek fallback: quicker, cheaper chat.
  erid add-model sarvam deepseekv4.1-flash-1214 --name "DeepSeek V4.1 Flash (Sarvam)" \
    --context 1048576 --vision --currency INR --input 14 --cached 0.25 --output 55 \
    --request '{"reasoning_effort":"none"}' </dev/null
fi
if have deepseek; then
  erid add-model deepseek deepseek-v4-flash --name "DeepSeek V4 Flash" \
    --context 1048576 --currency USD --input 0.30 --cached 0.006 --output 1.20 \
    --request '{"thinking":{"type":"disabled"}}' </dev/null
fi
if have xai; then
  # xAI reports each request's exact cost; these prices are the backup.
  erid add-model xai grok-4.3 --name "Grok 4.3" \
    --context 1000000 --currency USD --input 1.25 --cached 0.20 --output 2.50 </dev/null
  erid add-model xai grok-4.20-0309-non-reasoning --name "Grok 4.20 (fast)" \
    --context 1000000 --currency USD --input 1.25 --cached 0.20 --output 2.50 </dev/null
fi
if have anthropic; then
  erid add-model anthropic claude-opus-5-5 --name "Claude Opus 5.5" --context 1000000 --vision \
    --currency USD --input 4 --cached 0.20 --output 20 </dev/null
  erid add-model anthropic claude-sonnet-5-5 --name "Claude Sonnet 5.5" --context 1000000 --vision \
    --currency USD --input 2 --cached 0.10 --output 10 </dev/null
  # Prompts over 100k tokens cost 5x on Haiku 5.5; not modelled here.
  erid add-model anthropic claude-haiku-5-5 --name "Claude Haiku 5.5" --context 1000000 --vision \
    --currency USD --input 0.10 --cached 0.01 --output 0.50 </dev/null
fi

for profile in main nightly_plan summaries; do
  if have sarvam; then
    erid set-default "$profile" sarvam deepseekv4.1-flash-1214 </dev/null
    if have deepseek; then erid set-fallback "$profile" deepseek deepseek-v4-flash </dev/null
    elif have xai; then erid set-fallback "$profile" xai grok-4.20-0309-non-reasoning </dev/null; fi
  elif have deepseek; then
    echo "-- no Sarvam provider: $profile uses DeepSeek until SARVAM_API_KEY is set and this runs again"
    erid set-default "$profile" deepseek deepseek-v4-flash </dev/null
  fi
done

erid set-budget "$BUDGET_INR" </dev/null
erid set-rate "$USD_INR" </dev/null

echo
erid defaults </dev/null
echo "Private Rocky has no model yet: erid models set-default private <provider> <model>"
