# Companion design spec v3 (overrides DESIGN-SPEC.md where they differ)

Read DESIGN-SPEC.md first for format rules, fixtures, shared pieces and the self-check.
This file replaces its sections 2 (tokens), 3 (type) and the glass rules, and adds a
theme switch. The owner's decisions behind it:

- **Dark is the default for every screen.** Light mode exists only as a user toggle.
  There is NO automatic day/night switching on calm screens any more (old "night theme for
  evening rituals" rule is gone: everything is dark unless the toggle says light).
  The Home screen keeps its live painted sky (not your concern unless told).
- **Inspiration: sarvam.ai.** Take its restraint: quiet glass with hairline edges, soft
  blooms of colour glowing behind the glass, serif + grotesk + mono type, generous space,
  big radii, numbered panels. Do not copy their logo, ornament or copy.
- Mood capture = option B (dial over five words + optional line). Unfinished tasks in the
  evening read "not yet", never "didn't happen".

## A. Theme switch (every calm screen)

Declare a tweak and route every theme colour through one token object:

```
data-props='{"theme":{"editor":"enum","options":["dark","light"],"default":"dark"},"$preview":{"width":390,"height":844}}'
```

```js
var THEMES = {
  dark:  { bg:'#090C1A', bg2:'#0E1226', ink:'#EEF0F7', muted:'#A3AAC2', faint:'rgba(238,240,247,.08)',
           glass:'rgba(255,255,255,.045)', glass2:'rgba(255,255,255,.075)', edge:'rgba(255,255,255,.10)',
           edgeHi:'rgba(255,255,255,.16)', btnBg:'#EEF0F7', btnInk:'#090C1A', accent:'#FF9A8B',
           dsa:'#8B7CFF', fit:'#FF7A55', life:'#3CC79A', glowA:.34, track:'rgba(255,255,255,.08)' },
  light: { bg:'#F4F2EE', bg2:'#ECE9E3', ink:'#1E2A3B', muted:'#5C6677', faint:'rgba(30,42,59,.07)',
           glass:'rgba(255,255,255,.55)', glass2:'rgba(255,255,255,.75)', edge:'rgba(30,42,59,.08)',
           edgeHi:'rgba(255,255,255,.95)', btnBg:'#1E2A3B', btnInk:'#F6F1E9', accent:'#C4574C',
           dsa:'#6C5CE7', fit:'#E8552F', life:'#168A61', glowA:.22, track:'rgba(30,42,59,.08)' }
};
// in renderVals():  var t = THEMES[this.props.theme === 'light' ? 'light' : 'dark'];  return { t: t, ... }
```

Then in markup: `style="background: {{t.bg}}; color: {{t.ink}}"` etc. (style holes are
allowed for a declared tweak). Every colour that differs between themes MUST come from `t`.
Both themes must pass contrast (muted text 4.5:1 on its surface: the values above do).

## B. Surfaces: quiet glass (Sarvam-style)

- Base: `{{t.bg}}`. Add ONE soft top glow on every screen: a 520×420 radial gradient
  of deep indigo (`rgba(70,86,200,.28)` dark / `rgba(140,160,250,.22)` light) fading to
  transparent, centred above the top edge. Optional: 10–16 tiny static stars in the top
  220px in dark mode only (1–1.5px white dots, opacity .3–.7), a nod to the night sky. No
  Milky Way, no busy patterns.
- **Blooms:** behind the 1–3 most important cards, a blurred colour bloom in that card's
  goal colour: an absolutely positioned div ~260×200, `border-radius:50%`,
  `background: radial-gradient(closest-side, <goal colour at glowA alpha>, transparent)`,
  `filter: blur(30px)`, placed so it peeks out from behind the card's edge. Max 3 per
  screen. Coral (`t.accent`) is allowed for the main action/ceremony.
- **Cards (glass):** `background: {{t.glass}}; border: 1px solid {{t.edge}};
  border-radius: 24px; -webkit-backdrop-filter: blur(20px) saturate(1.2);
  backdrop-filter: blur(20px) saturate(1.2);` NO drop shadows, NO inset highlight
  gradients. Optional 1px top hairline brighter: `box-shadow: inset 0 1px 0 {{t.edgeHi}}`
  at most (dark: keep it subtle). Raised/selected state: `{{t.glass2}}` + `{{t.edgeHi}}`.
- Inner tiles radius 16, chips/buttons pill. Dividers `1px solid {{t.faint}}`.
- Primary button: pill, height 52, `background:{{t.btnBg}}; color:{{t.btnInk}}`,
  font 15/600. Secondary: glass pill with `{{t.edge}}` border.
- Tab bar / sheets: same glass, stronger blur (24px), `{{t.glass2}}` fill.
- Numbered panels (Sarvam's "01 Research | 02 | 03"): use where a screen walks through a
  few items (week review targets, phase stats): one open panel, others collapsed as narrow
  labelled strips, tap to open. Mono numerals "01".

## C. Type (three families)

Helmet: keep the six @font-face lines from DESIGN-SPEC.md section 3, and ADD this as the
first line inside `<helmet>` (before `<style>`):

```html
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Geist+Mono:wght@400;500&display=swap">
```

- **Gambetta** (serif): screen titles 34/1.05, big numerals 56–80/0.9, card titles 21,
  italic for the agent's voice and ceremonial phrases.
- **General Sans**: body 15/1.45, row titles 14.5/500, buttons 15/600.
- **Geist Mono** (500): eyebrows/section labels (11px, uppercase, letter-spacing .08em,
  `{{t.muted}}`), times ("7:30a"), counts ("14 / 22"), small percentages, dates, step
  indicators ("02 / 03"), numbered panels ("01"). Not for sentences.

## D. Ornament

Above ceremonial or section-opening headlines you may place this small flourish (a
dotted flight path ending in a tiny paper plane), centred, 72×18, `{{t.muted}}`:

```html
<svg width="72" height="18" viewBox="0 0 72 18" aria-hidden="true" fill="none"><path d="M2 14c12-10 24-10 34-5s20 4 26-3" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-dasharray="1 4"/><path d="M70 3.5 60 1.5l2.6 3.2z" fill="currentColor"/><path d="M70 3.5 61 8l1.6-3.3z" fill="currentColor" opacity=".6"/></svg>
```

## E. Converting an existing board

You are given boards drawn to the old spec. Keep their structure, content, interactions
and copy (except where this file changes copy), and convert the visual system: dark-first
tokens through `t`, the theme tweak, quiet glass, blooms, mono where listed, ornament where
it earns its place. Remove old warm-paper backgrounds, heavy shadows and glossy gradients.
Re-run the arithmetic self-check (mono is wider: ≈ 0.6 × font-size per character).
The old `onInput` handlers have been changed to `onChange` already; keep `onChange`.
Keep the same filename. Report as before.
