# 04 · Planning

**Status:** done (2026-12-19) · **Build step:** 3 · **Package:** `server/plans` · **Depends on:** core (Journal supplies mood separately in the full evening ritual)

## Purpose
Goals, roadmaps and the time model: phase → month → week → day, with the rituals that set and review each horizon.

## Features
- Proposal previews show task changes, target changes and pace before committing. A locked month or a phase starting today or earlier cannot be undone.
**v1**
- **Goals:** name, colour, icon, order and archive status; archiving preserves history. A roadmap is a pasted list with optional section hierarchy, notes, work units and suggested weekly counts. Matching titles retain IDs and completion on replacement; removed rows are hidden from the roadmap but kept for existing task and target references. Goal activity returns recent tasks and weekly session/unit counts in one query.
- **Phase** (optional): name, start, length and targets. The start is chosen on phase create (today by default, a future day allowed) and the end follows from start + length; the last day is inclusive. Until its first owner-local day a phase can be changed (name, start, length, goals) or cancelled, from "Change" and "Cancel phase" on the Plans hero (cancel takes a second tap); from its first day it is fixed and the server answers 409. Before its first day a phase is day 0, credits no work and reads as "starts in N days" on Plans and the goal screens, and on the desktop Home line. There is one unfinished phase at a time; close it on or after its last local day, with an optional end note. Closed phases remain readable by ID.
- **Month:** targets lock on the first successful set. A retry with identical targets is safe; the month review is saved separately and returned with the month.
- **Week:** ISO Monday–Sunday, with editable targets. Create tasks first, then optionally assign their IDs to zero-based target indexes and place them on days in one week write. Omit placements to retain matching assignments; send `[]` to clear them. Work can move within the week or spill; a cross-week move clears the old assignment without changing the old target.
- **Day:** ordered tasks from roadmaps or free-form; optional goal, time, duration, short arc caption and notes. Tick off, undo, move, skip or reorder. A skip only marks the task skipped; it stays on its day and nothing moves it. Move history is returned on task detail. Reordering takes all current task IDs for the day.
- **Home:** `/` shows today's tasks and a sky that follows local sun times, with a week panel on desktop. First run leads to goals, and the evening card opens the ritual (Later snoozes it to the board's nudge with Undo). Quick Add previews editable day, time, goal and amount chips. A Today's page card says honestly whether today's journal entry is written and opens `/journal`. `/task/:id` opens notes, history, done, move and skip, and closes back where it was opened. Task completion folds into a paper plane unless reduced motion is on. Home reloads at local midnight. The former Today journal screen is at `/journal`.
- **Rituals:**
  - evening: today's review, mood (from Journal), plan tomorrow
  - week check-in, review and plan
  - month review and set
  - phase create, and phase end (the Astrophage tribute)
  - the week check-in and the month review have no screen that opens them on the locked boards; entry is deferred to notifications
- **Scores:** days count tasks (a skip remains committed); week, month and phase count target work units or roadmap completions. Tasks count on their assigned day, so moving one can change period scores; roadmap completion counts on its owner-local completion day. An explicit weekly assignment takes priority; otherwise work credits the most specific matching target once. Weeks average target percentages; months and phases average goal percentages. Percentages are capped at 100; raw counts remain visible and an empty commitment has `committed: 0`. History returns full scores for periods overlapping the requested range. A day can be marked best for its weekday when it beats earlier scored occurrences that month.
- **Without Rocky:** you place the week targets on days by hand. Rocky takes this over once the agent exists.
- Rituals support drafts (`completed: false`) and save typed choice/note fields alongside screen-specific JSON answers. Save phase-end answers and close the phase as separate operations.
- Future events have publication points in the server: `plans.task_done`, `plans.day_closed`, `plans.week_closed`, `plans.month_closed`, `plans.phase_closed`.

**Later**
- Rescheduling suggestions (missed a day, weekend pile-up). Needs Rocky.
- Weather-aware sky (Open-Meteo) and location sun times.
- Real wind on Home: wind speed from the same Open-Meteo call sets how fast clouds, grass, specks and flyers move (calm / breeze / windy / strong; no flyers in strong wind). Rules on the canvas board "Motion & wind · notes".

## Screens (locked design)
Home (×6), Plans, GoalDSA, GoalFitness, RoadmapEdit, QuickAdd, TaskSheet, the evening ritual screens, WeekCheckin, WeekReview, WeekPlan, MonthReview, MonthSet, PhaseCreate, PhaseEnd.

## Data
- `plans_goals`, `plans_roadmap_items`: editable goal and roadmap data.
- `plans_phases`, `plans_months`: fixed date horizons and target definitions.
- `plans_weeks`, `plans_week_targets`, `plans_week_placements`: editable targets and task assignments. A placement uses its task's day.
- `plans_tasks`, `plans_task_moves`: ordered daily work and moves.
- `plans_rituals`: keyed by kind and local day, ISO week, month or phase ID, with completion and update timestamps.
- Scores are calculated on read. The signed-in OpenAPI contract lives in [`api/openapi.yaml`](../../api/openapi.yaml); core exposes `api.plans` and the hooks in `packages/core/src/plans/hooks.ts`. Task completion, movement and order are optimistic in cached task views; the server refreshes aggregate scores after edits.

## Interfaces for Rocky
- HTTP and Go callers share `Today`, `Day`, `Week`, `Month`, `CurrentPhase`, `Phase`, `Goals`, `Goal`, `GoalActivity`, `History`, `Task` and `Ritual`.
- `Preview(ctx, ops)` runs and rolls back a batch. `Apply(ctx, ops, base)` checks the affected rows and returns IDs, undo operations when allowed, and the resulting fingerprint. `Undo(ctx, undo, after)` rejects changed rows with `ErrStale`.
- Operations: `task.create/update/move/done/skip`, `day.reorder`, `week.set`, `month.set`, `phase.create`, `goal.create`, `roadmap.replace/done`. In `{"op":"task.move","task":"run","day":"2026-12-20"}`, `"run"` names an earlier create's `ref`. Existing objects use numeric IDs.

## Build plan (2026-12-12, approved by the owner)
- Stage A (parallel): GPT-6.2 Sol builds the API contract, `server/plans` and the core client; a Claude agent builds the pure logic in `packages/core` (quick-add parser, sun times → sky variant, week/score maths) and the desktop shell (sidebar nav from DesktopHome).
- Stage B (parallel): Home (time-of-day variants + desktop), task sheet, quick add, paper-plane task done; Plans, goals, roadmap editor; the rituals (evening full, week, month, phase create/end).
- Then independent reviews, fixes, local test with `make dev`, deploy.

## Decisions
- ~~Do weeks start on Monday?~~ → yes, Monday (2026-12-12).
- ~~How a roadmap is first entered~~ → typed or pasted as a list, one item per line; Rocky drafts later.
- Quick add uses a simple rule-based parser in `packages/core` until Rocky exists.
- Home's sky variant follows real sun times computed in the app for the owner's location (config, default Bengaluru); live weather and wind stay later.

## Open questions
- None.

## Changelog
- 2026-12-19 · Shared typed reads with HTTP and added transactional preview, apply and undo for Rocky.
- 2026-12-09 · Doc created; build step 3.
- 2026-12-10 · Summer-wind pass: a distant Caproni added to dawn, midday (replacing the jet and balloon) and desktop Home; one plane per sky, real wind drives Home motion, and a done task folds into a paper plane and flies off.
- 2026-12-12 · core logic + desktop shell: quick-add parser, NOAA sun times → sky variant and day arc, ISO week and score maths, Home copy helpers (`packages/core/src/plans/logic`); side-rail nav at ≥1024px; nav focus ring only for keyboard.
- 2026-12-12 · server built: Planning migrations, authenticated API, owner-local period scoring, rituals, generated client and optimistic task hooks.
- 2026-12-12 · plans screens: Plans overview (phase, month and week targets), goal detail in roadmap and sessions flavours, the roadmap/split editor with paste import, the new-goal form and FirstGoals. Rocky-only notes stay hidden; the week panel's "See the week on days" link is the manual path for what Rocky would draft.
- 2026-12-12 · Home screens, Quick Add, task sheet, desktop week pace and paper-plane completion wired to Planning; Journal Today moved to `/journal`.
- 2026-12-12 · Home fixes: one shared phone nav on every mobile screen (Today, Plans, Rocky disabled, Memories); up-next uses the goal's stored icon; saves in the task sheet chain instead of dropping (and notes always save on close); the task sheet closes back where it opened; "Skip this week" copy; evening Later with Undo; the States board's sync copy; a "Today's page" card opening the Journal; midnight rollover; Home e2e builds once for the whole suite.
- 2026-12-12 · rituals screens: the evening review (done / carry / let go, the score card, the journal mood dial and a note appended to the journal entry), tomorrow's plan with carried tasks, quick additions, drag reorder and undo; the week check-in (weekend or spill), week review and manual week plan; the month review and the locking month set; phase create with the Valéry line, and the Astrophage phase end with motes, breathing scene and result. Rocky-only notes, forecasts, leans and the phase-end tribute card are hidden until step 5. Presentation helpers and Vitest tests in `packages/core/src/plans/ui/rituals`, plus `web/e2e/rituals.e2e.mjs`.
- 2026-12-12 · plans and rituals review fixes: the month locks only with targets and gives a sessions goal a count (roadmap goals keep their chips); the phase length follows `?weeks=` (eight by default); quick add puts minutes and hours in the duration and counts in the units; a phase closes on its last day; the evening review keeps a just-done task out of "Not yet" and a second tap clears a choice; a week plan opens locked and its steppers rest; FirstGoals skips goals that already exist; goal dots use the shared goal colours; the roadmap editor moves rows up and down with honest labels; week check-in radios take arrow keys; the week-plan and month target maths now live in `packages/core` with tests.
- 2026-12-12 · board-comparison fixes: a session goal's hero row names the session's section ("Chest, shoulders") instead of the task's notes, on one truncated line; the month set and phase create show only open top-level sections (the first three on a phase goal row) via `openRoadmapSections` and `goalSummary` in `packages/core`.
- 2026-12-19 · phase start date: phase create picks the start day (future allowed) from the date band and recalculates the end; a not-yet-started phase reads honestly on Plans, goal detail, desktop Home and New phase, and sessions pace ignores it. Server and API unchanged (they already accepted any start); Go, Vitest and e2e coverage added.
- 2026-12-19 · review fixes: a month section target counts the section's own completion, not each finished topic inside it (it read 100% after one topic); on goal detail, unticking a topic reopens its auto-completed section, a failed section tick shows an error, and a failed "Add … to tomorrow" or Undo shows an alert. Step 3 complete.
- 2026-12-19 · visual pass against the boards: Plans month and week panels get the 12px gap under their headings, phase goal rows put the bar under the dot and the meta on its own 16px line; goal detail's "Add … to tomorrow" is accent green and the eight-weeks panel is spaced like the others; long current-section names truncate in the roadmap editor; ritual goal dots get their gap; month review rows follow the board's rhythm; week and month review buttons lose the extra chevron; week plan drops a meta line that repeats the title; week review says "3 of 10 done" instead of "units complete".
- 2026-12-19 · waiting phase: a phase that hasn't started can be changed (`PUT /api/plans/phases/{id}`, phase create reopened prefilled at `/rituals/phase/:id/change`) or cancelled (`DELETE /api/plans/phases/{id}`, a second tap on Plans confirms); both are refused once its first owner-local day arrives. The task sheet's skip copy now says what skip does: it stays on this day, marked skipped. Go, Vitest and e2e coverage added.
- 2026-12-20 · undo review fixes: Undo returns `ErrStale` instead of restoring a placement onto a week target the owner has since changed, deleting a created goal or roadmap item that a task or a week, month or phase target now uses (no raw foreign key errors), or deleting a created phase that has started. It checks the rows its own restore payload names, not the caller's `after.Keys`.
