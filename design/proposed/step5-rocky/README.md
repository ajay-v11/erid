# Step 5 · Rocky — proposed boards (not approved yet)

New screens for build step 5 that the locked boards don't cover. Same board format, tokens, type and spacing as `design/locked/v1-2026-12-09/` (`/_blob/<id>` paths are the locked canvas ids, so the locked `assets/` folder serves them). Every board has the Dark / Light tweak. Nothing here changes a locked board; once approved, record the changes under "Changes after lock" in `DESIGN-LOCK.md`.

## Boards and the decision each needs

| Board | What it shows | Decision for the owner (recommendation) |
|---|---|---|
| `ChatList` | Rocky tab › Chats: faded golden sky with one distant plane, Today / This week / Earlier, Trash row, New chat | Where the list lives. **Rec:** the Rocky tab opens the newest chat; the chat's back arrow (already on AgentChat) goes to this list. |
| `ChatActions` | Long-press a chat: rename inline, Move to trash | Rename + trash in one small sheet, no separate menu. **Rec:** yes. |
| `ChatTrash` | Trash: 30 days left counter, Restore / Delete forever (second tap to confirm), Empty trash, "Restored" toast | **Rec:** delete forever always asks once; restore never asks. |
| `ChatSettings` | Tap the subtitle under "Rocky": mode (Goals / General) and model, both per chat; interactive | Mode and model together in one sheet, shown always as the header subtitle "Goals · DeepSeek V4.1 Flash". **Rec:** yes. Price as a light ₹ / ₹₹ / ₹₹₹ tier, no numbers. |
| `ChatModes` | General mode: placeholder "Ask me anything", own quick replies; asking for a plans change offers "Switch to Goals"; a quiet divider marks the switch | **Rec:** General never changes plans; it offers the switch instead. New chats start in Goals. |
| `ChatAttach` | Paperclip in the mic's old spot; pending photo and file chips with ×; photo and file inside sent messages; a left-out file explained | **Rec:** the mic slot becomes attach (no voice in v1). Android's own picker, no custom menu. |
| `ProposalsNew` | Six new cards: multi-move week, new goal with roadmap, phase (fixed once it starts), month targets (gold "can't undo" note, "Set and lock"), week placement (WeekPlan's dot grid), journal draft. Apply flips to the done row with Undo (tap to try) | **Rec:** reuse the locked card shape for all; only the month card uses gold, as a warning that it locks. |
| `ProposalStates` | Tweak edits rows in place and re-checks with the pebbles; superseded (dimmed); dismissed (one line); stale ("things changed since" + Check again); failed (nothing changed + Try again); applied with Undo; undone | Undo window. **Rec:** Undo stays until something else changes the same items (then the card goes stale). No dismiss button: saying no in chat collapses it. |
| `Receipts` | Mood (5 dots, gold), Remembered (with "Open memory"), skip + roadmap tick, a log after Undo | **Rec:** every log keeps Undo in the receipt; Remembered links to the Memory screen. |
| `ChatIndicators` | Context bar = the header's bottom hairline filling up (gold past 80%), ₹ per reply in quiet mono, fallback note on that reply only, "getting long" notice, compaction divider with View | Show cost under every reply? **Rec:** yes, small mono, phone and web. |
| `ChatOptions` | "⋯" sheet: context 7.4k of 12k with the gold summarise mark, cost of this chat and month, Summary, New chat, Rename, Trash | **Rec:** yes. |
| `ChatSummary` | The compaction summary, readable, with "say so in chat to fix it" | **Rec:** summaries are read-only; corrections go through chat. |
| `BudgetWarn` | 80%: blue info bar with OK, once a month | **Rec:** shown once, dismissable. |
| `BudgetOver` | Over 100%: warm bar, stays all month, never blocks | **Rec:** stays visible; budget changes on the web only. |
| `RockyOff` | No model: Rocky dimmed, "Rocky is off", how to turn it on, what still works. No plane. | **Rec:** the Rocky tab stays and shows this, rather than hiding the tab. Ritual notes simply hidden. |
| `MemoryEdit` | AgentMemory with a pencil per line; inline edit (Save / Cancel / Forget this); "Rocky saved this from chat" meta and a green "New" for a day; Patterns off by default | Replace the × on each row with a pencil (forget moves inside edit). **Rec:** yes; fewer accidental forgets. |
| `DesktopChat` | Full desktop chat page: rail with **Rocky added**, Chats column, centered 680px conversation, context % and bar, attach + drop | Add Rocky to the desktop rail (DesktopHome has only the side panel). **Rec:** yes; the Home panel gets an "open full chat" icon. |
| `DesktopDebug` | Web-only request drawer (`</>` in the header): tokens in/out/cached, ₹, speed, each prompt block with its token count, Copy as JSON | **Rec:** web only, never on the phone; keys never shown. |

## Not designed (by plan)
Mic button, night-before nudge, ritual-note loading states (notes are hidden on failure).

## Research notes
- ChatGPT mobile: chat history in a side menu, newest first; model name sits by the message box and opens the picker ([OpenAI help](https://help.openai.com/en/articles/20001723)). Erid keeps the model in the header subtitle instead, next to the mode, so one tap shows both.
- Claude: long chats are summarised with a short visible notice ([Claude changelog](https://claude.com/changelog/idle-compaction-vs-code-and-desktop), [compaction docs](https://platform.claude.com/docs/en/build-with-claude/compaction.md)). Erid shows a "getting long" notice first, then a divider with View.
- Common to assistant apps: a small "memory updated" style confirmation after saving a fact; Erid's "Remembered" receipt with a link to Memory follows that, with Undo.

## Preview
Run `sh preview.sh` here and open [the local viewer](dist/index.html). This uses a copy of the locked viewer and links its assets locally.
