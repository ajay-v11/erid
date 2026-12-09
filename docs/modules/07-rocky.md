# 07 · Rocky profiles

**Status:** planned · **Build step:** 5 (main) and 6 (private) · **Package:** `server/rocky` · **Depends on:** agent

## Purpose
Who Rocky is in each context: system prompt, modes, tools and where the data goes. Same engine, same model picker.

## Main Rocky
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

## Open questions
- Main Rocky's v1 tool list, in its final form.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Build order: private space and image generation (step 6) now come before Obsidian (step 7).
