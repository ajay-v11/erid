# Erid design lock, v1 (2026-12-09)

These designs are final for building v1. Change them only on purpose, and record the change here.

- Canvas: https://claude.ai/artifact/8Gsj29nrPv5LHdBWbamaX1, version `1796819018-94c6`
- Snapshot: `boards/` (46 live boards + `canvas.json`), checksums in `MANIFEST.tsv`
- Spec: `DESIGN-SPEC-v4.md` (sections 9 and 10 override earlier ones)
- Brand assets: `brand/`

## Decisions
- Visual system v4.1: near-black, silk hero cards, white buttons, green accent #3DD27A, goal colours DSA #A096FF / fitness #FF8F66 / life #6FA8FF. Dark first, light theme for every screen.
- Home: living sky fading into the page (Horizon), 5 times of day.
- Type: Gambetta (titles, numbers) + General Sans (UI) + Geist Mono (figures). Compact spacing.
- Name Erid, companion Rocky (film likeness), planet app icon, stone-bubble Rocky tab, Rocky standing in the chat's empty space, tumbling-pebble thinking.

## What's covered
Home (dawn, midday, golden, night, evening, desktop) · Rituals (evening review/mood/plan, reminder, week check-in/review/plan, month review/set, phase create/end) · Plans & goals (plans, DSA, fitness, roadmap edit, quick add, task sheet) · Rocky & settings (chat, memory, persona, settings) · Memories (tab, trip, add, moment, on this day, year in review ×5) · First run & states (welcome, goals, meet Rocky, day 1, states) · Foundations (components, identity) · Brand.

The Archive page (v3 and study boards) is not part of the lock.

## Changes after lock
- 2026-12-09 · Phase end became a tribute to the Astrophage spacewalk scene from Project Hail Mary: full-bleed scene (`brand/tribute-a.png`; alt with Rocky on the hull `brand/tribute-b.png`), drifting glowing Astrophage motes, slow breathing zoom, result over the scene, Rocky's note opens with "Amaze, amaze, amaze." Shown only when a phase ends.
- 2026-12-09 · Sign in page added (5 boards: SignIn, SignInPassword, NewDevice, Devices, SignInDesktop). Passkey first, password + authenticator code as fallback (wrong-code and 15-minute pause states). Every new device shows a pairing code and is added only on the server (`erid auth add-device <code>`), never from another device. Settings › Devices lists devices, ways in, recent sign-ins and Sign out everywhere. Canvas version `1796839395-e8c1`.
