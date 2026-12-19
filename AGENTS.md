# AGENTS.md

Instructions for AI coding agents (Claude Code, Codex, others) working in this repo. Read this first, every session.

## The project in one paragraph
Erid is a personal growth app for one user (the owner): journal, planning (phase → month → week → day), memories, and an AI companion called Rocky. It is personal and will never be published. Don't add multi-user features, signup flows, legal or licensing caveats, or "if you publish this…" warnings. The owner builds slowly and deliberately, **one module at a time**.

## Read before you work
1. `README.md`: status and layout.
2. `ARCHITECTURE.md`: modules, clients, security, hosting, build order.
3. `docs/modules/NN-<module>.md`: the doc for the module you're touching.
4. `PRODUCT.md`: the why, when a product decision is involved.
5. `design/locked/v1-2026-12-09/`: how screens look. Open `index.html` or read `boards/<Name>.dc.html` and `DESIGN-SPEC-v4.md`.

## Ground rules
- **Don't build ahead.**
  - Work only on the module the owner asked for, in the current build step.
  - Don't scaffold future modules, add "while I'm here" features, or start coding before the owner approves the plan for that module.
- **Modules stay separate.**
  - Each module has its own package (`server/<module>`), its own tables and migrations, and its own interface.
  - Modules talk through interfaces and core events, never by reading another module's tables.
  - Optional modules (vault, notify, Rocky) must be able to be off.
- **The design is locked.**
  - Build screens to match the locked boards: tokens, type, spacing and copy.
  - If a screen needs to change, or one isn't designed yet (login, AI models, usage, private space, private chat), stop and ask. Record approved changes under "Changes after lock" in `design/locked/v1-2026-12-09/DESIGN-LOCK.md`.
- **Keep the docs current, in the same change as the code:**
  - Update the module doc's **Status** (planned → designing → building → done).
  - Update its **Features**, plus a **Changelog** line (`YYYY-MM-DD · what changed`).
  - Decisions that cross modules go in `ARCHITECTURE.md`.
  - Don't create new top-level docs; extend the existing ones.
- **Cloud models only.** No local model servers or local image generation in the app.
- **Private Rocky:**
  - Its system prompt is sent **exactly** as the owner wrote it. Never add, wrap, prefix or "improve" it.
  - Its data never goes into the Obsidian vault, main Rocky's memory or context, logs, or unencrypted backups.
- **Secrets:** API keys are stored encrypted in the database and never in config, code, logs, test fixtures or responses to the browser. Never commit `.env` files.
- **Reuse tin.** The agent engine is adapted from the owner's Go CLI `tin` (`/Volumes/tests/gandu/prompt-studio`): packages `llm`, `chat`, `imagegen` (xAI backend only), `attach`. Port and adapt them rather than rewriting from scratch. Leave tin's `server` package (llama-server) and terminal UI behind.
- **`prototype/` is frozen.** Read it for the sky engine; don't edit or extend it.

## Stack and conventions
- **Backend:** Go, one binary, SQLite (WAL mode), Litestream. Standard library first; add a dependency only when it clearly earns its place.
- **Frontend:** React + Vite in `web/`. On the phone it runs through Capacitor (`android/`), with native Kotlin widgets (Jetpack Glance). Web-only routes for API keys, models, usage, vault settings and export.
- **Keep React Native possible:**
  - All logic (API client, data, domain rules, state, hooks) goes in `packages/core`, with no UI and no browser-only APIs.
  - Components only render and handle input.
  - Design tokens are plain data.
  - Don't put business logic in components; a React Native rewrite of the phone UI must stay cheap.
- **API:** OpenAPI is the source of truth, and the TypeScript client is generated from it.
- **Tests:** every module ships with tests for its interface. Run them before saying a change is done, and report failures honestly.
- **Commands** (from the repo root):
  - `make test` and `make vet`: Go tests and vet for `server/`.
  - `make run`: the server on `127.0.0.1:8080` (config from `ERID_*` env vars, see `deploy/erid.env.example`).
  - `make gen`: regenerate Go types (`server/api/api.gen.go`) from `api/openapi.yaml` with oapi-codegen; commit the result.
  - `erid auth add-device <code> | devices | remove-device <id> | setup | reset-signin --keep <id>`: auth admin, run on the server with the same `ERID_*` env as the service (`erid help` lists them).
  - `erid master-key init`: create the master key file that seals API keys (`ERID_MASTER_KEY_FILE`); refuses to overwrite. Without it the AI models module is off.
  - `erid models providers | add-provider <name> <kind> <base-url> | set-key <provider> | remove-provider <provider> | test <provider> [<model>] | catalogue | add-model <provider> <model> [flags] | defaults | set-default <profile> <provider> <model> | set-fallback ... | set-budget <rupees|none> | set-rate <usd-inr> | usage`: AI models admin on the server (`erid models help`). API keys are read from stdin, never from arguments, and never printed.
  - `deploy/seed-models.sh <ssh-host>` (or `--dev`, same as `make dev-models`): sets up providers, keys (piped from the Mac's `SARVAM_API_KEY`, `DEEPSEEK_API_KEY`, `XAI_API_KEY`, `ANTHROPIC_API_KEY`), catalogue, defaults, the ₹500 budget and the USD→INR rate. Safe to rerun.
  - `erid backup now | status`: take an encrypted backup now; show the last runs and each destination's last success. Restore runs on the Mac: `deploy/restore.md`, `deploy/restore-latest.sh`.
  - `make dev`: the whole app locally in one command (Go server + Vite) at http://localhost:5173, on its own database in `.dev-data/` (never the real one, never backed up). Pair the browser with `make dev-pair CODE=<code>`, get a setup code with `make dev-setup`, run other commands with `make dev-erid ARGS="auth devices"`, start over with `make dev-reset`. Test here before deploying.
  - `make deploy HOST=erid.tailf67c00.ts.net`: ships only a clean, pushed commit. It refuses uncommitted changes or a HEAD that isn't on GitHub, builds from a fresh checkout of that commit for the VM's architecture, and installs it. So: commit → push → deploy. One-time VM setup is `deploy/setup.sh`.
  - `pnpm install`, then `pnpm dev`: Vite on `http://localhost:5173`, proxying `/api` to `127.0.0.1:8080`. Run the server alongside with `ERID_ORIGIN=http://localhost:5173 make run`, so cookies and passkeys work on localhost.
  - `pnpm gen`: regenerate the TypeScript API types (`packages/core/src/api/schema.d.ts`) from `api/openapi.yaml`; commit the result.
  - `pnpm build` (web app into `web/dist`), `pnpm typecheck`, `pnpm test` (Vitest in `packages/core`). `make web-test` runs typecheck and tests.
  - `make web`: build the web app and copy it into `server/webui/dist`, which `go build` embeds (only `.keep` is committed). `deploy/deploy.sh` runs it first.
  - `pnpm e2e`: runs a throwaway server and drives pairing, setup, every sign-in path, and the Journal in Chromium with a virtual authenticator. `pnpm screens <dir>` screenshots auth and Journal in dark and light; `JOURNAL_ONLY=1` captures just Journal and Devices, and `BOARDS=<board PNG dir>` adds side-by-side comparisons. Set `ERID_BIN` to reuse a built binary.

## Working style the owner expects
- Plan first, briefly. Ask when a decision is genuinely the owner's; otherwise pick the sensible default and say so.
- Prefer a few well-loaded subagents over many small ones (each one re-reads the docs).
- Verify UI work visually against the locked boards before calling it done.
- Write plainly and briefly. No filler, no hype.
