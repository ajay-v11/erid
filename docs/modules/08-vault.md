# 08 · Obsidian vault

**Status:** planned · **Build step:** 7 · **Package:** `server/vault` · **Depends on:** core (listens to journal, plans, rocky, memories)

## Purpose
Mirrors Erid into an Obsidian vault so it becomes a second brain you can browse, link and edit in Obsidian. Optional: Erid works fully without it.

## Features
**v1**
- Listens to events and writes Markdown notes with YAML frontmatter (type, date, goal, tags) and `[[wikilinks]]`.
- Notes:
  - `Daily/` (journal, mood, what got done)
  - `Reviews/` (week, month, phase)
  - `Rocky/Threads/` (conversation summaries)
  - `Goals/` (one note per goal with its roadmap)
  - `Notes/`
- **Two-way edits:** a file watcher picks up edits made in Obsidian and writes the text back. SQLite stays the source of truth; on a conflict, the newest edit wins and the other copy is kept.
- **Tools for main Rocky:** `vault.search`, `vault.read`, `vault.write`, `vault.link`.
- Sync to your devices (method to decide).

**Later**
- Embeddings search across the vault.
- Rocky organises and links older notes, and builds topic pages.

## Data
- `vault_index` (path, hash, linked record, updated_at).

## Open questions
- Sync: Obsidian Sync, Syncthing or git.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Build order: private space and image generation (step 6) now come before Obsidian (step 7).
