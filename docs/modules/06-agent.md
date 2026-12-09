# 06 · Agent engine

**Status:** planned · **Build step:** 5 · **Package:** `server/agent` · **Depends on:** models

## Purpose
The chat engine both Rockys run on. Adapted from the owner's `tin` CLI (`/Volumes/tests/gandu/prompt-studio`, Go).

## Features
**v1**
- Streaming chat to the web, with live tok/s.
- **Tool loop:** up to N rounds per message. A tool registry where each module registers its own tools.
- Context-window accounting (exact count from the server when available, estimated in between), plus a context bar.
- Sessions: list, open, rename, a trash kept 30 days, delete forever. Images that only a deleted chat used are cleaned up.
- Attachments: paste or drop images and files, stored as paths.
- Receipts: tool calls and image jobs are saved with the message.
- Debug: show the exact request sent (tin's `/debug`).
- Temperature per chat, or saved as default.

**Carried over from tin:** `llm` (client, tool calls, `request` extras, cost), `chat` (request building, sessions, trash), `attach`.
**Left behind:** `server` (llama-server management) and the terminal UI.

## Data
- `chats`, `messages`, `attachments`, `trash`. Private chats live in the private store, not here.

## Open questions
- Should tin keep working as a CLI against Erid's API, or be retired?

## Changelog
- 2026-12-09 · Doc created.
