#!/usr/bin/env bash
# Build Erid for the VM and install it.  Usage: deploy/deploy.sh <ssh-host>
# The host is the VM's Tailscale name.
#
# Only what is on GitHub ships: the working tree must be clean, HEAD must be
# pushed to its upstream, and the build runs from a fresh checkout of that
# commit, so what's live always matches a commit on GitHub.
set -euo pipefail
HOST="${1:?usage: deploy.sh <ssh-host>}"
REPO="$(cd "$(dirname "$0")/.." && pwd)"

echo "== check the commit is clean and pushed"
if [ -n "$(git -C "$REPO" status --porcelain)" ]; then
  echo "Uncommitted changes. Commit (and push) first:"; git -C "$REPO" status --short; exit 1
fi
git -C "$REPO" fetch --quiet
UPSTREAM="$(git -C "$REPO" rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>/dev/null)" ||
  { echo "This branch has no upstream on GitHub. Push it first."; exit 1; }
if [ "$(git -C "$REPO" rev-parse HEAD)" != "$(git -C "$REPO" rev-parse "$UPSTREAM")" ]; then
  echo "HEAD isn't the same as $UPSTREAM. Push (or pull) first."; exit 1
fi
COMMIT="$(git -C "$REPO" rev-parse --short HEAD)"

WORK="$(mktemp -d)"
trap 'git -C "$REPO" worktree remove --force "$WORK/src" >/dev/null 2>&1 || true; rm -rf "$WORK"' EXIT
echo "== fresh checkout of $COMMIT"
git -C "$REPO" worktree add --quiet --detach "$WORK/src" "$COMMIT"
ROOT="$WORK/src"

case "$(ssh "ubuntu@$HOST" uname -m)" in
  aarch64) ARCH=arm64 ;;
  x86_64) ARCH=amd64 ;;
  *) echo "unknown server arch"; exit 1 ;;
esac

echo "== build the web app"
(cd "$ROOT" && pnpm install --frozen-lockfile --prefer-offline --silent)
make -C "$ROOT" web

echo "== build $COMMIT for linux/$ARCH"
(cd "$ROOT/server" && GOOS=linux GOARCH=$ARCH CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X github.com/ajay-v11/erid/server/core.Version=$COMMIT" \
  -o "$WORK/erid" ./cmd/erid)

echo "== copy to $HOST"
scp -q "$WORK/erid" "$ROOT/deploy/erid-cli" "$ROOT/deploy/erid.service" "$ROOT/deploy/erid-keepbusy.service" \
  "$ROOT/deploy/Caddyfile" "$ROOT/deploy/erid.env.example" "ubuntu@$HOST:/tmp/"

echo "== install and restart"
ssh "ubuntu@$HOST" 'set -e
  sudo install -d -m 0755 /usr/local/lib/erid
  sudo install -m 0755 /tmp/erid /usr/local/lib/erid/erid
  sudo install -m 0755 /tmp/erid-cli /usr/local/bin/erid
  sudo install -m 0644 /tmp/erid.service /tmp/erid-keepbusy.service /etc/systemd/system/
  [ -f /etc/erid/erid.env ] || sudo install -o root -g erid -m 0640 /tmp/erid.env.example /etc/erid/erid.env
  sudo install -m 0644 /tmp/Caddyfile /etc/caddy/Caddyfile
  sudo systemctl daemon-reload
  sudo systemctl enable --now erid erid-keepbusy
  sudo systemctl restart erid
  sudo systemctl reload caddy
  rm -f /tmp/erid /tmp/erid-cli /tmp/erid.service /tmp/erid-keepbusy.service /tmp/Caddyfile /tmp/erid.env.example
  sleep 1; curl -fsS http://127.0.0.1:8080/healthz'
