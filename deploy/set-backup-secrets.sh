#!/usr/bin/env bash
# Write /etc/erid/backup.env on the server without the secrets ever
# appearing on screen or in shell history. Run in a normal terminal:
#   deploy/set-backup-secrets.sh <ssh-host> <oracle-par-url-file>
set -euo pipefail
HOST="${1:?usage: set-backup-secrets.sh <ssh-host> <oracle-par-url-file>}"
PAR_FILE="${2:?usage: set-backup-secrets.sh <ssh-host> <oracle-par-url-file>}"

ORACLE_PAR_URL="$(tr -d '\n' < "$PAR_FILE")"
read -rp  "R2 account ID: " R2_ACCOUNT_ID
read -rp  "R2 bucket [erid-backups]: " R2_BUCKET; R2_BUCKET="${R2_BUCKET:-erid-backups}"
read -rsp "R2 Access Key ID (hidden): " R2_ACCESS_KEY_ID; echo
[ "$R2_ACCESS_KEY_ID" != "$R2_ACCOUNT_ID" ] || { echo "That is the Account ID, not the Access Key ID (under \"S3 clients\" on the token page). Nothing saved."; exit 1; }
read -rsp "R2 Secret Access Key, the 64-character one (hidden): " R2_SECRET_ACCESS_KEY; echo
[ "${#R2_SECRET_ACCESS_KEY}" -eq 64 ] || { echo "That secret is ${#R2_SECRET_ACCESS_KEY} characters; R2 secrets are exactly 64. Paste it once. Nothing saved."; exit 1; }
[ "$R2_SECRET_ACCESS_KEY" != "$R2_ACCESS_KEY_ID" ] || { echo "The secret is the same as the key ID. Nothing saved."; exit 1; }
read -rsp "healthchecks.io ping URL (hidden): " HEALTHCHECK_URL; echo

printf 'ORACLE_PAR_URL=%s\nR2_ACCOUNT_ID=%s\nR2_BUCKET=%s\nR2_ACCESS_KEY_ID=%s\nR2_SECRET_ACCESS_KEY=%s\nHEALTHCHECK_URL=%s\n' \
  "$ORACLE_PAR_URL" "$R2_ACCOUNT_ID" "$R2_BUCKET" "$R2_ACCESS_KEY_ID" "$R2_SECRET_ACCESS_KEY" "$HEALTHCHECK_URL" |
  ssh "ubuntu@$HOST" 'sudo sh -c "umask 027; cat > /etc/erid/backup.env; chown root:erid /etc/erid/backup.env; chmod 0640 /etc/erid/backup.env" && echo saved /etc/erid/backup.env'
