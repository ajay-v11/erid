#!/usr/bin/env bash
# Build Erid for the VM and install it.  Usage: deploy/deploy.sh <ssh-host>
# The host is the VM's Tailscale name (or its public IP before Tailscale is up).
set -euo pipefail
HOST="${1:?usage: deploy.sh <ssh-host>}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(git -C "$ROOT" describe --always --dirty)"
OUT="$(mktemp -d)"

case "$(ssh "ubuntu@$HOST" uname -m)" in
  aarch64) ARCH=arm64 ;;
  x86_64) ARCH=amd64 ;;
  *) echo "unknown server arch"; exit 1 ;;
esac
echo "== build the web app"
make -C "$ROOT" web

echo "== build $VERSION for linux/$ARCH"
(cd "$ROOT/server" && GOOS=linux GOARCH=$ARCH CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X github.com/ajay-v11/erid/server/core.Version=$VERSION" \
  -o "$OUT/erid" ./cmd/erid)

echo "== copy to $HOST"
scp -q "$OUT/erid" "$ROOT/deploy/erid-cli" "$ROOT/deploy/erid.service" "$ROOT/deploy/Caddyfile" "$ROOT/deploy/erid.env.example" "ubuntu@$HOST:/tmp/"

echo "== install and restart"
ssh "ubuntu@$HOST" 'set -e
  sudo install -d -m 0755 /usr/local/lib/erid
  sudo install -m 0755 /tmp/erid /usr/local/lib/erid/erid
  sudo install -m 0755 /tmp/erid-cli /usr/local/bin/erid
  sudo install -m 0644 /tmp/erid.service /etc/systemd/system/erid.service
  [ -f /etc/erid/erid.env ] || sudo install -o root -g erid -m 0640 /tmp/erid.env.example /etc/erid/erid.env
  sudo install -m 0644 /tmp/Caddyfile /etc/caddy/Caddyfile
  sudo systemctl daemon-reload
  sudo systemctl enable --now erid
  sudo systemctl restart erid
  sudo systemctl reload caddy
  rm -f /tmp/erid /tmp/erid-cli /tmp/erid.service /tmp/Caddyfile /tmp/erid.env.example
  sleep 1; curl -fsS http://127.0.0.1:8080/healthz'
rm -rf "$OUT"
