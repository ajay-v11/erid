# 03 · Journal

**Status:** done · **Build step:** 2 (first thing to use daily) · **Package:** `server/journal` · **Depends on:** core, auth (session middleware)

## Purpose
The daily diary: how the day went, mood, small moments. Usable on its own before planning or Rocky exist.

## Features
- Journal drafts keep their original entry timestamp across queued saves. The editor and evening note send `base_updated_at` (0 for a new entry). If an unseen append is missing, the server returns merged text for the cache. Older clients without a base still use last write wins.
**Server API and shared client**
- One Markdown entry per day, editable on any day. Empty or whitespace-only text deletes it. Entry writes allow 1 MiB of JSON; other JSON writes allow 64 KiB. Shared client debounces and serializes autosaves and updates the saved entry in cache without refetching the day.
- Mood check: zero-based dial positions `0–4` (Heavy, Low, Okay, Good, Bright), with an optional word or line.
- Small moments: a quick line (up to 140 characters), a photo, or both. Uploads accept JPEG, PNG and WebP up to 15 MiB, identified from their headers and stored as original bytes. HEIC/HEIF uploads return `unsupported_type`. Uploads have a five-minute read deadline; unattached photos are pruned after 24 hours. Deleting a moment or removing/replacing its photo deletes the old photo.
- Day detail and summaries over an inclusive date range. The shared calendar helper uses the server timezone from day detail once available. FTS5 search matches all literal word prefixes and returns up to 30 distinct days with highlighted snippets.
- ZIP export with one Markdown file per populated day, including mood and moments, plus attached photos. Exports have a ten-minute write deadline.
- All Journal endpoints require a signed-in session. The global CSRF check validates Origin before session lookup, including for multipart photo uploads. Unmatched Journal paths return a JSON 404. The API is in [`api/openapi.yaml`](../../api/openapi.yaml).

**Web**
- Today is the signed-in Home, with the living sky, a page preview, the mood dial, and quick moments. Device settings are behind the profile icon.
- Open any day to read or edit its entry. The editor autosaves, keeps unsaved drafts on this device, and waits for pending saves before leaving. It supports bold, italic, and lists; read mode also renders headings.
- Add a moment with text, a photo, or both. Camera and library photos are limited to 2560px on the longest side before upload. Resized photos, photos over 2 MiB, and non-JPEGs are re-encoded as JPEG with orientation applied and metadata removed.
- Memories opens past days in a list or a calendar. Search finds literal word prefixes in entries and moments.
- The evening ritual looks back on the day, then saves a mood and an optional line together as that day's mood check. Task review and planning tomorrow arrive with Planning.

**Later**
- Publish `journal.entry_saved`, `journal.mood_logged` and `journal.moment_added` when subscribers arrive.
- Prompts or questions that rotate (from Rocky, once the agent exists).
- Mood trends chart (feeds the year in review).
- Voice note to text.

## Screens (locked design)
- Today (`/`), day (`/day/:date`), days (`/days`), search (`/search`), mood dial, moment sheet, and evening review. On this day comes later.

## Data
- `journal_entries` (day, text, created_at, updated_at), `moods` (day, value, word, updated_at), `moments` (id, day, at, text, optional photo_id, created_at, updated_at).
- `photos` (random id, MIME, byte count, dimensions, SHA-256, created_at), with one photo per moment and at most one moment per photo. Pruning commits the deletion of expired unattached photo records before removing their files.
- `journal_fts` indexes entries and moments and is maintained by SQLite triggers.
- Dates are `YYYY-MM-DD` in the owner's `ERID_TZ` (default `Asia/Kolkata`); timestamps are Unix seconds.
- SQLite is the source of truth. The Obsidian module mirrors entries into `Daily/` when it's on.

## Interfaces for Rocky
- `Day`, `Days` (summaries), `Search`, `AppendEntry`, `SetEntry` and `SetMood` are Go service methods. `journal_appends` tracks paragraph text and entry timestamps; appends prune records older than 30 days.
- `Preview(ctx, ops)`, `Apply(ctx, ops, base)` and `Undo(ctx, undo, after)` support `entry.append`, `entry.set` and `mood.set`. Changed day state returns `ErrStale`. Chat tools come later.

## Open questions
- ~~Photo storage from day one?~~ On the server disk under `ERID_DATA_DIR/photos/`, in backups alongside SQLite. Encrypted hourly backups include them (2026-12-11, see 01-core); the Journal ZIP includes attached photos too.

## Changelog
- 2026-12-19 · Added typed reads and writes, proposal preview, apply and undo, and preserved concurrent appends during autosave.
- 2026-12-09 · Doc created; moved to build step 2 at the owner's request.
- 2026-12-11 · Added the signed-in Journal API, SQLite and photo storage, FTS5, ZIP export, and shared client and autosave hooks.
- 2026-12-11 · review fixes: transfer deadlines, upload formats and expiry, entry deletion and limits, prefix search, autosave cache updates, global CSRF, JSON 404s, server timezone and `createApi`.
- 2026-12-11 · web screens for Today, day reading and writing, past days, search, mood, photo moments, and the journal-only evening ritual.
- 2026-12-11 · web review fixes: navigation-safe autosave and draft recovery, stale refetch cancellation, shared editor labels, scaled and oriented JPEG uploads with object URL previews, focus restoration, and Markdown emphasis.
- 2026-12-20 · review fixes: a stale draft gets an appended paragraph back unless it already has as many copies on lines of their own as the stored entry (a draft line merely containing the words no longer counts); pruning old appends on one day no longer makes Preview/Apply/Undo on another day stale.
