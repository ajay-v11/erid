# 05 · AI models

**Status:** planned · **Build step:** 4 · **Package:** `server/models` · **Depends on:** core

## Purpose
One place to manage AI providers, API keys, the model catalogue, which model each feature uses, and what it all costs.

## Features
**v1**
- **Providers:** each has a name, a kind, a base URL and an API key.
  - v1 kind: OpenAI-compatible, which covers xAI (Grok), DeepSeek, OpenRouter and other hosts, and Gemini through its OpenAI-compatible endpoint.
- **API keys:**
  - Stored encrypted (core master key) and shown masked.
  - A "test" button checks each key.
  - Never sent back to the browser after saving.
- **Model catalogue:** each entry is a provider plus a model ID, with:
  - a display name and context window
  - max output tokens and default temperature
  - whether it supports tools and vision
  - `request` extras (for example DeepSeek's thinking switch)
  - prices per million input, output and cached tokens
- **Same model, different providers:** separate entries, so you can compare cost and speed.
- **Defaults:** a model for each profile or job (main Rocky, private Rocky, nightly plan, summaries), plus a per-chat override and a fallback model.
- **Usage log on every request:**
  - time, profile and chat
  - provider and model
  - tokens in, out and cached
  - cost (the provider's reported cost, or from the price table; tin's estimator moves over)
  - latency and errors
- **Usage screen:** today, this month and per model, the most expensive chats, and a monthly budget warning at 80%.

**Later**
- Native adapters (Anthropic, Gemini native) behind the same interface.
- Pulling a provider's model list automatically.
- Price table updates from provider pages.

## Screens
Providers and keys, model catalogue, defaults, usage. **Web-only, not designed yet.**

## Data
- `providers` (encrypted key), `models`, `model_defaults`, `usage` (one row per request).

## Interfaces
- `models.Client(profile|modelID)`: a ready client for the agent engine.
- `models.Record(usage)`.

## Open questions
- Which providers to set up first, the default model for main Rocky, and the monthly budget.

## Changelog
- 2026-12-09 · Doc created.
