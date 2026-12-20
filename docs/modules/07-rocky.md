# 07 · Rocky profiles

**Status:** building (main, stage 2 complete) · **Build step:** 5 (main) and 6 (private) · **Package:** `server/rocky` · **Depends on:** agent, models

## Purpose
Who Rocky is in each context: system prompt, modes, tools and where the data goes. Same engine, same model picker.

## Features · main Rocky
- **Stage 2:** signed-in API for model availability, catalogue summaries, persona, chat creation, list, transcript, send, resume and stop. New chats use Goals and the main profile's model. The default persona is Warm coach. `rocky_persona` stores the selected tone and edited prompt. The current prompt includes the owner-local date and limits Rocky to the conversation until tools are connected.
- **Shared client:** `api.rocky` plus `useRockyStatus`, `useRockyModels`, `useRockyPersona`, `useRockyChats` and `useRockyChat`. Keep the last complete event's `seq` to resume. Disconnecting ends only the subscription. Stop cancels the turn and keeps partial text. A turn's stream ends with `done`; one that ends sooner was cut, and the hook resumes with `after=<last seq>&epoch=<epoch>` (up to 5 tries with backoff, then an error state). Every event carries the server's boot `epoch`: seq restarts at 1 on each boot, so a new epoch (or nothing left to replay) reloads the saved transcript instead of trusting the old cursor.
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
