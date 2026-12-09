# Companion design spec v4 — "black, hairline, one rich object"

Overrides DESIGN-SPEC-v3.md for every visual decision. DESIGN-SPEC.md still holds the
board format rules (support.js line, holes, sc-for/sc-if, onClick/onChange, DCLogic,
picture slots, self-check) and the fixtures. Read both, then this.

Why v4: the owner said v3 "still looks like AI slop". The cause was decoration: blurred
colour blooms, star fields, an indigo top glow, glass on every card, pill buttons, big
24px radii, mono eyebrows everywhere and five competing colours. The reference now is
the Indian fintech app Wint Wealth (owner's screenshots): near-black, flat panels with
hairline borders, small radii, solid white buttons, serif headlines with weight
contrast, uppercase grey labels, lots of air, and ONE rich textured "hero" object per
screen with a huge number on it. Restraint is the whole look.

## 1. Rules in one breath

- Neutral black background. No blooms, no stars, no top glow, no gradients on panels.
- Panels are flat: `t.panel` fill + 1px `t.line` border + radius 12. No backdrop blur
  (blur only on the bottom nav and on sheets sitting over content).
- At most ONE hero object per screen: a silk-texture card (or on Home, the live sky
  card) with one huge number. Everything else is quiet.
- One accent colour, green, used sparingly: done checks, positive change, the one
  active link. Gold only for milestones/streak/ceremony (like Wint's laurels).
- Goals are told apart by a 6px dot and their label, never by big fills.
- Primary button: solid white, black text, radius 10, height 52. Secondary: outlined.
- Left-aligned, 24px side margins, 40px between sections, short centred divider
  (64×1) between major sections instead of more boxes.

## 2. Tokens (route every themed colour through `t`)

```js
var THEMES = {
  dark:  { bg:'#0D0D0E', panel:'#151516', panel2:'#1C1C1E', line:'#262628', lineHi:'#38383B',
           ink:'#F4F4F2', ink2:'#C9C9C6', muted:'#8C8C90', faint:'#5C5C60',
           btnBg:'#F4F4F2', btnInk:'#0D0D0E', accent:'#3DD27A', accentInk:'#0D0D0E',
           accentSoft:'rgba(61,210,122,.12)', gold:'#D8AE62', goldSoft:'rgba(216,174,98,.12)',
           dsa:'#A096FF', fit:'#FF8F66', life:'#6FA8FF', track:'#232325',
           nav:'rgba(13,13,14,.86)' },
  light: { bg:'#F6F5F2', panel:'#FFFFFF', panel2:'#F0EFEB', line:'#E5E3DE', lineHi:'#D2D0CA',
           ink:'#111112', ink2:'#3A3A3C', muted:'#6B6B6F', faint:'#A3A3A7',
           btnBg:'#111112', btnInk:'#FFFFFF', accent:'#1F9D55', accentInk:'#FFFFFF',
           accentSoft:'rgba(31,157,85,.10)', gold:'#A87B2E', goldSoft:'rgba(168,123,46,.10)',
           dsa:'#6C5CE7', fit:'#E0603A', life:'#2F6FD6', track:'#E9E7E2',
           nav:'rgba(246,245,242,.88)' }
};
```

Theme tweak as before:
`data-props='{"theme":{"editor":"enum","options":["dark","light"],"default":"dark"},"$preview":{"width":390,"height":844}}'`

Contrast: muted #8C8C90 on #0D0D0E ≈ 6.3:1, on #151516 ≈ 5.8:1. Never put muted text on
panel2 at under 13px. `faint` is for disabled icons and tick marks only, never text.

## 3. Type

Same three families and helmet lines as v3 (Gambetta, General Sans, Geist Mono link).
Their jobs change:

- **Gambetta** — screen titles and section titles only. Use weight/colour contrast like
  Wint's "**Invest in** Bonds": first part `font-weight:500; color:t.ink`, second part
  `font-weight:400; color:t.ink2`. Title 32/38, section title 22/28. Italic only for the
  agent's quoted voice, and sparingly.
- **General Sans** — everything else. Body 15/22. Row title 15/500. Meta 13/18 muted.
  Buttons 16/500 (Wint's buttons are medium, not bold).
  **Labels/eyebrows**: General Sans 500, 12px, uppercase, letter-spacing .06em,
  `t.muted` (NOT mono any more).
  **Hero numbers**: General Sans 600, 64–76px, line-height .9, letter-spacing -0.045em,
  with a quiet metallic fill:
  `background: linear-gradient(180deg,#FFFFFF 0%,#E9E6E0 55%,#BDB8AE 100%);
   -webkit-background-clip:text; background-clip:text; color:transparent;`
  followed by a small unit in 18px/500 at 70% opacity (like "11% YTM").
- **Geist Mono** — only for times (7:30a), dates in lists, counts (3 / 4). 12–13px.

## 4. Components

- **Panel**: `background:t.panel; border:1px solid t.line; border-radius:12px;
  padding:20px`. Rows inside are separated by `1px solid t.line` with the divider
  inset to start where the text starts (like Wint's More info list).
- **Hero card** (one per screen): radius 12, overflow hidden, two parts like Wint's
  bond card: an upper textured area (height 170–220) with a chip top-left
  (`background:rgba(0,0,0,.55); color:#F4E6C8; radius 6; padding 6px 10px; 13px/500`),
  the hero number + unit, and one muted line under it (`rgba(255,255,255,.78)`); then a
  lower flat strip (`t.panel`, padding 16 20) with a row: 40px square tile radius 8
  (white bg with a coloured glyph, or goal dot) + title 16/500 + meta 13 muted.
  Texture: `background: linear-gradient(90deg, rgba(0,0,0,.55), rgba(0,0,0,0) 65%),
  url(<TEX>) center/cover;` In light mode the textured area stays dark (it's an object,
  like a card in a wallet), only the lower strip follows the theme.
  Textures (uploaded blobs): see section 8.
- **Buttons**: primary `background:t.btnBg; color:t.btnInk; border:0; radius:10;
  height:52; font 16/500`, full width; with a trailing chevron when it opens something
  (Wint's "Start KYC  >": label left, chevron right, padding 0 20). Secondary:
  `background:transparent; border:1px solid t.lineHi; color:t.ink`. Text link: accent
  colour, 15/500 ("Reset PIN" style). Segmented choices (e.g. Carry / Let go):
  two outlined buttons radius 10, selected = `t.panel2` fill + `t.ink` 1px border.
- **Chips / filters**: height 36, radius 8, `border:1px solid t.lineHi`, 14/500,
  padding 0 14. Selected: `background:t.ink; color:t.bg; border-color:t.ink`.
- **Checks**: open = 22px circle `1.5px solid t.lineHi`; done = 22px circle filled
  `t.accent` with a `t.accentInk` tick, done row title `t.muted` (no strike-through).
- **Stat pair**: two panels side by side (gap 12), each: number 20/600 ink, label 14 muted
  (Wint's "236500+ investors").
- **Trust/ceremony band**: a panel with a gold 1px border (`t.gold` at 50% → use
  `rgba(216,174,98,.45)`), gold uppercase label centred on the top border, three
  items separated by "·". Use only for milestones (streak, phase end, year close).
- **Info bar**: full-width strip, `background:#1B2A55` (dark) / `#E6ECFA` (light), 14/500,
  small (i) icon. For one-off notices (offline, sync failed).
- **Divider**: centred 64×1 `t.lineHi` with 40px above and below.
- **Bottom nav**: full width, `background:t.nav; backdrop-filter:blur(16px);
  border-top:1px solid t.line; height 84 (incl. 22 home-indicator space)`; 4 items, each
  a 24px outline icon (1.6 stroke) over a 12/500 label; active `t.ink`, inactive `t.muted`.
  No pill, no floating capsule. Items: Today, Plans, Companion, Memories.
- **Top bar**: 56 high: left = small paper-plane mark (20px, `t.ink`) or a back arrow
  (24px, 1.6 stroke) followed by the page name in Gambetta 22 `t.ink2`
  (Wint's "← Navi Finserv"); right = one icon button. A 1px `t.line` under it only on
  scrolled/detail screens.
- **Icons**: thin outline, 1.6 stroke, round caps, 24px. No emoji. No filled blobs.
- **Agent note**: no mascot card. A panel with label "COMPANION" and the line in
  General Sans 15 `t.ink2`; optional text-link action in accent.

## 5. Spacing and layout

- Screen 390×844. Side margins 24. Status-bar space 52 top.
- Title block: 24 below top bar. Section gap 40 (32 when tight). Inside panels 20.
- Lists breathe: row height 56 (title + meta) or 52 (single line).
- Prefer fewer, bigger things. If a screen has more than 5 panels, merge or cut.

## 6. Paper-plane identity

Keep the paper plane as Companion's mark but draw it OUR way: an open, folded-paper
outline (two strokes, not a solid filled glyph in a rounded square, which is how
Stable Money's logo looks). The flight animation on completing a task stays.
Mark SVG (20×20, stroke currentColor):
```html
<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round" aria-hidden="true"><path d="M21.5 3 2.5 10.2l7 2.6L21.5 3z"/><path d="M21.5 3 9.5 12.8V20l3.6-4.4"/><path d="M21.5 3l-4.2 16.2-7.8-6.4"/></svg>
```

## 7. Converting a board

Keep structure, content, copy, interactions and holes. Replace the visual layer:
delete blooms, stars, glows, ornament flourish, glass classes; swap THEMES for v4;
apply components above; pick the single hero object (or none). Re-do the arithmetic
self-check for 24px margins (content width 342). Save under the NEW filename you are
given (v4 boards are new files; never overwrite an existing board).

## 8. Assets

Textures (dark silk, 1536×1024): gold /_blob/a0870c946c2cdb429c33e4677c60482a, violet /_blob/0a810daff165002073dc1cc28c1f37e9, ember /_blob/4e3d0b1f39ef3e467b0167c8e1b9ec98,
ocean /_blob/373ccab7ea0c6f22252717a2f8f06d51, jade /_blob/e795b948b49a11c43068faf57ddabe23. Goal mapping: DSA → violet, Fitness → ember,
Life → ocean, milestones/ceremony → gold, weekly/overall progress → jade.
Sky plates and sprites: as in DESIGN-SPEC-v3 / the Home boards.

---

## 9. Owner's picks, 2026-12-09 (v4.1) — these override sections 3, 5 and the Home rules above

Chosen from the "v4 studies" page:

- **Home = fade B "Horizon"** (reference: `v4/boards/HomeFadeB.dc.html`). No card around the sky.
  The sky (plate, clouds, flyers, sun, day arc) is one full-width container from y=0, ~470px tall,
  faded with `mask-image: linear-gradient(180deg,#000 0%,#000 57%,transparent 100%)` so it melts
  into the theme background in both themes. On the sky: top bar, greeting, muted line, the metallic
  hero number "3 left today" with weather right-aligned on the same row, the arc. The Up next row
  floats in the fade zone as a flat panel (t.panel at 85% opacity, no blur). Then TODAY + task panel,
  bottom nav. Text on the sky is white in both themes with a soft text-shadow
  (0 1px 12px rgba(0,0,0,.35)). Each time of day uses its own plate and flyers (dawn, midday,
  golden, night, evening) exactly as the old Home boards did.
- **Type = Gambetta + General Sans, refined** (reference: `v4/boards/TypeGambetta.dc.html`):
  - root: `-webkit-font-smoothing: antialiased`
  - screen title Gambetta 28/34 (compact), `letter-spacing:-0.022em`, first part 500 ink, rest 400 ink2
  - section title Gambetta 22/28, same tracking and weight contrast
  - body 15/22; row title 15/500; meta 13/18 muted; buttons 16/500 with `letter-spacing:.005em`
  - label: 12/16, 500, uppercase, `letter-spacing:.08em`, muted
  - hero number: General Sans 600, 64px, line-height ≈ .9, `letter-spacing:-0.05em`, metallic fill;
    unit 17/500 at 70% white
  - Geist Mono 500 only for times, dates in lists and counts (12–13px)
- **Spacing = compact** (reference: `v4/boards/SpaceCompact.dc.html`), strict 4px grid:
  - side margins **20** (content width 350)
  - top: status space 52, top bar 44–56
  - title → subtitle 4; title block → first content 16–24
  - section gap **32**; label → panel **12**
  - panel padding **16** (hero lower strip 12×16)
  - rows: single-line 48, two-line 56, three-line (title/meta/bar) 72
  - hero textured area 160 tall; hero card radius 12; buttons 48–52
  - progress bars 4px

## 10. Brand, locked 2026-12-09 (overrides section 6)
- App: **Erid**. Companion: **Rocky**, the film's Rocky (approved art `brand/rocky5-3d.png`, transparent cutout `brand/rocky-cutout.png`).
- App icon: amethyst faceted planet with gold orbit on violet silk (`brand/erid-appicon.png`, mask radius 22.37%).
- In-app mark: Erid planet line glyph (heptagon planet, arc, sun dot). No paper plane anywhere.
- Rocky tab icon: stone speech bubble with three dots.
- Rocky in chat: large standing Rocky in the empty space above the messages (scrolls away), plain text header "Rocky / knows your week". Small 28px avatar beside his messages.
- Rocky thinking: three tumbling pebbles (warm stone #8B7355 / #A08060 / #6E5A44), static under reduced motion.
- Splash: Rocky with a gentle idle bob above the "Erid" wordmark (Gambetta 500, 34px).
