# Companion: design spec for round 2 (read all of it before drawing)

You are drawing screens for **Companion**, a personal app used by ONE person (the owner):
habit tracker + self-motivation + digital diary + a personal AI agent. Read
`/Users/ajay/code/companion/PRODUCT.md` first: it holds the principles, the time model
(phase/month fixed, week/day flow), rituals and the agent's job. Design to it.

**Feeling:** "getting across the stream like a gentle breeze". Playful, light, premium
(Apple-quality), never guilt-y. Honest numbers shown plainly ("38%"), no red badges,
no streak shaming. The agent proposes, the owner taps to approve.

The home screen (done, see `REFERENCE-HomeMidday.dc.html` in this folder) follows the
real painted sky. **Every other screen uses the calm theme below.** Study the reference
file for markup patterns (glass, tasks, tab bar, paper-plane mascot, DCLogic state,
sc-for/sc-if, onClick) and match its level of polish.

---

## 1. Output format (Claude Design canvas artboards). Rules that fail silently.

Write each artboard as ONE self-contained file `<Name>.dc.html` in your assigned folder.
Do NOT publish anything; the lead integrates. You cannot render or screenshot: check
layout by arithmetic (see 6).

Skeleton (keep the `support.js` line EXACTLY):

```html
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Screen name</title>
<script src="./support.js"></script>
</head>
<body>
<x-dc>
<helmet>
<style>
body{margin:0}
/* @font-face block from section 3, keyframes, classes that use url() */
</style>
</helmet>
<div style="position: relative; width: 390px; height: 844px; overflow: hidden; ...">
  ...markup...
</div>
</x-dc>
<script type="text/x-dc" data-dc-script data-props='{"$preview":{"width":390,"height":844}}'>
class Component extends DCLogic {
  constructor(props) { super(props); this.state = { /* ... */ }; }
  renderVals() { return { /* every {{hole}} used in markup */ }; }
}
</script>
</body>
</html>
```

- Close every non-void element; quote every attribute. Root is FIXED size (390×844 phone,
  or the size you're told). `$preview` must equal it.
- Inline `style="…"` for layout; `<helmet><style>` only for @font-face, keyframes, page
  basics and any rule using `url(...)` (never put `url()` in inline style).
- `{{hole}}` is a dotted lookup into `renderVals()` only, never an expression.
  Holes may be used inside attribute values, e.g. `style="width: {{w}}px"`.
- Lists: `<sc-for list="{{items}}" as="it" hint-placeholder-count="4"> ... {{it.title}} ... </sc-for>`.
  Branches: `<sc-if value="{{it.done}}" hint-placeholder-val="{{ false }}"> ... </sc-if>`.
  Events: `<button type="button" onClick="{{it.toggle}}">` where `toggle` is a function
  you create in renderVals (see reference). State via `this.setState`.
- Classic JS only (`var`, `function`, no imports, no arrow-free requirement but keep it simple).
  All UI is markup, never built by script (no innerHTML/appendChild).
- NO `<iframe>`, `<object>`, `<embed>`, no network except the `/_blob/...` URLs listed
  here, no global keydown handlers, no emoji (icons are inline stroke SVG, 1.6–1.8 stroke,
  round caps, `aria-hidden="true"`).
- Real `<button>`, `<a href="#">`, `<input>`/`<textarea>` with `<label>` (or aria-label).
  Icon-only buttons get `aria-label`. Touch targets ≥ 44px.
- No fake status bar. Leave ~52px top padding for the phone's status area.
- Text contrast ≥ 4.5:1 (even small grey labels). Use the muted colours given below; they pass.
- No lorem ipsum, no invented marketing stats. Use the shared fixtures in section 5.
- Interactivity is welcome where it shows the idea (tap to select a mood, apply a plan,
  toggle a choice), kept small. Animations are CSS keyframes in helmet; subtle.

## 2. Calm theme tokens

Light (default for daytime screens):
- background `#F6F1E9` (warm paper), surface/card `#FFFFFF` at 70–100% or `#FBF8F3`
- ink `#1E2A3B`, muted `#5C6677` (passes on paper), faint line `rgba(30,42,59,.09)`
- accent: dusk coral `#C4574C` (primary actions, highlights) — use sparingly
- goal colours (dots, progress, icons): DSA `#7B6CF6` (deep `#5B4BD6`),
  Fitness `#F2643F` (deep `#D9472A`), Life `#1E9E70` (deep `#137A55`)
- primary button: `background:#1E2A3B; color:#F6F1E9`, pill (radius 999px), height 52
- secondary button: transparent with `1px solid rgba(30,42,59,.18)`, ink text
Night (for evening/night rituals, ceremonies):
- background `#0B1026`, surface `#151A33`, raised `#1C2244`, line `rgba(255,255,255,.08)`
- ink `#ECEEF6`, muted `#A9B0C8`, accent coral `#FF9A8B`
- primary button: `background:#ECEEF6; color:#0B1026`

Glass on calm screens: cards on paper are mostly solid-ish
(`background: rgba(255,255,255,.72); border:1px solid rgba(255,255,255,.9);
box-shadow: 0 1px 0 rgba(255,255,255,.8) inset, 0 8px 28px rgba(30,42,59,.07)`),
the floating tab bar and sheets use real glass
(`backdrop-filter: blur(22px) saturate(1.15)` over content).

Radii: cards 24, inner tiles 16, chips/buttons 999. Spacing: 16px screen gutters, 12px
between cards, 8/12/16/24 rhythm. Shadows soft and low. No gradient washes, no
left-border accent cards.

Paper texture (optional, light screens): a very faint noise is fine via an SVG
`feTurbulence` data-free approach is NOT allowed (no data: URIs); simply skip texture.

## 3. Type

Display: **Gambetta** (serif, has italic). UI: **General Sans**. Paste this exactly into helmet:

```css
@font-face{font-family:'Gambetta';src:url(/_blob/a6883a5034719ae82f2f285179f50f39) format('woff2');font-weight:400;font-style:normal}
@font-face{font-family:'Gambetta';src:url(/_blob/08c05b01a915c7d1f7397e18488c5148) format('woff2');font-weight:500;font-style:normal}
@font-face{font-family:'Gambetta';src:url(/_blob/86ae41a1342008b224a535f770ad8485) format('woff2');font-weight:400;font-style:italic}
@font-face{font-family:'General Sans';src:url(/_blob/1a46aafb7ede16108365e0befa20a97f) format('woff2');font-weight:400}
@font-face{font-family:'General Sans';src:url(/_blob/0f4e7a920b84824314877b5784a4f13f) format('woff2');font-weight:500}
@font-face{font-family:'General Sans';src:url(/_blob/6481d3bb899243fd19d02979d8c45ae0) format('woff2');font-weight:600}
```

Scale: screen title Gambetta 34/1.05 (-0.015em); big numbers Gambetta 56–72/0.9;
card title Gambetta 21/1.15; body General Sans 15/1.45; row title 14.5/500;
meta 12–12.5 muted; eyebrow 11px 600 uppercase letter-spacing .14em muted.
Italic Gambetta is the "voice" for gentle agent lines and ceremonial phrases.

## 4. Shared pieces

- **Tab bar** (on top-level tabs only: Plans tab etc., not on modal/ritual flows): copy the
  `<nav>` from the reference (Today · Plans · Memories pill + round chat button with the
  paper plane), restyled for the calm theme (glass over paper, ink text, active pill
  `#1E2A3B` bg with `#F6F1E9` text). Set the right tab active.
- **Paper-plane mascot** = the agent. SVG (26×18):
  `<svg width="26" height="18" viewBox="0 0 26 18" aria-hidden="true"><path d="M25 8.5 1 1l5 7.5z" fill="#FFFFFF"/><path d="M25 8.5 1 16l5-7.5z" fill="#DCE3F2"/><path d="M25 8.5H6l-2 3.5z" fill="#AEBBDA"/></svg>`
  On light backgrounds put it on a small ink (#1E2A3B) circle, or recolour fills to
  `#1E2A3B/#5C6677/#8A93A6`. Agent messages/proposals carry it.
- **Agent proposal card**: plane + italic Gambetta line, a compact diff of what moves
  (e.g. "Push day  Wed → Thu"), and two buttons: Apply (primary) · Tweak (secondary).
- **Sheets** (bottom modals): rounded top 28, grabber 36×5, glass or paper.
- Painted assets (use sparingly on calm screens: e.g. one small cloud, a tiny plane
  sprite in an empty state, or a full painted sky for a ceremony moment). In helmet
  classes via `url(...)` or as `<img src>`:
  - sky plates (941×1672 portrait paintings): dawn `/_blob/d7e724c8e13eac3d9ecfc7cf08128206`,
    midday `/_blob/1875d8490e70c488815d72c660c20137`, golden `/_blob/5fcecd530d527d79828ac56b5f602b46`,
    night `/_blob/3a81e6acdfde6309f15667b15ca715f1`
  - cloud cut-outs (transparent): cumulus `/_blob/d54833e50aa3461ccdce32c023da30d6`,
    wisps `/_blob/c32440ea50443227da9c02d03f883d8f`
  - sprites (transparent, painted): jet from below `/_blob/b7251e982e90158c32264487e142f3c3`,
    swallow 4-frame flap sheet 560×155 `/_blob/3f30a31ad9607e2eb186f78c6c76d479`,
    hot-air balloon `/_blob/16fd32febb26ccd979d7a6afb95cd058`,
    cream/coral prop plane (side view, faces right) `/_blob/d10f805aa9e1c6007d77ab76cb219dd7`

## 5. Shared fixtures (use these so screens agree)

- Today: Tuesday 8 December 2026. Owner wakes 6:30a, sleeps 11:30p.
- Phase: **"DSA Sprint"**, 12 weeks, 3 Nov 2026 → 25 Jan 2027, today = day 36 of 84
  (43% of time). Phase goals: finish Graphs + DP roadmap sections (progress 41%),
  gym 3×/week average (on pace 2.6), read 6 books (2 done).
- Month: **December**, set 30 Nov, locked. Goals: Graphs section done (14 of 22 topics),
  12 gym sessions (5 done), 2 books (1 done). Month time elapsed 26%.
- Week 50 (7–13 Dec): targets: 10 graph problems (3 done), 3 gym (1 done),
  read 5× (2 done), 1 outing with friends (0).
- Today's tasks: BFS & DFS 3 problems (done, 7:30a), Revise topological sort (4:00p, 15 min),
  Push day (7:15p, moved from yesterday), Read 20 pages (9:30p).
- Tomorrow (agent's draft): Dijkstra 2 problems 7:30a, Pull day 7:00p, Read 9:30p,
  call Mom 6:00p (free-form, untagged).
- DSA roadmap sections: Arrays & Hashing (done), Two Pointers (done), Sliding Window (done),
  Stack (done), Binary Search (done), Linked List (done), Trees (done), Tries (done),
  Heap (done), Backtracking (done), **Graphs (current, 14/22: BFS, DFS, topo sort,
  union-find done; Dijkstra, Bellman-Ford, Prim, Kruskal… next)**, 1-D DP, 2-D DP, Greedy,
  Intervals, Math & Geometry, Bit Manipulation.
- Fitness: Push/Pull/Legs split, 3×/week; recent: Mon skipped, Sat legs, Thu pull.
- Agent persona: warm, brief, a little playful, never preachy.
- Mood scale (if needed): sky words, stormy · rainy · cloudy · sunny · clear (or your variant).

## 6. Self-check before you finish (arithmetic, no rendering)

For each artboard: sum heights of stacked blocks (line count × line-height + padding + gaps)
and confirm everything fits inside the root (or is intentionally scrollable inside an
`overflow-y:auto` region). Estimate wraps: General Sans ≈ 0.52 × font-size per character,
Gambetta ≈ 0.47 ×. Confirm no text collides, nothing clips, every `{{hole}}` exists in
renderVals, every sc-for list exists. Fix real faults.

## 7. What to return

A short list: `filename | title for the frame | width×height | one line on what it shows`,
plus any design decisions or open questions worth the owner's attention (≤ 6 bullets).
Keep copy realistic and kind. Quality bar: a premium iOS-grade app, not a CRUD form.
