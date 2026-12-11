# Erid

A personal growth app for one person. It holds what I'm working on (DSA, fitness, reading, whatever comes next), helps me plan and adapt each day, keeps a journal and the memories that make the year feel lived, and has an AI companion, **Rocky**, who knows all of it.

Personal use only. Never published.

## Status
- **Design: locked** (9 Dec 2026), extended 10 Dec with sign-in, setup and the Wind & motion pass: 63 boards.
- **Architecture: approved** (9 Dec 2026). Hosting on Oracle Cloud Always Free, Hyderabad.
- **Code:** step 1 (sign-in) and step 2 (Journal) are live at https://erid.ajay-v11.tech, with hourly encrypted backups to Oracle and R2. Next is step 3 (Planning).

## Read first
| Doc | For |
|---|---|
| [`PRODUCT.md`](PRODUCT.md) | What Erid is and why: feeling, principles, time model, daily loop |
| [`ARCHITECTURE.md`](ARCHITECTURE.md) | How it's built: modules, clients, security, hosting, build order |
| [`docs/README.md`](docs/README.md) | Index of all docs; one file per module in `docs/modules/` |
| [`AGENTS.md`](AGENTS.md) | Rules for AI coding agents working in this repo |
| [`design/locked/v1-2026-12-09/`](design/locked/v1-2026-12-09/) | The locked designs: open `index.html` |

## Repo layout
```
ARCHITECTURE.md   main architecture doc
PRODUCT.md        product brief
AGENTS.md         instructions for coding agents (CLAUDE.md points here)
docs/             docs index + one doc per module
design/           design work; design/locked/ is the reference, the rest is history
prototype/        frozen living-sky prototype (reference for the Home sky)
server/           Go backend (not created yet)
packages/core/    shared TypeScript logic, no UI (not created yet)
web/              React app, the phone + desktop UI (not created yet)
android/          Capacitor Android app + native Kotlin widgets (not created yet)
```

## Stack (planned)
- **Backend:** Go, one binary, SQLite with hourly encrypted backups (Oracle Object Storage + Cloudflare R2).
- **Frontend:** React + Vite.
  - On the phone it runs as a real Android app through Capacitor, with native Kotlin widgets.
  - On desktop it runs in the browser, with web-only areas for API keys, models and usage.
  - React Native (Expo) is the fallback if the phone feel isn't good enough.
- **AI:** cloud models through a provider and model catalogue (xAI, DeepSeek, OpenRouter, Gemini…), with usage tracking.
- **Second brain:** an optional Obsidian vault mirror.
- **Hosting:** Oracle Cloud Always Free (an ARM VM in India) at `erid.ajay-v11.tech`, behind HTTPS.

## Build order
1. Core + Auth
2. Journal
3. Planning
4. AI models
5. Agent engine + main Rocky
6. Private space + private Rocky + image generation
7. Obsidian vault
8. Memories + notifications

Each step is built, tested and used before the next one starts.
