# 04 · Planning

**Status:** planned · **Build step:** 3 · **Package:** `server/plans` · **Depends on:** core (journal for the full evening ritual)

## Purpose
Goals, roadmaps and the time model: phase → month → week → day, with the rituals that set and review each horizon.

## Features
**v1**
- **Goals:** each goal has a colour (DSA, fitness, life…) and a roadmap (an ordered list of topics, problems, workouts, milestones).
- **Phase** (optional): name, length, goals, end date. Fixed once set.
- **Month:** goals with targets. Fixed once set.
- **Week:** targets placed across the days. Work can move between days and spill into next week.
- **Day:** tasks pulled from roadmaps plus free tasks, tagged or untagged. Tick off, move, skip.
- **Home:** today's tasks under the living sky, with the time-of-day variants.
- **Rituals:**
  - evening: today's review, mood (from Journal), plan tomorrow
  - week check-in, review and plan
  - month review and set
  - phase create, and phase end (the Astrophage tribute)
- **Scores:** committed vs. achieved, a plain percentage per horizon. No extensions.
- **Without Rocky:** you place the week targets on days by hand. Rocky takes this over once the agent exists.
- Publishes events: `plans.task_done`, `plans.day_closed`, `plans.week_closed`, `plans.month_closed`, `plans.phase_closed`.

**Later**
- Rescheduling suggestions (missed a day, weekend pile-up). Needs Rocky.
- Weather-aware sky (Open-Meteo) and location sun times.
- Real wind on Home: wind speed from the same Open-Meteo call sets how fast clouds, grass, specks and flyers move (calm / breeze / windy / strong; no flyers in strong wind). Rules on the canvas board "Motion & wind · notes".

## Screens (locked design)
Home (×6), Plans, GoalDSA, GoalFitness, RoadmapEdit, QuickAdd, TaskSheet, the evening ritual screens, WeekCheckin, WeekReview, WeekPlan, MonthReview, MonthSet, PhaseCreate, PhaseEnd.

## Data
- `goals`, `roadmap_items`, `phases`, `months`, `weeks`, `week_targets`, `tasks`, `scores`.

## Tools for Rocky
- `plans.today`, `plans.week`, `plans.move(task, day)`, `plans.log("did legs and 3 graph problems")`, `plans.propose_reschedule`.

## Open questions
- Do weeks start on Monday?
- How a goal's roadmap is first entered: typed by hand, pasted as a list, or drafted by Rocky later.

## Changelog
- 2026-12-09 · Doc created; build step 3.
- 2026-12-10 · Summer-wind pass: a distant Caproni added to dawn, midday (replacing the jet and balloon) and desktop Home; one plane per sky, real wind drives Home motion, and a done task folds into a paper plane and flies off.
