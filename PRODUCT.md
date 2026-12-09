# Product Brief: Erid (AI companion: Rocky)

A personal growth app for one person: me. It holds what I care about right now (DSA, fitness,
whatever comes next), helps me plan and adapt each day, keeps the memories that make the year
feel lived, and has an agent that knows all of it.

**The test:** I open it every day because I want to, not because I should.

---

## The feeling

*Getting across the stream like a gentle breeze.* Playful, light, never rigid. It moves with my
day instead of judging it. Enjoying the journey matters more than perfect execution.

## Principles

1. **Time is fixed, work flows.** Deadlines for the long horizons never move. Everything inside
   them can be rearranged as life happens.
2. **Honest, not guilty.** If a 90-day phase ends at 10%, that is the result, shown plainly. No
   extensions, no shame, no red badges. The time isn't coming back, and the app says so gently.
3. **The app adapts, I don't fill in forms.** When plans slip, the agent proposes the fix. I
   approve, tweak, or ignore.
4. **Atmosphere over decoration.** The UI feels alive (sky, time, weather) but text is always
   readable and actions are always obvious.
5. **Built to be used before it's built out.** Every feature has to earn its place in my
   actual day.

---

## Time model

| Horizon | Set when | What's fixed | What flows |
|---|---|---|---|
| **Phase** (optional) | Start of phase | Name, duration, goals, end date | Nothing. It ends when it ends. |
| **Month** | End of previous month | Goals and end date | Nothing |
| **Week** | End of previous week | End date | Work can shift between days, onto the weekend, or into next week |
| **Day** | The night before | Nothing | Everything. Friends visit, work blows up. |

- Phases have a custom name and length (e.g. "DSA sprint, 12 weeks"). Not required.
- Long horizons are **not edited** once set. Reviews show committed vs. achieved, as a plain
  percentage.
- Short horizons are **rearranged a lot**, mostly by the agent.

## Goals and roadmaps

- Each area of focus (DSA, fitness, ...) is a **goal** with a **roadmap**: an ordered set of
  topics, problems, workouts, milestones.
- Phase and month goals are drawn from roadmaps ("finish graphs + DP", "3 gym sessions/week").
- Daily tasks are pulled from roadmaps when planning: the next DSA topic, the next workout.
  Free-form tasks are also allowed and can be tagged to a goal or left untagged.

---

## The daily loop

The home screen changes with the time of day and the calendar.

| When | Home shows |
|---|---|
| During the day | Today's tasks, with small woven-in moments (a note, a photo from today) |
| Evening | Wind-down: quick look at today, mood check, plan tomorrow |
| End of week | Week review, then set next week |
| End of month | Month review (committed vs. achieved), then set next month |
| End of phase | Phase review, a small ceremony. Optionally start the next phase. |

- **Night-before reminder** to plan tomorrow if I haven't yet (push notification).
- **Chat is always one gesture away** from any screen.
- Rituals get more deliberate as the horizon gets longer: the daily plan takes ~30 seconds, the
  phase review is worth sitting down for.

## Rescheduling (the agent's main job)

When something slips, the agent proposes how to absorb it within the fixed horizons:

- **Missed a day:** "Gym and 3 graph problems didn't happen. Move gym to Thursday and split the
  problems across Wed/Fri?"
- **Weekend pile-up:** when work stacks up near the end of the week, offer a choice:
  - push on the weekend (setting other plans aside), or
  - spill into next week.
  Show what each choice means for the month/phase goal, e.g. "spilling keeps you on pace for
  ~80% of the phase target."
- Suggestions take into account **mood**, upcoming plans, and how hectic the week is.
- The agent proposes, I decide. Nothing moves without a tap.

## Living sky

- Background follows the real sun and weather: bright midday, warm golden hour, deep night,
  soft rain when it's raining outside.
- Sun position computed on-device from location; weather from Open-Meteo (free, no key).
- Palette shifts the whole UI, not just the background. Contrast is checked at every point of
  the day.

## Memories

- **Big things** (trips, outings, events): their own tab, with photos, place, date, notes.
  This builds into the year-end visual timeline.
- **Small things** (a nice moment, a photo, a line about today): added inline and woven into
  the day view.
- Year end: scroll the whole year visually: goals, phases, memories, together.

## The agent

- A personal chatbot I'd use instead of general apps, because it knows my goals, plans,
  progress, mood, and memories.
- Persona set by my own system prompt. No injected host framing.
- Any current LLM API underneath; swappable.
- Reads and writes app data through a small set of tools (log progress, reschedule, fetch
  summaries, recall memories). Natural-language logging: "did legs and 3 graph problems."
- Memory lives on the server.
- Present inside the rituals (helps plan tomorrow, drafts the week review), not only in chat.

---

## Platform

- **Mobile first, Android.** Installable PWA, with web push for reminders.
- Works on desktop too, same app, layout adapts.

## Tech direction (tentative, decide after design)

- Frontend: can be rich and fancy. Hosted on Cloudflare Pages.
- Backend: Go, very lean. SQLite.
- Storage: Cloudflare R2 for photos and backups; local backups on the device too.
- Open question: real Go on a free VM (SQLite + Litestream to R2) vs. Go/TinyGo as Wasm on
  Workers + D1. Workers can't run regular Go natively.
- Free or near-free to run.

## Design direction (decided 2026-12-08)

- **Only the home screen follows the real sky** (sun height, weather, moon phase). Every
  other screen uses one calm theme: warm paper `#F6F1E9` / night `#0B1026`, ink `#1E2A3B`,
  single accent dusk coral `#C4574C` (light) / `#FF9A8B` (dark).
- **Art style: painterly** (hand-painted gouache, animated-film background feel). Sky plates
  and cloud cut-outs generated with ChatGPT image gen via opencode; sources in `design/sky/`.
- **No Milky Way.** Stars yes (twinkle, glints, shooting stars), real moon phase.
- **Things that fly** are the signature: jets (contrails by day, nav lights at night), bird
  flocks at dawn, fireflies on warm nights, shooting stars. Rare and gentle, never busy.
- **Mascot: a paper plane.** Finishing a task launches one; it lives in the chat button.
- **Motion in code, not video.** WebGL (OGL) sky, canvas 2D for flyers, CSS glass for now.
  Pause when hidden, respect reduced motion, cap DPR.
- **Fonts: Gambetta (display serif, with italics) + General Sans (UI)**, both Fontshare (ITF free licence). Chosen 2026-12-08. Zodiak + Satoshi is the liked runner-up.
- **Today's arc** fills the top of home: the waking day (6:30a–11:30p) as an arc, the sun
  (or moon after dark) riding it at "now", tasks as dots, the next one labelled.
- **Theme: dark by default, with a light/dark toggle** (decided 2026-12-08). No automatic
  day/night switching of the calm screens.
- **Mood capture: option B** (a dial over five words plus an optional line the agent reads).
- Unfinished tasks in the evening review read "not yet", not "didn't happen".
- Reviews: overall % = the average of each goal's %.
- **Name (decided 2026-12-09):** the app is **Erid**; the AI companion is **Rocky**. Inspired by
  the film/novel *Project Hail Mary* (Erid is Rocky's home world). Rocky is our OWN original stone
  creature (faceted pebble body, five stubby legs), not the film's design, so the app stays safe if
  ever published. Logo direction: a small faceted stone planet with an orbit arc and a sun dot
  (echoing the Home day arc). Rocky ideas for later: tumbling-pebble "thinking" indicator in chat,
  pebbles rolling in on task completion, optional soft chord sound on replies. Concepts: `design/brand/`.
- **Visual system v4 (decided 2026-12-09, replaces v3):** v3 read as "AI slop". v4 follows the
  fintech app Wint Wealth: neutral near-black, flat hairline panels (radius 12), solid white buttons,
  one silk-texture hero card with a big number per screen, green accent, gold for milestones, goal
  colours only as small dots and thin bars. Picks: Home = sky fades into the page (fade B "Horizon"),
  type = Gambetta + General Sans refined (titles 28/34 with weight contrast), spacing = compact
  (20px margins, 32px sections, 4px grid). Spec: `design/DESIGN-SPEC-v4.md` (section 9 = final picks).
- **Visual system v3 (Sarvam-inspired, superseded):** quiet glass (blur 20, near-clear fill, 1px hairline
  edge, no shadows), soft goal-colour blooms behind key cards (DSA indigo, fitness coral,
  reading green), a faint indigo top glow + a few stars in dark. Home cards are dark glass over
  the live sky at every hour. Full tokens: `design/DESIGN-SPEC-v3.md`.
- **Type: Gambetta (headlines, big numbers, agent's italic voice) + General Sans (UI) + Geist
  Mono (times, counts, labels, step numbers).**
- **Design board:** https://claude.ai/artifact/8Gsj29nrPv5LHdBWbamaX1 (pages: Home, Rituals,
  Plans & goals, Agent & settings, Archive). Local copies in `design/canvas/project/`.
- **Design locked 2026-12-09:** snapshot, manifest and decisions in `design/locked/v1-2026-12-09/`
  (`DESIGN-LOCK.md`). Canvas version `1796819018-94c6`. Brand: Erid + Rocky (spec section 10).
- Working prototype of the home sky: `prototype/` (`npm run dev`, open with `?debug`).

## Non-goals

- Not a general productivity tool or team app. One user.
- No streak-shaming, leaderboards, or guilt mechanics.
- No extending fixed deadlines.
- No feature without a place in the daily loop.
- Not a CRUD app with forms everywhere: the agent and the rituals do the heavy lifting.

---

## Open questions

- What the playful layer looks like concretely: what happens when a task is done, how progress
  toward a phase is visualised.
- Mood: how it's captured (one tap? a word?) and when.
- How the weekly plan is shaped: a list of weekly targets, or tasks pre-placed on days?
- Notifications beyond the nightly reminder: should the agent ever reach out on its own?

## Next step

Design is locked (2026-12-09, see `design/locked/v1-2026-12-09/DESIGN-LOCK.md`): 46 boards in v4.1
with the Erid/Rocky brand. Next: agree the v1 scope (proposed: first run, Home, evening ritual,
Plans & goals with week/month/phase rituals, Rocky chat, Settings; Memories and year in review in
v1.1), then build v1 (Go + SQLite + Cloudflare, PWA).
