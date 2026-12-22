# 06 · Agent engine

**Status:** building · **Build step:** 5 (stage 3 done) · **Package:** `server/agent` · **Depends on:** models (and core for migrations)

## Purpose
The chat engine both Rockys run on. Adapted from the owner's `tin` CLI (`/Volumes/tests/gandu/prompt-studio`, Go).

## Build plan
Step 5 plan, approved by the owner 2026-12-19 with all defaults. This module's stages:
- **0.** Live check of Sarvam tool calls: done, all pass (results in [05 · AI models](05-models.md)).
- **1B.** The engine with a fake model: done. No HTTP, OpenAPI or Rocky prompts yet.
- **2.** Main Rocky now uses the engine for streaming chat, replay and stop. HTTP lives in `server/rocky`.
- **3.** Tool packs, proposals and receipts: done (main Rocky's tools live in `server/plans/planstools` and `server/journal/journaltools`).
- **4.** Auto-compaction with the summaries model, trash purge on a timer, attachments in backups.

## Features
**v1**
- Streaming chat to the web, with live tok/s.
- **Tool loop:** up to N rounds per message. A tool registry where each module registers its own tools.
- Context-window accounting (exact count from the server when available, estimated in between), plus a context bar.
- Sessions: list, open, rename, a trash kept 30 days, delete forever. Images that only a deleted chat used are cleaned up.
- Attachments: paste or drop images and files, stored as paths.
- Receipts: tool calls and image jobs are saved with the message.
- Debug: show the exact request sent (tin's `/debug`).
- Temperature per chat, or saved as default.

**Built (engine, 2026-12-19)**
- **Ported from tin:**
  - `chat`: `Message` with sent text vs shown text, hidden tool exchanges, receipts, model, context, speed and cost; `BuildRequest` (system prompt sent exactly as given, or not at all), `Budget`, `mergeRoles`, `ContextUsed`; trimming that never splits a tool exchange; compaction with show and undo; the exchange check (no dangling tool calls).
  - `attach`: image downscale to a JPEG data URI (long side 1568 px by default), type sniffing by content. The macOS `sips` fallback is gone, so HEIC is refused.
  - The turn logic from `ui/tools.go`, `stream.go` and `compact.go`, without the terminal UI.
- **Turns:** run detached from the request; one per chat (`ErrBusy`); `Stop` keeps what arrived.
  - Up to 6 tool rounds per message (configurable). Past the limit, or on a stop, each open call gets an error result, so history stays valid.
  - A stopped or failed reply keeps its partial text. Nothing at all in the first round takes the owner's message back (event `restored`), attachments included.
  - A turn that ends with only receipts or an error saves a visible note the model never sees.
  - A tool exchange a crash left open is closed at the next message.
  - **Fallback per round:** each model call goes through `models.Client.Stream`, so every round tries the main model first and falls back on its own.
- **Context:** tool results older than the last two user turns go as a one-line stub. History cap 12k tokens (configurable). With a summarizer set, older turns are compacted automatically at 70% of the cap; a failure is reported and the turn goes on with trimming.
- **Tools:** `Registry` of `Tool{Def, Kind, Module, Run}`. Kinds:
  - `read`: the result goes to the model, cut at 6,000 bytes.
  - `log`: applied at once through the module's `Applier`, with a receipt and Undo.
  - `propose`: dry run only. It leaves a pending card; the model is told nothing changes until the owner applies it.
  - Only tools offered this turn may run; any other call ends the turn with an error.
- **Proposals:** `pending → applied → undone`, or `stale` (the data changed since the preview), `failed`, `dismissed`, `superseded` (a newer one of the same tool in the chat). Apply with edited ops (Tweak) previews them again first. A module may mark a change can't-undo.
- **Events:** an in-memory log per chat (the current or last turn) with a global sequence number. `Subscribe(chat, afterSeq)` replays what a reconnecting client missed, then streams live. A reader that falls behind is dropped and resubscribes.
- **Attachments:** images (PNG, JPEG, GIF, WebP) and text (txt, md, csv, tsv, json), 20 MB max, files named by random ID. Short text files (under 8 KB) go inline; longer ones as a note for `attachment_read`. A model without vision gets a note instead of the image.
- **Trash:** `Trash`, `Restore`, `Delete`, `PurgeTrash` (older than 30 days), `CleanAttachments` (unsent after 24 h, orphaned, stray files). Callable now; the timer comes later.
- **One SQLite connection:** every save is its own short transaction; nothing is held across a model call or a tool (tested).
- **Debug:** `LastRequest(chat)` gives the last request sent, images shortened.

**Built (stage 3, 2026-12-20)**
- **Brief:** `TurnConfig.Brief` is fresh context for one turn (the time, today's plan). It is appended to the newest owner message in the request only and never saved, so the system prompt and the history before it stay identical from call to call and can be cached.
- **Feedback:** applying, dismissing or undoing a card, and an apply that went stale or failed, flags the proposal. The next message starts with one short note the model sees (`[Since your last reply the owner applied "…" (#12); undid "…"]`); the transcript shows only what the owner typed. Each action is told once.
- **Recheck:** a stale, failed, undone or dismissed proposal can be previewed again with its ops and becomes pending ("Check again", "Try again", "Apply again").
- **Dismiss:** a pending, stale or failed proposal can be set aside ("Leave it", "Not now"). `Withdraw` is the same from inside a turn, without a feedback note.
- **Tweak feedback:** when the owner changed a card before applying it, the note to the model gives the new summary, not only the old title.
- **Tweak preview:** `PreviewOps` dry-runs edited ops without saving; `Apply` with edited ops still previews them again first.
- **Refusals:** modules return `RefusedError` for ops they refuse (bad input, unknown ID, a locked month). Its message is safe to show; any other apply error is recorded as "couldn't apply; nothing changed" and logged.
- **Undo gone stale:** when the items changed since the apply, Undo returns `ErrStale`, turns `CanUndo` off and records why; nothing changes.

**Carried over from tin:** `llm` (now `models/llm`), `chat`, `attach`. **Left behind:** `server` (llama-server management), the terminal UI, clipboard and Finder path handling, `sips`.

## Data
- `agent_chats`: profile, title, mode, per-chat model and temperature, `trashed_at`.
- `agent_messages`: one row per message, ordered by `seq`: text, shown, hidden, partial, error, tool calls and call ID, native blocks, receipts, model, fallback, context, tokens, ms, cost and currency, compaction summary.
- `agent_attachments`: `chat_id`, `message_id` (NULL until sent), kind, mime, name, size, sha256; bytes in `<data>/agent/attachments/<id>` (wired in stage 2).
- `agent_proposals`: tool kind (log or propose), module, kind (the tool), title, ops, preview, fingerprint, undo, can-undo, status, error, and `notify` (the owner acted and the model hasn't been told yet).
- Private chats will live in the private store behind the same `Store` interface, encrypted.

## Interfaces
- `Migrations()`; `NewSQLiteStore(db, dir, now)`; `New(Options{Store, Registry, MaxRounds, HistoryCap, CompactAt, MaxImagePx, InlineText, MaxToolResult})`.
- `Store` interface: chats, messages, attachments with their bytes, proposals. Each method is one short transaction.
- `LLM` interface (`Stream`, `Model`); `*models.Client` satisfies it.
- Chats: `NewChat`, `Trash`, `Restore`, `Delete`, `PurgeTrash`, `CleanAttachments`; settings through `Store().UpdateChat`.
- Attachments: `Attach(chat, name, bytes)`, `ReadAttachment(chat, id)`; `Sniff`, `DataURI`.
- Turns: `Start(ctx, chat, Input{Text, Shown, Attachments}, TurnConfig{LLM, System, Tools, Call, Temperature, MaxTokens, Extra, Summarize, Brief})`, `Stop`, `Running`, `Wait`, `Subscribe(chat, afterSeq)`, `Shutdown`, `LastRequest`.
- Compaction: `Compact(chat, Summarizer)`, `Summary`, `UndoCompact`, `LLMSummarizer(llm, call)`.
- Tools: `NewRegistry`, `Register(Tool)`, `SetApplier(module, Applier)`, `Defs(names)`, `Names()`, `Refused(format, …)`. `Applier{Preview(ops) → Preview{Summary, Detail, Fingerprint, CanUndo}; Apply(ops, fingerprint) → Applied{Undo, CanUndo} or ErrStale; Undo(undo)}`.
- Proposals: `Proposals(chat)`, `Proposal(id)`, `PreviewOps(id, ops)`, `Apply(id, editedOps)`, `Recheck(id)`, `Dismiss(id)`, `Undo(id)` (logs too). `Store.TakeFeedback(chat)` reads and clears the owner-action flags.
- Request building: `BuildRequest`, `Budget`, `HistoryTokens`, `ContextUsed`, `CheckExchanges`, `DebugJSON`.

## Open questions
- Should tin keep working as a CLI against Erid's API, or be retired?

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-19 · Building. Stage 0: live Sarvam and xAI tool-call check passed; fallback is per round. Stage 1B: `server/agent` engine ported from tin (`chat`, `attach`, turn logic) plus store, tool registry with module appliers, proposals and logs with undo, resumable event log, auto-compaction, trash and attachment cleanup. Tests with a fake model. Adds `golang.org/x/image` (image scaling, WebP).
- 2026-12-19 · Connected detached turns and replay to main Rocky's authenticated streaming API.
- 2026-12-20 · Review fixes: tests that a reader too slow for the 256-event buffer is cut (not silently skipped) and resumes from its last seq out of the kept turn log, and that a reply that can't be saved still ends with a done event carrying the error.
- 2026-12-20 · Stage 3: a per-turn brief sent with the newest message only (never saved), a feedback note on the next message after the owner applies, dismisses or undoes a card, recheck for stale, failed, undone and dismissed proposals, a tweak preview that saves nothing, `RefusedError` for safe module messages, and Undo that turns itself off when the items changed. Migration `0002_feedback` adds `notify`.
- 2026-12-22 · Chats can be renamed, trashed, restored and deleted over main Rocky's API. Dismiss works on stale and failed proposals, and the feedback note says what a tweak changed.
