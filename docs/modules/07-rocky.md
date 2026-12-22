# 07 · Rocky profiles

**Status:** building (main, stages 2, 3 and 5W complete) · **Build step:** 5 (main) and 6 (private) · **Package:** `server/rocky` · **Depends on:** agent, models

## Purpose
Who Rocky is in each context: system prompt, modes, tools and where the data goes. Same engine, same model picker.

## Features · main Rocky
- **Stage 2:** signed-in API for model availability, catalogue summaries, persona, chat creation, list, transcript, send, resume and stop. New chats use Goals and the main profile's model. The default persona is Warm coach. `rocky_persona` stores the selected tone and edited prompt. (Stage 3 replaced its conversation-only prompt.)
- **Shared client:** `api.rocky` plus `useRockyStatus`, `useRockyModels`, `useRockyPersona`, `useRockyChats` and `useRockyConversation` (5W; it replaced stage 2's `useRockyChat`). Keep the last complete event's `seq` to resume. Disconnecting ends only the subscription. Stop cancels the turn and keeps partial text. A turn's stream ends with `done`; one that ends sooner was cut, and the hook resumes with `after=<last seq>&epoch=<epoch>` (up to 5 tries with backoff, then an error state). Every event carries the server's boot `epoch`: seq restarts at 1 on each boot, so a new epoch (or nothing left to replay) reloads the saved transcript instead of trusting the old cursor.
- **Stage 3 · tools and proposals (2026-12-20):**
  - **Tool packs:** `server/plans/planstools` and `server/journal/journaltools` wrap the modules' typed reads and ops; Planning and Journal never import the engine (a test checks with `go list -deps`).
    - Reads: `plans_today`, `plans_day`, `plans_week`, `plans_month`, `plans_phase`, `plans_goals`, `plans_goal`, `plans_goal_activity`, `plans_progress`, `plans_task`, `plans_ritual`, `journal_day`, `journal_days`, `journal_search`. Short plain lines with IDs first.
    - Logs, applied at once with a receipt and Undo: `plans_log_done`, `plans_log_skip`, `plans_tick_roadmap`, `journal_log_mood`.
    - Proposals, applied only on a tap: `plans_propose_day`, `plans_propose_reschedule`, `plans_propose_week` (targets plus placing new and existing tasks; current placements it doesn't mention are kept), `plans_propose_goal` (with its roadmap), `plans_propose_roadmap`, `plans_propose_phase`, `plans_propose_month`, `journal_propose_entry` (added at the end of the page unless replace).
  - **Modes, per chat:** Goals gets every tool. General gets `plans_today`, `plans_progress` and `journal_days`, and no logs or proposals; asked for a change, it offers to switch. New chats start in Goals; `POST /chats {mode}` and `PATCH /chats/{id} {mode}` set it.
  - **Prompt:** a small fixed Erid block, then the mode block, then the persona exactly as saved. Goals sends a brief with every message: the time, a 14-day calendar (dates and ISO weeks), today and tomorrow with task IDs, week and month pace, the phase, goals, and today's mood and page. General sends just the time. The brief rides with the newest message, so the prompt and history stay cacheable. History cap 4,000 tokens, so a call stays near 8k input tokens with the ~3.8k of prompt, tools and brief (tested). Old tool results go as a stub.
  - **Cards:** each proposal or log has a `card` (lines with the change, pace before and after per week, month or phase and its targets, checks, a journal draft's text, a mood). A newer proposal from the same tool supersedes the pending one. A month lock and a phase that has started say `can_undo: false` up front.
  - **Card actions:** `GET /chats/{id}/proposals`; `POST /proposals/{id}/apply` (optional tweaked `ops`, previewed again; refused ops are 400 and it stays pending; a stale fingerprint is 409 `stale` with the proposal), `/preview` (tweaked ops, nothing saved), `/recheck` (Check again, Try again, Apply again), `/dismiss`, `/undo` (409 `stale` with `can_undo` now false when the items changed). Messages list their receipts with `proposal_id`; live `receipt` events carry the card.
  - **Saying no in chat (2026-12-22):** Rocky calls `close_proposal`, which dismisses its open card in this chat (it must name one when several are open). Goals mode only; no plans change, and Show brings the card back.
  - **Feedback:** after the owner applies, dismisses or undoes a card, the next message tells Rocky in one bracketed line; the transcript shows only what the owner typed.
  - **Client:** `api.rocky.create(mode)`, `setMode`, `proposals`, `apply`, `preview`, `recheck`, `dismiss`, `undo`; hooks `useRockyProposals(chatId)` (list plus apply, undo, recheck, dismiss and preview mutations; apply and undo refresh Planning and Journal) and `useRockyChatMode(id)`. `useRockyConversation` puts live cards into the proposals cache and refreshes Planning and Journal after a turn that logged something. Helpers: `upsertProposal`, `proposalActions`, `cantUndo`, `messageProposals`, `cacheRockyEvent` (the turn's own fold is `applyRockyEvent` in `chat.ts`), `rockyKeys`.
- **Stage 5W screens:** the Rocky tab opens the newest chat (or a new one that is created on first send). AgentChat streams replies with the pebbles, Stop (the send button turns into stop) and resume; each reply shows its cost, and on a fallback the model and "<Provider> didn't answer". Quick replies and placeholders follow the mode. ChatList groups chats into Today, This week and Earlier. ChatOptions shows this chat's cost and the month against the budget. BudgetWarn (dismissable for the month) and BudgetOver (stays) come from `/api/models/usage` and never block. RockyOff shows when `/status` says off. On desktop, `/rocky` is DesktopChat (chat column plus chat) and DesktopHome shows the Rocky panel in place of the week panel (which moves under the page) while Rocky is on. Logic is in `packages/core/src/rocky/chat.ts` and `useRockyConversation` / `useRockyBudget`.
- **Proposal and receipt cards in chats (2026-12-22):** `cards.ts` in core maps a server card to its view and `useRockyCards(chatId)` gives each one its actions; the components in `web/src/screens/rocky/cards/` only render them, on the phone, DesktopChat and the Home panel.
  - Apply, Undo and Apply again; Tweak (pick another day for each task move, previewed, then applied); a stale card (409) offers Check again and Leave it; one that couldn't be applied, or whose request never got an answer, offers Try again and Not now.
  - Tweak shows only on cards that move tasks. A dev-only gallery at `/dev/rocky` shows every state.
- **Chat management (2026-12-22):** the mode sheet (Goals or General, also for a new chat before its first message), "Switch to Goals" under a General reply that asks for it, and a "Now in …" divider (this visit only, not saved). Rename and Move to trash from a long-press in the list or from ChatOptions. `/rocky/trash` has Restore, Delete forever and Empty trash; both deletes ask once. The context bar and "of N" use the server's `context_limit`.
- **Not there yet (stage 4):** the per-chat model list, attachments and photo counts, the compaction summary and the "getting long" note, the debug drawer. Chats keep the name "New chat" until renamed.
- **E2E:** `web/e2e/rocky.e2e.mjs` runs a fake OpenAI-compatible model on loopback (`fake-model.mjs`) and covers Rocky off, send and stream, Stop with the partial reply kept, a log and its Undo, proposal cards (apply, undo, apply again, stale, failed, tweak, dismiss), the mode switch, context, rename, trash and restore, over budget and the desktop pages. No server change: loopback providers may use plain HTTP.
- **Rocky off:** with no usable main model, `GET /status` returns `enabled: false` and every other `/api/rocky/*` route returns 503 `rocky_off`, so the tab can show the Rocky off board. Server shutdown stops running turns first, saving partial replies, so open streams end with `done`.
- **The ChatGPT-style assistant:** general chat plus your goals.
- **System prompt:** tin's approach with a small Erid prompt (who Rocky is, your goals and today), plus the tools.
- **Modes:**
  - v1: Goals, General.
  - Later: Finance, Learning and more. Each is a prompt plus a tool pack (a plugin).
- **Memory:** the current thread, long-term facts (the AI memory screen) and vault search.
- **In the rituals:** helps plan tomorrow, drafts the week review, proposes reschedules. Nothing moves without a tap.
- Summaries go to the vault when the Obsidian module is on.
- **Screens (locked design):** AgentChat, AgentMemory, Persona, the chat panel on DesktopHome, the pebble thinking indicator.

## Private Rocky
- Lives inside the private space only.
- **Prompt:**
  - The system prompt is sent **exactly as written** from your file; empty means none, and Erid adds nothing.
  - Mode files are appended after it (tin's modes move over).
  - Image rules go before the persona, so the persona stays last.
- **Models:** cloud models from the catalogue.
- **Image generation:** with approval (see 10 · Image generation).
- **Data:** chats and images stay in the encrypted private store. Never in the vault, never in main Rocky's memory.
- **Screens:** private chat. Not designed yet.

## Main Rocky · approved build plan (2026-12-19)
- **0, 1A, 1B:** provider checks, typed Planning and Journal interfaces and the engine are complete. The owner approved [all 18 boards](../../design/proposed/step5-rocky/README.md).
- **2:** complete locally. `/api/rocky` streams SSE from `POST /chats/{id}/messages`, resumes with `GET /chats/{id}/live?after=…` and cancels with `POST /chats/{id}/stop`.
- **3 (complete):** tool packs, Goals mode, proposals and receipts. General gets memory, attachments, today, progress and journal summaries. Goals adds detailed reads, immediate logs with Undo (done, skip, roadmap ticks, mood), and proposals for days, rescheduling, weeks, goals, roadmaps, phases, months and journal drafts. Recheck edited proposals. Retain manual placement when off.
- **4:** memory with receipts for explicit facts and clear preferences; patterns off. Attachments and backup, model per chat, compaction, trash purge and web debug. Images go to the chat model; also accept txt, md, csv, tsv and json. Main journal text may go to Sarvam or xAI on fallback. Warn at 80% and 100% of budget without blocking.
- **5W, 6, 7:** approved chat screens and fake-provider e2e, ritual and settings integration, then a live cost check, review, deployment and a week of use.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Build order: private space and image generation (step 6) now come before Obsidian (step 7).
- 2026-12-19 · Recorded the approved main Rocky plan and linked the proposed designs for review.
- 2026-12-19 · Approved all 18 additions. Added main chat API, persona storage, model status and client hooks. Tested disconnect, replay and stop with a scripted provider. Screens and tool packs are later stages.
- 2026-12-20 · Review fixes: a stream cut before `done` now throws `IncompleteStream` and `useRockyChat` resumes from the last seq (5 tries with backoff, then an error); events and `/live` carry a boot `epoch`, so a restart reloads the transcript; shutdown stops turns and ends streams as it starts, saving partial replies; server errors are logged without content; a chat trashed mid-send is 404.
- 2026-12-20 · Stage 3: Planning and Journal tool packs (14 reads, 4 logs, 8 proposals), Goals and General modes, the Erid + mode + persona prompt with a per-message brief, proposal cards with pace, apply with tweak and re-preview, recheck, dismiss and undo endpoints, owner-action notes to Rocky, and core hooks. Tested with the owner-style sentences scripted through a fake model.
- 2026-12-20 · Stage 5W: Rocky tab, AgentChat with streaming, Stop and resume, ChatList, budget bars, RockyOff, DesktopChat and the DesktopHome panel; proposal and receipt cards as pure components with a dev gallery; Rocky e2e with a fake provider. Rename, trash, mode switch, context bar and summary wait on the API.
- 2026-12-22 · Saying no to a card in chat closes it (`close_proposal`).
- 2026-12-22 · A reply's cost now includes its hidden tool rounds. Checked live on Sarvam: eight messages with logs, proposals and a goal, ₹0.20 in total.
- 2026-12-22 · Wired the chat screens to the server: live proposal and receipt cards, the mode switch, rename, trash, restore, delete forever and the context bar. Leave it and Not now now work on stale and failed cards. Task lines carry their goal, for its colour.
