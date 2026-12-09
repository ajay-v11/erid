# 10 · Image generation

**Status:** planned · **Build step:** 6 · **Package:** `server/imagegen` · **Depends on:** models, agent

## Purpose
The `generate_image` tool, adapted from tin. Cloud backend only.

## Features
**v1**
- xAI Grok Imagine backend (base model or 2.0, with the quality setting on 2.0).
- **Approval sheet before anything runs:** prompt, references, canvas, size and cost. "Hold back" is the default, and it puts the prompt back in the input for editing.
- `/gen [prompt]` for models without tool support.
- References: attached images and earlier generated images, as `<image1>`, `<image2>`… in the prompt.
- Moderation blocks are reported clearly. A partial batch keeps the images that passed.
- Cost is logged to the AI models usage log.
- Images are saved into the private store when used from private Rocky.

**Later**
- More cloud backends.

## Changelog
- 2026-12-09 · Doc created; tin's local backend dropped (cloud only).
- 2026-12-09 · Build order: private space and image generation (step 6) now come before Obsidian (step 7).
