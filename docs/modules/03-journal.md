# 03 · Journal

**Status:** planned · **Build step:** 2 (first thing to use daily) · **Package:** `server/journal` · **Depends on:** core

## Purpose
The daily diary: how the day went, mood, small moments. Usable on its own before planning or Rocky exist.

## Features
**v1**
- One entry per day: free text (Markdown), autosave, edit any past day.
- Mood check: the dial from the evening ritual (`MoodB`), with an optional word or line.
- Small moments during the day: a quick line or a photo, attached to the day (`MomentSheet`).
- The evening ritual, in journal-only form:
  1. how was today
  2. mood
  3. note
  
  The task review and plan-tomorrow steps arrive with Planning.
- Calendar or list view of past days; search the text.
- Export: Markdown per day.
- Publishes events: `journal.entry_saved`, `journal.mood_logged`, `journal.moment_added`.

**Later**
- Prompts or questions that rotate (from Rocky, once the agent exists).
- Mood trends chart (feeds the year in review).
- Voice note to text.

## Screens (locked design)
- Evening review, mood (`MoodB`), moment sheet, on this day (later).

## Data
- `journal_entries` (date, text, updated_at), `moods` (date, value, word), `moments` (time, text, photo_ref).
- SQLite is the source of truth. The Obsidian module mirrors entries into `Daily/` when it's on.

## Tools for Rocky (when the agent exists)
- `journal.read(date|range)`, `journal.append(date, text)`, `journal.mood(range)`.

## Open questions
- Photo storage from day one (S3 or R2), or text only first?

## Changelog
- 2026-12-09 · Doc created; moved to build step 2 at the owner's request.
