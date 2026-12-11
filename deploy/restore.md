# Backups and restore

Erid backs itself up every hour (first run three minutes after start; `erid backup now` on the server for one now, `erid backup status` for the last runs). Each run uploads, to both Oracle Object Storage and Cloudflare R2:

- `db/<UTC yyyy-mm-dd>/<UTC HHMMSS>.db.gz.age`: a `VACUUM INTO` snapshot of `erid.db`, gzipped, then encrypted with age;
- `photos/<id>.age`: each journal photo, encrypted, uploaded once. Photos deleted in Erid stay in the backup.

Everything is encrypted on the server to the public key in `/etc/erid/backup.agepub`. The private key (`~/.config/erid/backup.agekey` on the Mac, and in the break-glass kit) never goes on the server. Restores run on the Mac.

## One-time setup

1. Key, on the Mac: `mkdir -p ~/.config/erid && age-keygen -o ~/.config/erid/backup.agekey` (age 1.4 makes a post-quantum hybrid key by default, `age1pq1…`). Put the private key in the password manager. Copy the public key (`age-keygen -y ~/.config/erid/backup.agekey`) to the VM as `/etc/erid/backup.agepub` (root:erid 0640).
2. Oracle: a private bucket `erid-backups`, and a pre-authenticated request on it with access type **Permit object writes** (write only, no listing or reads), with a far expiry date. Note when it expires.
3. R2: a bucket `erid-backups` and an API token with **Object Read & Write** on that bucket only.
4. healthchecks.io: a check with period 1 hour and grace about 2 hours.
5. On the VM, `/etc/erid/backup.env` (root:erid 0640). `deploy/set-backup-secrets.sh <host> <par-url-file>` writes it without the secrets showing on screen:

   ```
   ORACLE_PAR_URL=https://objectstorage.ap-hyderabad-1.oraclecloud.com/p/<token>/n/<namespace>/b/erid-backups/o/
   R2_ACCOUNT_ID=<account id>
   R2_BUCKET=erid-backups
   R2_ACCESS_KEY_ID=<token access key id>
   R2_SECRET_ACCESS_KEY=<token secret>
   HEALTHCHECK_URL=https://hc-ping.com/<uuid>
   ```

   Then `sudo systemctl restart erid`, `erid backup now`, `erid backup status`.
6. Retention: the server can't delete (the PAR is write only), so set a lifecycle rule on each bucket to delete `db/` objects after, say, 60 days. Leave `photos/` alone.

## Restore the database (Mac)

The quick way, from Oracle: `deploy/restore-latest.sh [out-dir]`. It finds the newest `db/` object, downloads it, decrypts it and runs `PRAGMA integrity_check`.

By hand:

```sh
# Oracle
oci os object list --bucket-name erid-backups --prefix db/ --all --fields name --query 'data[].name'
oci os object get --bucket-name erid-backups --name db/2026-12-11/093015.db.gz.age --file erid.db.gz.age
# or R2 (wrangler can't list; take the key from `erid backup status` or the dashboard)
wrangler r2 object get erid-backups/db/2026-12-11/093015.db.gz.age --remote --file erid.db.gz.age

age -d -i ~/.config/erid/backup.agekey erid.db.gz.age | gunzip > erid.db
sqlite3 erid.db 'PRAGMA integrity_check'   # must print ok
```

## Restore photos (Mac)

```sh
oci os object bulk-download --bucket-name erid-backups --prefix photos/ --download-dir enc
mkdir -p photos
for f in enc/photos/*.age; do
  age -d -i ~/.config/erid/backup.agekey "$f" > "photos/$(basename "$f" .age)"
done
```

From R2, `wrangler r2 object get erid-backups/photos/<id>.age --remote --file <id>.age` per photo (ids are in the `photos` table of the restored database).

## Put it back on a VM

1. Set up the VM as usual (`deploy/setup.sh`, then `make deploy`), and stop Erid: `sudo systemctl stop erid`.
2. Copy in the database and photos, and remove any old WAL files:

   ```sh
   scp erid.db ubuntu@<vm>:/tmp/ && scp -r photos ubuntu@<vm>:/tmp/
   sudo rm -f /var/lib/erid/erid.db-wal /var/lib/erid/erid.db-shm
   sudo install -o erid -g erid -m 0600 /tmp/erid.db /var/lib/erid/erid.db
   sudo rm -rf /var/lib/erid/photos && sudo mv /tmp/photos /var/lib/erid/photos
   sudo chown -R erid:erid /var/lib/erid/photos && sudo chmod 0700 /var/lib/erid/photos
   ```

3. Restore `/etc/erid/backup.agepub` and `/etc/erid/backup.env`, then `sudo systemctl start erid`.
4. If the devices changed (new phone, lost laptop): `erid auth reset-signin --keep <id>` (`erid auth devices` lists them).

The restored database remembers which photos are already uploaded, so the next run sends only new ones. If you point it at new, empty buckets, clear that first so every photo goes up again: `sqlite3 /var/lib/erid/erid.db 'DELETE FROM backup_uploaded'` (as the erid user, with Erid stopped).

## Drill

Restore the latest snapshot and photos on the Mac every few months, check `integrity_check`, and open a few photos.
