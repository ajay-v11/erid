# 07 · Rocky profiles

**Status:** building (main, stages 2 and 5W complete) · **Build step:** 5 (main) and 6 (private) · **Package:** `server/rocky` · **Depends on:** agent, models

## Purpose
Who Rocky is in each context: system prompt, modes, tools and where the data goes. Same engine, same model picker.

## Features · main Rocky
- **Stage 2:** signed-in API for model availability, catalogue summaries, persona, chat creation, list, transcript, send, resume and stop. New chats use Goals and the main profile's model. The default persona is Warm coach. `rocky_persona` stores the selected tone and edited prompt. The current prompt includes the owner-local date and limits Rocky to the conversation until tools are connected.
- **Shared client:** `api.rocky` plus `useRockyStatus`, `useRockyModels`, `useRockyPersona`, `useRockyChats` and `useRockyChat`. Keep the last complete event's `seq` to resume. Disconnecting ends only the subscription. Stop cancels the turn and keeps partial text. A turn's stream ends with `done`; one that ends sooner was cut, and the hook resumes with `after=<last seq>&epoch=<epoch>` (up to 5 tries with backoff, then an error state). Every event carries the server's boot `epoch`: seq restarts at 1 on each boot, so a new epoch (or nothing left to replay) reloads the saved transcript instead of trusting the old cursor.
- **Stage 5W screens:** the Rocky tab opens the newest chat (or a new one that is created on first send). AgentChat streams replies with the pebbles, Stop (the send button turns into stop) and resume; each reply shows its cost, and on a fallback the model and "<Provider> didn't answer". Quick replies and placeholders follow the mode. ChatList groups chats into Today, This week and Earlier. ChatOptions shows this chat's cost and the month against the budget. BudgetWarn (dismissable for the month) and BudgetOver (stays) come from `/api/models/usage` and never block. RockyOff shows when `/status` says off. On desktop, `/rocky` is DesktopChat (chat column plus chat) and DesktopHome shows the Rocky panel in place of the week panel (which moves under the page) while Rocky is on. Logic is in `packages/core/src/rocky/chat.ts` and `useRockyConversation` / `useRockyBudget`.
- **Proposal and receipt cards:** pure components in `web/src/screens/rocky/cards/`, driven by the view model in `cardView.ts` (every state: pending, tweaking, checking, applying, applied, can't undo, undone, dismissed, superseded, stale, failed). Not wired to the server until stage 3's proposal hooks land. A dev-only gallery at `/dev/rocky` (not in production builds) shows them with board fixtures.
- **Waiting on the API (controls hidden behind `rockyCaps` TODOs):** rename, trash, restore, delete forever and the trash list; setting a chat's mode; message and photo counts per chat; the model's context window (context bar and "getting long" note); the compaction summary in the transcript; the per-chat model list (stage 4); attachments (stage 4).
- **E2E:** `web/e2e/rocky.e2e.mjs` runs a fake OpenAI-compatible model on loopback (`fake-model.mjs`) and covers Rocky off, send and stream, Stop with the partial reply kept, the chat list, over budget and the desktop pages. No server change: loopback providers may use plain HTTP.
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
- **3:** tool packs, Goals mode, proposals and receipts. General gets memory, attachments, today, progress and journal summaries. Goals adds detailed reads, immediate logs with Undo (done, skip, roadmap ticks, mood), and proposals for days, rescheduling, weeks, goals, roadmaps, phases, months and journal drafts. Recheck edited proposals. Retain manual placement when off.
- **4:** memory with receipts for explicit facts and clear preferences; patterns off. Attachments and backup, model per chat, compaction, trash purge and web debug. Images go to the chat model; also accept txt, md, csv, tsv and json. Main journal text may go to Sarvam or xAI on fallback. Warn at 80% and 100% of budget without blocking.
- **5W, 6, 7:** approved chat screens and fake-provider e2e, ritual and settings integration, then a live cost check, review, deployment and a week of use.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Build order: private space and image generation (step 6) now come before Obsidian (step 7).
- 2026-12-19 · Recorded the approved main Rocky plan and linked the proposed designs for review.
- 2026-12-19 · Approved all 18 additions. Added main chat API, persona storage, model status and client hooks. Tested disconnect, replay and stop with a scripted provider. Screens and tool packs are later stages.
- 2026-12-20 · Review fixes: a stream cut before `done` now throws `IncompleteStream` and `useRockyChat` resumes from the last seq (5 tries with backoff, then an error); events and `/live` carry a boot `epoch`, so a restart reloads the transcript; shutdown stops turns and ends streams as it starts, saving partial replies; server errors are logged without content; a chat trashed mid-send is 404.
- 2026-12-20 · Stage 5W: Rocky tab, AgentChat with streaming, Stop and resume, ChatList, budget bars, RockyOff, DesktopChat and the DesktopHome panel; proposal and receipt cards as pure components with a dev gallery; Rocky e2e with a fake provider. Rename, trash, mode switch, context bar and summary wait on the API.
