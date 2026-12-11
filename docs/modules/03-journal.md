# 03 · Journal

**Status:** building · **Build step:** 2 (first thing to use daily) · **Package:** `server/journal` · **Depends on:** core, auth (session middleware)

## Purpose
The daily diary: how the day went, mood, small moments. Usable on its own before planning or Rocky exist.

## Features
**Server API and shared client**
- One Markdown entry per day, editable on any day. Empty or whitespace-only text deletes it. Entry writes allow 1 MiB of JSON; other JSON writes allow 64 KiB. Shared client debounces and serializes autosaves and updates the saved entry in cache without refetching the day.
- Mood check: zero-based dial positions `0–4` (Heavy, Low, Okay, Good, Bright), with an optional word or line.
- Small moments: a quick line (up to 140 characters), a photo, or both. Uploads accept JPEG, PNG and WebP up to 15 MiB, identified from their headers and stored as original bytes. HEIC/HEIF uploads return `unsupported_type`. Uploads have a five-minute read deadline; unattached photos are pruned after 24 hours. Deleting a moment or removing/replacing its photo deletes the old photo.
- Day detail and summaries over an inclusive date range. The shared calendar helper uses the server timezone from day detail once available. FTS5 search matches all literal word prefixes and returns up to 30 distinct days with highlighted snippets.
- ZIP export with one Markdown file per populated day, including mood and moments, plus attached photos. Exports have a ten-minute write deadline.
- All Journal endpoints require a signed-in session. The global CSRF check validates Origin before session lookup, including for multipart photo uploads. Unmatched Journal paths return a JSON 404. The API is in [`api/openapi.yaml`](../../api/openapi.yaml).

**Remaining v1**
- Build the screens and the evening ritual, in journal-only form:
  1. how was today
  2. mood
  3. note
  
  The task review and plan-tomorrow steps arrive with Planning.
- Calendar or list view of past days, with search.
- Publish `journal.entry_saved`, `journal.mood_logged` and `journal.moment_added` when subscribers arrive.

**Later**
- Prompts or questions that rotate (from Rocky, once the agent exists).
- Mood trends chart (feeds the year in review).
- Voice note to text.

## Screens (locked design)
- Evening review, mood (`MoodB`), moment sheet, on this day (later).

## Data
- `journal_entries` (day, text, created_at, updated_at), `moods` (day, value, word, updated_at), `moments` (id, day, at, text, optional photo_id, created_at, updated_at).
- `photos` (random id, MIME, byte count, dimensions, SHA-256, created_at), with one photo per moment and at most one moment per photo. Pruning commits the deletion of expired unattached photo records before removing their files.
- `journal_fts` indexes entries and moments and is maintained by SQLite triggers.
- Dates are `YYYY-MM-DD` in the owner's `ERID_TZ` (default `Asia/Kolkata`); timestamps are Unix seconds.
- SQLite is the source of truth. The Obsidian module mirrors entries into `Daily/` when it's on.

## Tools for Rocky (when the agent exists)
- `journal.read(date|range)`, `journal.append(date, text)`, `journal.mood(range)`.

## Open questions
- ~~Photo storage from day one?~~ On the server disk under `ERID_DATA_DIR/photos/`, in backups alongside SQLite. Automated encrypted backups are still pending; the Journal ZIP includes attached photos now.

## Changelog
- 2026-12-09 · Doc created; moved to build step 2 at the owner's request.
- 2026-12-11 · Added the signed-in Journal API, SQLite and photo storage, FTS5, ZIP export, and shared client and autosave hooks.
- 2026-12-11 · review fixes: transfer deadlines, upload formats and expiry, entry deletion and limits, prefix search, autosave cache updates, global CSRF, JSON 404s, server timezone and `createApi`.
