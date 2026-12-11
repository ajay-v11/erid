#!/usr/bin/env bash
# Download the newest database backup from Oracle, decrypt it and check it.
# Runs on the owner's Mac (needs the oci CLI, age and the backup key).
#   deploy/restore-latest.sh [out-dir]
# Env: ERID_BACKUP_BUCKET (default erid-backups),
#      ERID_BACKUP_KEY (default ~/.config/erid/backup.agekey).
# See deploy/restore.md for photos, R2 and putting it back on a VM.
set -euo pipefail
umask 077
BUCKET="${ERID_BACKUP_BUCKET:-erid-backups}"
KEY="${ERID_BACKUP_KEY:-$HOME/.config/erid/backup.agekey}"
OUT="${1:-./erid-restore-$(date +%Y%m%d-%H%M%S)}"

[ -f "$KEY" ] || { echo "no age key at $KEY" >&2; exit 1; }
mkdir -p "$OUT"

echo "== find the latest snapshot in $BUCKET"
LATEST="$(oci os object list --bucket-name "$BUCKET" --prefix db/ --all --fields name \
  --query 'data[].name' 2>/dev/null | grep -o '"db/[^"]*"' | tr -d '"' | sort | tail -n1 || true)"
[ -n "$LATEST" ] || { echo "no db/ objects in $BUCKET (is the oci CLI set up?)" >&2; exit 1; }
echo "   $LATEST"

echo "== download"
oci os object get --bucket-name "$BUCKET" --name "$LATEST" --file "$OUT/erid.db.gz.age" >/dev/null

echo "== decrypt"
age -d -i "$KEY" "$OUT/erid.db.gz.age" | gunzip > "$OUT/erid.db"
rm -f "$OUT/erid.db.gz.age"

echo "== integrity check"
CHECK="$(sqlite3 "$OUT/erid.db" 'PRAGMA integrity_check')"
if [ "$CHECK" != "ok" ]; then
  echo "$CHECK" >&2
  echo "FAILED: $OUT/erid.db is damaged" >&2
  exit 1
fi
echo "   ok"
sqlite3 "$OUT/erid.db" '.tables'
echo "== restored $LATEST to $OUT/erid.db"
