# 01 · Core

**Status:** planned · **Build step:** 1 · **Package:** `server/core` · **Depends on:** —

## Purpose
The base every other module stands on: configuration, the database, encryption helpers, background jobs and logging.

## Features
**v1**
- Config file plus environment variables. Secrets never go in the config.
- SQLite (WAL mode) with numbered migrations; each module owns its own migrations and tables.
- Event bus inside the process: modules publish events ("day closed", "entry saved"), and others subscribe (vault, notify).
- Background job runner: scheduled jobs (nightly, hourly) and one-off jobs, with retries and a job log.
- Encryption helpers:
  - a server master key for secrets such as API keys;
  - a key derived from a passphrase for the private space.
- Structured logging and a health check endpoint.
- Continuous backup with Litestream to Oracle Object Storage (S3-compatible). Backups are encrypted.

**Later**
- Admin view of jobs and events on the web.

## Data
- `jobs`, `job_runs`, `events_log` (short retention).

## Interfaces
- `core.DB`, `core.Bus.Publish/Subscribe`, `core.Jobs.Schedule`, `core.Crypto`.

## Open questions
- ~~Backup target~~ → Oracle Object Storage (S3-compatible, always free); optional second copy on R2.

## Changelog
- 2026-12-09 · Doc created from the architecture plan.
- 2026-12-09 · Hosting decided: Oracle Cloud Always Free (A1 ARM, Mumbai or Hyderabad); backups to Oracle Object Storage; domain erid.ajay-v11.tech.
- 2026-12-09 · Oracle account created: home region Hyderabad; VM sized 1 OCPU / 6 GB / 50 GB.
