# 01 · Core

**Status:** building · **Build step:** 1 · **Package:** `server/core` · **Depends on:** —

## Purpose
The base every other module stands on: configuration, the database, encryption helpers, background jobs and logging.

## Features
**v1 (step 1)**
- Config from environment variables and a systemd env file. Secrets never go in the config.
- SQLite (WAL mode, `modernc.org/sqlite`) with numbered migrations; each module owns its own migrations and tables.
- Structured logging (never secrets), a `/healthz` endpoint, clean shutdown.
- A simple timer for clean-up work (expired pairing codes and sessions).
- Backups: every hour a `VACUUM INTO` snapshot, encrypted with `age` to a public key (the private key never sits on the server), uploaded to a private Oracle Object Storage bucket and to Cloudflare R2. A healthchecks.io ping alerts if backups stop. A restore script, and a restore drill before step 1 is done.
- Server setup (runbook in this doc once written): Ubuntu on the A1 VM; SSH only over Tailscale; firewall open for 80/443 only; Caddy with HTTPS and security headers in front of Go on 127.0.0.1; an `erid` system user under systemd; automatic OS updates with reboots; time sync on.

**Later (built when a module first needs it)**
- Encryption helper with a server master key (AES-256-GCM, key file outside config and git, copy kept offline): step 4, for API keys.
- Passphrase-derived key for the private space: step 6.
- Event bus and a job runner with retries: when a module subscribes to events or needs scheduled jobs.
- Admin view of jobs and events on the web.

## Data
- No tables of its own in step 1 beyond the migrations record (`schema_migrations`).

## Interfaces
- `core.DB`, `core.Config`, `core.Log`; later `core.Crypto`, `core.Bus`, `core.Jobs`.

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
