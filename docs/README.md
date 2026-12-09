# Erid docs

| Doc | What it's for |
|---|---|
| [`../PRODUCT.md`](../PRODUCT.md) | What Erid is and why: feeling, principles, time model, daily loop |
| [`../ARCHITECTURE.md`](../ARCHITECTURE.md) | How it's built: shape, modules, clients, security, hosting, build order |
| [`modules/`](modules/) | One file per module: features (v1 / later), screens, data, tools for Rocky, open questions, changelog |
| [`../AGENTS.md`](../AGENTS.md) | Rules for AI coding agents (`CLAUDE.md` imports it) |
| [`../prototype/README.md`](../prototype/README.md) | The frozen living-sky prototype and what to port from it |
| [`../design/locked/v1-2026-12-09/`](../design/locked/v1-2026-12-09/) | Locked designs: `index.html` gallery, PNGs, `DESIGN-LOCK.md`, `DESIGN-SPEC-v4.md` |

## Modules, in build order
1. [Core](modules/01-core.md) + [Auth](modules/02-auth.md)
2. [Journal](modules/03-journal.md)
3. [Planning](modules/04-plans.md)
4. [AI models](modules/05-models.md)
5. [Agent engine](modules/06-agent.md) + [Rocky (main)](modules/07-rocky.md)
6. [Private space](modules/09-private.md) + private Rocky + [Image generation](modules/10-imagegen.md)
7. [Obsidian vault](modules/08-vault.md)
8. [Memories](modules/11-memories.md) + [Notifications](modules/12-notify.md)
- [Android app + widgets](modules/13-android.md): any time after step 3

## How to keep these docs
- Each module file keeps the same headings. Update **Status** (planned → designing → building → done) and add a **Changelog** line whenever something changes.
- A decision that affects more than one module goes in `ARCHITECTURE.md`. A decision inside one module goes in that module's file.
- The design-phase working files (`design/DESIGN-SPEC*.md`, `design/v4/BRIEF.md`, `design/MEMORIES-FIXTURES.md`, `design/canvas/README.md`) are history. The locked folder is the reference.
