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
- 2026-12-10 · Summer-wind pass, after "The Wind Rises". Sign-in (phone and desktop) uses an original painted summer sky with wind grass, drifting specks, a small glider gliding on a height-paced path and, on desktop, a distant Caproni Ca.309 with faint trails; the Valéry line "Le vent se lève, il faut tenter de vivre." sits under the title (also on New phase). Home skies keep at most one plane: dawn and midday and desktop get the distant Caproni (midday loses its jet and balloon), golden keeps its prop plane, the night jet is smaller and tilted along its path. Welcome uses the summer sky and grass with a glider; Rocky waves (forearm on its own layer), breathes and leans. Task done: the row lifts, collapses, folds into a two-tone paper plane and flies up into the sky (1.9s) on every Home board, the task sheet and Quick add. New page "Wind & motion": launch, loading, pull to refresh, sign in → Home, into a ritual, task done, and a notes board with timings and real-wind rules (Open-Meteo wind speed sets Home motion; no flyers in strong wind). Rule: one plane per sky, none in cards. Canvas version `1796886663-b04b`.
- 2026-12-10 · First-time sign-in setup added to the Sign in page (5 boards: SetupCode, SetupPasskey, SetupPassword, SetupAuthenticator, SetupDone). Setup starts with a one-time code from the server (`erid auth setup`), then passkey (can be skipped and added later in Settings › Devices), password, authenticator QR with a confirm code, and a done screen with the break-glass kit reminder. No planes on these screens. Devices: "8 backup codes left" replaced by a "Lost phone · Reset from the server · erid auth reset-signin" row (no backup codes). Canvas version `1796893429-ef4a`.
- 2026-12-11 · Journal page added for build step 2 (4 boards: JournalToday, JournalDay, JournalDays, JournalSearch). Today in step 2 is journal-only: the living sky header, Close the day card in the evening, today's page, mood read-out, moments, All days. A day's page reads like paper, with a write mode (bold, italic, list) and a quiet autosave status. Your days: list by month or calendar, with subtle mood dots. Search: prefix matches highlighted, grouped by month. The bottom nav keeps all four tabs; Plans and Rocky show faded and disabled until built. Approved by the owner; also published to the canvas "Erid — journal design" (https://claude.ai/artifact/RcmsNP5yAcDA3DPriSip7h), since the original canvas is under another Claude account.
- 2026-12-12 · Step 3 stage B, owner-approved additions to the plans screens: (a) a "Today's page" card on Home, under the task list on phone and desktop, using the existing card styles and opening `/journal` with the honest state of today's entry (written with a word count, still blank, loading or unreachable); (b) an "Add another target" link under the week targets on the Week plan; (c) a "Leave a note" control on Phase end, so the closing note is optional; (d) Month set reads "Locks once set", since the server locks targets on the first successful write.
