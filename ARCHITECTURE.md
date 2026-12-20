# Erid — architecture

Status: approved by the owner, 2026-12-09.
Personal app, one user, never published. Design is locked in `design/locked/v1-2026-12-09/`.
Per-module detail lives in [`docs/modules/`](docs/modules/); the docs index is [`docs/README.md`](docs/README.md).

**Principle: modular, built one module at a time.**
- Each module has its own package, its own interface, its own tables and its own doc.
- Modules talk only through interfaces and events, never through each other's tables.
- A module can be switched off, or left unbuilt, without breaking the rest.
- Each module is built, tested and used for a while before the next one starts.

## 1. Shape
- **One repo** (pnpm workspace for the TypeScript parts):
  - `server/`: Go, one binary.
  - `packages/core/`: TypeScript with **no UI**. It holds the generated API client, domain logic, state and React hooks, and is shared by every client.
  - `web/`: the React + Vite app, which is both the phone UI and the desktop UI.
  - `android/`: the Capacitor Android project, with native Kotlin widgets.
  - `docs/`: product and module docs.
  - `design/`: the locked designs.
- **Backend:** Go, one binary with background jobs in the same process. SQLite (WAL mode), with hourly encrypted snapshots to object storage.
- **Shared types:** the API is described once (OpenAPI) and the TypeScript client is generated from it.
- **Models:** cloud models only. Nothing runs on local hardware.

## 2. Clients
**Decision (2026-12-09):** start with **Capacitor** (the web UI inside a real Android app) plus **native Kotlin widgets**. **React Native (Expo)** is the planned fallback: once the app is built to a decent point, if the feel (animations, transitions, gestures) isn't good enough, the phone UI gets rewritten in React Native.

**Phone: the Android app (Capacitor)**
- A real installable app (an APK, sideloaded) that runs the `web/` UI.
- Native plugins: push notifications, background sync, haptics, biometric unlock, share sheet ("save to Erid"), status bar and splash screen.
- **Widgets:** native Kotlin with Jetpack Glance in `android/`. They read the same API and are updated from the app and by push. Candidates include today's tasks, mood, the phase ring and Rocky's line. The widget list is in [android](docs/modules/13-android.md).
- A PWA install is still possible as a stopgap before the Android app exists.

**Laptop: the web app**
- The same `web/` code in a browser, with the wider layouts (for example `DesktopHome`).
- **Web-only areas:** these routes exist only on the web. On the phone, Settings shows "manage on web" for them.
  - AI providers and API keys
  - model catalogue
  - usage
  - vault settings
  - data export
  - device management
- **Sensitive screens** (API keys, private space) ask for the passkey or biometrics again.

**Keeping the React Native switch cheap (a rule from day one)**
- All logic lives in `packages/core`: the API client, data fetching and caching, domain rules (scores, placing targets on days), state and hooks. Screens in `web/` only render and handle input.
- No business logic inside components. No browser-only APIs inside `packages/core`.
- Design tokens are kept as plain data (JSON or TS), so React Native styles can use the same values.
- The widgets are native in both paths, so they survive a switch.
- If the switch happens, only `web/`'s phone screens are rebuilt in React Native, with the sky and silk effects rebuilt in Skia. The desktop web UI stays.

## 3. Modules

| # | Module | Doc | Build step |
|---|---|---|---|
| 01 | Core | [core](docs/modules/01-core.md) | 1 |
| 02 | Auth | [auth](docs/modules/02-auth.md) | 1 |
| 03 | Journal | [journal](docs/modules/03-journal.md) | 2 |
| 04 | Planning | [plans](docs/modules/04-plans.md) | 3 |
| 05 | AI models (providers, keys, catalogue, usage) | [models](docs/modules/05-models.md) | 4 |
| 06 | Agent engine (adapted from tin) | [agent](docs/modules/06-agent.md) | 5 |
| 07 | Rocky profiles (main, private) | [rocky](docs/modules/07-rocky.md) | 5 / 6 |
| 08 | Obsidian vault (optional) | [vault](docs/modules/08-vault.md) | 7 |
| 09 | Private space | [private](docs/modules/09-private.md) | 6 |
| 10 | Image generation | [imagegen](docs/modules/10-imagegen.md) | 6 |
| 11 | Memories | [memories](docs/modules/11-memories.md) | 8 |
| 12 | Notifications | [notify](docs/modules/12-notify.md) | 8 |
| 13 | Android app + widgets (client) | [android](docs/modules/13-android.md) | after 3 |

**Events:** modules publish events such as `journal.entry_saved` and `plans.day_closed`. Optional modules (vault, notify, Rocky) subscribe. So Journal and Planning work fully before Rocky or Obsidian exist, and pick up new behaviour when those arrive.

**Rocky's tools (2026-12-19):** a module never imports the agent engine. A tool pack (`server/plans/planstools`, `server/journal/journaltools`) wraps the module's typed methods as tools and gives the engine an `Applier` (`Preview`, `Apply`, `Undo` over the module's own JSON ops). Reads answer the model; logs apply at once with a receipt and Undo; proposals wait for a tap. The engine holds no database transaction while it waits on a model or a tool (the server has one SQLite connection).

**Rocky's prompt (2026-12-20):** fixed blocks first (Erid, the mode, the persona), so they cache; anything that changes per turn (the time, today's plan) is a brief sent with the newest message only and never saved. When the owner acts on a card, the next message carries a one-line note so Rocky knows.

**Proposal consistency:** Each batch belongs to one module. Preview rolls back and returns a fingerprint of the affected state. Apply checks that fingerprint and commits the whole batch or nothing. Undo takes only the stored inverse and post-apply fingerprint. A stale proposal needs a fresh preview; never retry it blindly. The model cannot supply restore operations.

**Chat streaming:** A signed-in POST starts a detached turn. SSE sends complete JSON events and 12-second heartbeats. Each write renews a 30-second deadline on that response only. Caddy excludes the send and resume routes from compression. The engine keeps the latest turn's events in memory for replay; SQLite holds the durable transcript. The shared client resumes with GET and never automatically retries a send.

**Source of truth:** SQLite. The Obsidian vault is a mirror with two-way edits (details in the vault doc).

## 4. Build order
1. **Core + Auth.** Log in on phone and web.
2. **Journal.** Daily entry, mood, small moments, the evening ritual in journal-only form. *Start using it daily from here.*
3. **Planning.** Goals, roadmaps, phase / month / week / day, Home, all rituals, the phase-end tribute. Week targets are placed by hand for now.
4. **AI models.** Providers, keys, catalogue, defaults, usage tracking (web-only screens).
5. **Agent engine + main Rocky.** Chat, General and Goals modes. Rocky gets journal and planning tools, and takes over placing targets and proposing reschedules.
6. **Private space + private Rocky + image generation.**
7. **Obsidian vault.** Mirror, two-way edits, vault tools for Rocky.
- **Android app + widgets:** can start any time after step 3, once there's something worth a widget. The Capacitor shell can come earlier, so you can install the app.
8. **Memories, year in review, notifications.** The evening reminder may move up next to Journal.
9. **Later:** Finance, Learning and other Rocky modes; embeddings search; exposing tools as an MCP server.

## 5. Login and security
- **Login:** single user. Passkeys, plus a password and TOTP as fallback. Devices are registered once. Secure httpOnly session cookies.
- **CSRF:** global middleware checks the exact Origin on writes before any session lookup. Writes require JSON; `POST /api/journal/photos` requires multipart form data.
- **Secrets:** API keys are encrypted with a server master key and never returned to the browser.
  - **Built (2026-12-19):** `core.Box`, AES-256-GCM, key file `ERID_MASTER_KEY_FILE` (default `/etc/erid/master.key`, root:erid 0640, copy in the break-glass kit). Without the file the AI models module is off and everything else runs. Backups hold only sealed keys.
- **Private space:** its own passphrase-derived key, auto-lock, never in the vault or in main Rocky's context.
- **Devices:** every device is paired first, approved only on the server (`erid auth add-device`). This is the main wall: the internet can't reach sign-in without an approved device.
- **Server:** SSH only over Tailscale (port 22 closed to the internet); firewall open for 80/443 only; Go listens on 127.0.0.1 behind Caddy; automatic OS updates with reboots; the Go binary is rebuilt about monthly with `govulncheck`.
- **Accounts above the server:** two-step login on the Oracle account and the domain registrar.
- **Backups:** encrypted on the server to an `age` public key; the private key never sits on the server.
- **Break-glass kit** (offline, in the owner's password manager): a second SSH key, the backup key, the master key, and how to reach the VM through Oracle's serial console. Lost phone: `erid auth reset-signin --keep <device>` on the server.

## 6. Hosting
**Decision (2026-12-09):** Oracle Cloud Always Free. AWS was checked first: the account's 12-month free tier ended in March 2026, so a t3.micro would cost about ₹1,000 a month.
- **Region:** Hyderabad (`ap-hyderabad-1`), the account's home region (one availability domain). Chosen at signup; can't be changed.
- **Account:** Free Tier, not upgraded. Create only resources marked "Always Free-eligible"; the trial credit would let paid ones through.
- **Server:** an Ampere A1 VM (ARM), running Ubuntu. Free allowance per Oracle's page (checked 2026-12-09): 1,500 OCPU-hours and 9,000 GB-hours a month, i.e. 2 OCPUs and 12 GB RAM running all month, as 1 or 2 VMs. Go cross-compiles to `linux/arm64`.
  - Erid's VM: **1 OCPU, 6 GB RAM, 50 GB boot disk** (half the free compute; free block storage is 200 GB). The other half stays spare.
  - Fallback if A1 capacity is unavailable: the free AMD micro VM (1 GB). **In use since 2026-12-10:** A1 had no capacity at launch; move to A1 later (one binary plus one SQLite file, so it's copy and restart).
- **Oracle caveats:**
  - Free A1 capacity is often "out of capacity" in popular regions. Retrying, or upgrading the account to Pay As You Go (always-free resources stay free), usually solves it.
  - Oracle reclaims always-free VMs that are idle by its measure (roughly under 20% CPU over 7 days), not only ones that are switched off. Erid will sit at low CPU almost all the time, so this is a real risk. Upgrading to Pay As You Go (always-free resources stay free) removes it; still open, see §7.
  - Signup needs a credit card, or a debit card that works like one. PIN-only, prepaid and virtual cards are refused. One free account per person. Set a budget alert of ₹0–100 if upgrading.
- **Backups:** an hourly `VACUUM INTO` snapshot, encrypted with `age`, uploaded to a private Oracle Object Storage bucket (20 GB always free) and a second copy to Cloudflare R2 (10 GB free), so one Oracle decision can't wipe everything. Up to an hour of loss is accepted. A healthchecks.io ping alerts if backups stop. Litestream was dropped: v0.5 has no encryption. Restores are drilled.
  - **Built (2026-12-11), `server/backup`:** runs inside `erid serve` (hourly, first run 3 minutes after start); `erid backup now|status` on the server. The snapshot is gzipped and encrypted to the post-quantum age recipient(s) in `/etc/erid/backup.agepub` (`filippo.io/age` v1.4.0), named `db/<UTC date>/<UTC HHMMSS>.db.gz.age`. Oracle is written through a write-only pre-authenticated request (plain PUT, no keys on the server that can read or delete); R2 through its S3 API with SigV4 signing written in the standard library. Destination secrets live in `/etc/erid/backup.env` (root:erid 0640), never in config or logs. Each destination is independent; a run that misses either pings healthchecks.io `/fail`. Old snapshots are deleted by bucket lifecycle rules, not by the server. Restore runbook: `deploy/restore.md`.
- **Journal photos (2026-12-11):** stored under `ERID_DATA_DIR/photos/`. Backups include it: the backup module lists the directory (never the journal's tables) and uploads each photo once, encrypted, as `photos/<id>.age`, tracking uploads per destination in its own `backup_uploaded` table. Photos go up before the snapshot that names them. Restore them together.
- **Domain:** `erid.ajay-v11.tech`, an A record pointing at the VM.
- **In front:** Caddy (automatic HTTPS, security headers). SSH over Tailscale only.
- **Deploy:** build the web app (`make web`), then build for arm64 with it embedded, copy, restart under systemd. GitHub Actions later.
- **Web app (2026-12-10):** `server/webui` embeds `web/dist` in the binary and serves it as an SPA fallback; it never answers for `/api/` or `/healthz`. Hashed `/assets/` are cached for a year, `index.html` is `no-cache`, other files revalidate by ETag. No inline scripts, no external hosts (Caddy's CSP).
- **Portability:** moving hosts means copying the binary, SQLite snapshot and photo directory, then restarting.

## 7. Open questions
1. ~~Web framework~~ → decided: React + Vite (keeps the React Native fallback cheap).
2. ~~Domain~~ → decided: `erid.ajay-v11.tech`.
3. Vault sync: Obsidian Sync, Syncthing or git.
4. ~~First providers, default model, budget~~ → decided 2026-12-19: money is INR (USD prices and costs convert at an owner-set rate); budget ₹500/month; main Rocky on Sarvam's `deepseekv4.1-flash-1214`, falling back to DeepSeek `deepseek-v4-flash`; xAI Grok and Claude also set up. See `docs/modules/05-models.md`.
5. Keep tin as a CLI against Erid's API, or retire it?
6. Screens not yet designed: first-time sign-in setup (next), AI models and keys, usage, private space, private chat. Design each before its module is built.
7. Oracle idle reclaim: upgrade to Pay As You Go, or keep usage up some other way. Owner deciding.
8. ~~Android app sign-in~~ → decided 2026-12-10: the Capacitor app loads `https://erid.ajay-v11.tech` directly, so cookies and passkeys work exactly as in the browser.

Module-level questions are in each module's doc.
