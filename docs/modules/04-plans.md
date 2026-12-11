# 04 · Planning

**Status:** building (stage A API and client complete; screens next) · **Build step:** 3 · **Package:** `server/plans` · **Depends on:** core (Journal supplies mood separately in the full evening ritual)

## Purpose
Goals, roadmaps and the time model: phase → month → week → day, with the rituals that set and review each horizon.

## Features
**v1**
- **Goals:** name, colour, icon, order and archive status; archiving preserves history. A roadmap is a pasted list with optional section hierarchy, notes, work units and suggested weekly counts. Matching titles retain IDs and completion on replacement; removed rows are hidden from the roadmap but kept for existing task and target references. Goal activity returns recent tasks and weekly session/unit counts in one query.
- **Phase** (optional): name, start, length and targets, fixed once set. The last day is inclusive. There is one unfinished phase at a time; close it on or after its last local day, with an optional end note. Closed phases remain readable by ID.
- **Month:** targets lock on the first successful set. A retry with identical targets is safe; the month review is saved separately and returned with the month.
- **Week:** ISO Monday–Sunday, with editable targets. Create tasks first, then optionally assign their IDs to zero-based target indexes and place them on days in one week write. Omit placements to retain matching assignments; send `[]` to clear them. Work can move within the week or spill; a cross-week move clears the old assignment without changing the old target.
- **Day:** ordered tasks from roadmaps or free-form; optional goal, time, duration, short arc caption and notes. Tick off, undo, move, skip or reorder. Move history is returned on task detail. Reordering takes all current task IDs for the day.
- **Home:** the API returns the owner-local day, tomorrow, up-next task, goals, current week and month, unfinished phase, and any saved evening ritual. The sky and date labels are client-side.
- **Rituals:**
  - evening: today's review, mood (from Journal), plan tomorrow
  - week check-in, review and plan
  - month review and set
  - phase create, and phase end (the Astrophage tribute)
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

## Tools for Rocky
- `plans.today`, `plans.week`, `plans.move(task, day)`, `plans.log("did legs and 3 graph problems")`, `plans.propose_reschedule`.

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
- 2026-12-09 · Doc created; build step 3.
- 2026-12-10 · Summer-wind pass: a distant Caproni added to dawn, midday (replacing the jet and balloon) and desktop Home; one plane per sky, real wind drives Home motion, and a done task folds into a paper plane and flies off.
- 2026-12-12 · core logic + desktop shell: quick-add parser, NOAA sun times → sky variant and day arc, ISO week and score maths, Home copy helpers (`packages/core/src/plans/logic`); side-rail nav at ≥1024px; nav focus ring only for keyboard.
- 2026-12-12 · server built: Planning migrations, authenticated API, owner-local period scoring, rituals, generated client and optimistic task hooks.
