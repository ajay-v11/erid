# 01 · Core

**Status:** building · **Build step:** 1 · **Package:** `server/core` · **Depends on:** —

## Purpose
The base every other module stands on: configuration, the database, encryption helpers, background jobs and logging.

## Features
**v1 (step 1)**
- Config from environment variables and a systemd env file. Secrets never go in the config.
- SQLite (`modernc.org/sqlite`, pure Go): `core.OpenDB(dataDir)` opens `erid.db` with WAL, foreign keys on, a 5 s busy timeout, synchronous NORMAL and `BEGIN IMMEDIATE` transactions. The pool holds one connection (single writer; one user makes that free), so code must never touch the `*sql.DB` while holding a transaction from it. The `erid` CLI opens the same file and waits on the busy timeout.
- Migrations: `core.Migrate(ctx, db, sets...)`. Each module passes a `core.Migrations{Module, FS}` of numbered `NNNN_name.sql` files from its own `embed.FS`. Applied versions are kept in `schema_migrations(module, version, applied_at)`. Each file runs in one transaction with its record, so it's all or nothing, and re-running is a no-op.
- Structured logging (never secrets), a `/healthz` endpoint, clean shutdown.
- A simple timer for clean-up work (expired pairing codes and sessions): for now the auth module's own ticker goroutine (`auth.RunPruner`, every 10 minutes).
- Backups (`server/backup`, built): every hour inside `erid serve` (first run 3 minutes after start), plus `erid backup now` and `erid backup status`.
  - Database: a `VACUUM INTO` snapshot (on the one connection, so other queries wait their turn), gzipped, encrypted with `age` (`filippo.io/age` v1.4.0) to the post-quantum hybrid recipient(s) in `ERID_BACKUP_RECIPIENTS_FILE` (default `/etc/erid/backup.agepub`). The private key never sits on the server. Object `db/<UTC yyyy-mm-dd>/<UTC HHMMSS>.db.gz.age`.
  - Photos: each file in `ERID_DATA_DIR/photos/` encrypted and uploaded once as `photos/<id>.age`, before the snapshot. Photos deleted locally stay in the backup.
  - Destinations, each independent: Oracle Object Storage through a write-only pre-authenticated request (plain PUT, no SDK), and Cloudflare R2 through the S3 API with SigV4 signing (standard library). Uploads stream from disk, with timeouts and up to 3 attempts with backoff; redirects are never followed.
  - Secrets in `ERID_BACKUP_SECRETS_FILE` (default `/etc/erid/backup.env`, root:erid 0640): `ORACLE_PAR_URL`, `R2_ACCOUNT_ID`, `R2_BUCKET`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `HEALTHCHECK_URL`. Never logged; every error is scrubbed of them. A missing file or a destination without its keys is skipped with one warning, so dev runs with no backup config.
  - Health: healthchecks.io is pinged after every run, `/fail` unless every configured destination succeeded.
  - Restore on the Mac: `deploy/restore.md` and `deploy/restore-latest.sh` (Oracle download, decrypt, `PRAGMA integrity_check`). A restore drill before step 1 is done.
- Server setup (runbook in this doc once written): Ubuntu on the A1 VM; SSH only over Tailscale; firewall open for 80/443 only; Caddy with HTTPS and security headers in front of Go on 127.0.0.1; an `erid` system user under systemd; automatic OS updates with reboots; time sync on.

- Master key (step 4): `core.Box` seals small secrets with AES-256-GCM (`v1` + nonce + ciphertext, a purpose string bound as associated data). The key is 32 random bytes in base64 at `ERID_MASTER_KEY_FILE` (default `/etc/erid/master.key`, root:erid 0640), never in config or git; a copy goes in the break-glass kit. `erid master-key init` creates one and never overwrites. `make dev` makes a dev-only key in `.dev-data/`.

**Later (built when a module first needs it)**
- Passphrase-derived key for the private space: step 6.
- Event bus and a job runner with retries: when a module subscribes to events or needs scheduled jobs.
- Admin view of jobs and events on the web.

## Data
- No tables of its own in step 1 beyond the migrations record (`schema_migrations`).
- Backup (its own migrations, module `backup`): `backup_runs(id, started_at, finished_at, ok, detail)` with `detail` as JSON (snapshot key, each destination's `ok` or redacted error, photo counts), pruned to 30 days; `backup_uploaded(dest, photo_id, at)`.

## Interfaces
- `core.DB`, `core.Config`, `core.Log`, `core.Box` (`LoadBox`, `NewBox`, `WriteMasterKey`, `Seal`, `Open`); later `core.Bus`, `core.Jobs`.
- `backup.New(db, Options)`, `Run(ctx)`, `RunLoop(ctx, first, every)`, `Status(ctx, n)`, `backup.Migrations()`.

## Open questions
- ~~Backup target~~ → Oracle Object Storage plus Cloudflare R2, as encrypted hourly snapshots (Litestream dropped: no encryption in v0.5).

## Changelog
- 2026-12-09 · Doc created from the architecture plan.
- 2026-12-09 · Hosting decided: Oracle Cloud Always Free (A1 ARM, Mumbai or Hyderabad); backups to Oracle Object Storage; domain erid.ajay-v11.tech.
- 2026-12-09 · Oracle account created: home region Hyderabad; VM sized 1 OCPU / 6 GB / 50 GB.
- 2026-12-10 · Step 1 plan reviewed twice (Claude and GPT): Litestream replaced by hourly age-encrypted snapshots to Oracle + R2; SSH over Tailscale; event bus, job runner and master-key crypto deferred until a module needs them.
- 2026-12-10 · Building: Go module `server/` with config, `/healthz` and clean shutdown; deploy files in `deploy/` (systemd unit, Caddyfile, VM setup and deploy scripts). Oracle network created.
- 2026-12-10 · A1 had no capacity in Hyderabad, so Erid runs on the Always Free AMD micro VM for now (1 OCPU burst, 1 GB RAM + 2 GB swap, 50 GB, Ubuntu 24.04 Minimal). Set up with `deploy/setup.sh`, joined to Tailscale as `erid`, hello-world deployed behind Caddy.
- 2026-12-10 · Live at https://erid.ajay-v11.tech (Let's Encrypt via Caddy). Public SSH closed in the Oracle security list; SSH and deploys go over Tailscale (`make deploy HOST=erid.tailf67c00.ts.net`).
- 2026-12-10 · Database and migrations built: `core.OpenDB` (WAL, one connection, immediate transactions) and `core.Migrate` with per-module embedded migrations and `schema_migrations`; tests included. `api/openapi.yaml` added as the API source of truth, Go types generated by oapi-codegen v2.9.0 (`make gen`).
- 2026-12-11 · Backups built (`server/backup`): hourly age-encrypted (post-quantum) DB snapshots and photos to Oracle through a write-only PAR and to R2 via SigV4, healthchecks.io pings, `erid backup now/status`, restore runbook and `deploy/restore-latest.sh`.
- 2026-12-11 · Backups live: hourly snapshots reach both Oracle and R2, healthchecks.io pings OK; restore drill on the Mac passed (deploy/restore-latest.sh, integrity ok). Write-only Oracle link expires 2027-12-11.
- 2026-12-19 · Master key built: `core.Box` (AES-256-GCM), `ERID_MASTER_KEY_FILE`, `erid master-key init`. Auth's TOTP secret still uses `PlainBox`; moving it over is a separate auth change.
