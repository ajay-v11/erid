# Brief: convert boards to v4.1

You are converting artboards of the "Companion" personal app (habit tracker, diary, AI companion)
on a Claude Design canvas to its final visual system. Files only: no publishing, no network.

Read in order:
1. /Users/ajay/code/companion/design/DESIGN-SPEC.md — strict board format rules and self-check
   (support.js line, holes, sc-for/sc-if, onClick/onChange, DCLogic, picture slots never inside sc-for).
2. /Users/ajay/code/companion/design/DESIGN-SPEC-v4.md — the visual system. **Section 9 holds the
   owner's final picks and overrides everything above it** (compact spacing: 20px margins, 32px
   sections; refined Gambetta type with 28/34 titles; Home sky fading into the page).
3. Reference boards, already approved by the owner (match their look exactly):
   - /Users/ajay/code/companion/design/v4/boards/TypeGambetta.dc.html (type, components)
   - /Users/ajay/code/companion/design/v4/boards/SpaceCompact.dc.html (spacing, hero card, lists, nav)
   - /Users/ajay/code/companion/design/v4/boards/HomeFadeB.dc.html (Home, sky fade)
   - /Users/ajay/code/companion/design/v4/boards/Plans4.dc.html and GoalDSA4.dc.html (v4 detail
     screens; their spacing is the older 24px version, so apply section 9 spacing)

Sources are the current v3 boards in /Users/ajay/code/companion/design/canvas/project/<Name>.dc.html.
Write each result to /Users/ajay/code/companion/design/v4/out/<Name>.dc.html (SAME filename as the
source). Keep content, copy, structure, interactions, state logic and holes; replace the visual
layer: delete stars, blooms, top glow, glass, ornament flourish, pill buttons, 24px radii, coral;
use v4 THEMES through `t` with the dark/light theme tweak; one hero object per screen at most
(silk texture per spec section 8 mapping, or none — many screens should have none); prefer fewer,
bigger things; cut clutter and say what you cut. Keep the board width; set the height to what the
content needs and update `$preview` (phone screens that were 844 should stay 844 unless they scroll).
Do the arithmetic self-check (content width 350 at 20px margins). No emoji. onChange, not onInput.

Reply under 200 words: per board, the final size, the hero (if any), what you cut/merged, and any
rule you could not follow.
