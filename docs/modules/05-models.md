# 05 · AI models

**Status:** building · **Build step:** 4 · **Package:** `server/models` · **Depends on:** core

## Purpose
One place to manage AI providers, API keys, the model catalogue, which model each feature uses, and what it all costs.

## Features
**v1**
- **Providers:** each has a name, a kind, a base URL and an API key.
  - Kinds: `openai` (OpenAI-compatible: xAI Grok, DeepSeek, OpenRouter, Gemini's OpenAI endpoint), `sarvam` (the same, plus Sarvam's `api-subscription-key` header), `anthropic` (Claude's native Messages API).
- **API keys:**
  - Stored encrypted (core master key) and shown masked.
  - A "test" button checks each key.
  - Never sent back to the browser after saving.
- **Model catalogue:** each entry is a provider plus a model ID, with:
  - a display name and context window
  - max output tokens and default temperature
  - whether it supports tools and vision
  - `request` extras (for example DeepSeek's thinking switch)
  - prices per million input, output and cached tokens, in the currency the provider bills (USD or INR)
- **Same model, different providers:** separate entries, so you can compare cost and speed.
- **Defaults:** a model for each profile or job (main Rocky, private Rocky, nightly plan, summaries), plus a per-chat override and a fallback model.
- **Usage log on every request:**
  - time, profile and chat
  - provider and model
  - tokens in, out and cached
  - cost in rupees, plus the amount and currency as billed (the provider's reported cost, or from the price table; tin's estimator moves over)
  - latency and errors
- **Usage screen:** today, this month and per model, the most expensive chats, and a monthly budget warning at 80%.
- **Money is INR.** Budget, summaries and costs are in rupees. USD prices and provider-reported USD costs convert at an owner-set USD→INR rate when each request is logged.

**Built (backend, 2026-12-19)**
- `server/models`, optional: on only when `ERID_MASTER_KEY_FILE` holds a key; otherwise the server logs a warning and runs without it (`/api/models/*` is 404).
- Keys sealed with `core.Box` (AES-256-GCM, purpose-bound), shown as `••••` plus the last 4 characters (nothing for keys under 16). Never in a response, log, test fixture or stored error; provider errors are scrubbed of the key.
- Base URLs must be HTTPS (plain HTTP only for loopback). The client never follows redirects.
- Connection test: without a model, `GET /models` (free); with a catalogue model, a tiny chat request (logged as profile `test`). OpenRouter lists models without checking the key, so test it with a model. The result is saved on the provider; a new URL or key clears it.
- Client: catalogue temperature, max output tokens and `request` extras fill whatever the request leaves unset; tools are dropped for a model marked without tools. Fallback only when the first model fails before streaming anything. Reasoning deltas (`reasoning_content`, `reasoning`) are passed through.
- Cost: the provider's reported cost (xAI `cost_in_usd_ticks`, OpenRouter `cost`; always USD), else the catalogue prices in the model's currency (cached tokens at the cached price, or the input price when unset), else 0 marked `none`. Each usage row keeps the amount and currency as billed and the rupee cost at the rate of that moment; a USD cost logged with no rate set stays unconverted (`cost_inr` NULL) and is counted as `unconverted` in the summary.
- Usage summary by the owner's calendar: today, this month, per model, top 10 chats. Budget: `warn` at 80%, `over` at 100%. Private Rocky's usage rows never store a chat ID.
- Nothing is hardcoded: no default providers, models, prices, budget or exchange rate. `deploy/seed-models.sh` sets them as data.

**Built (2026-12-19, INR and more providers)**
- Money in INR: `price_currency` per catalogue model, the USD→INR rate (`PUT /api/models/usd-inr`, `erid models set-rate`), budget in rupees.
- **Sarvam** (`sarvam` kind): OpenAI-compatible at `https://api.sarvam.ai/v2` (`POST /chat/completions`, `GET /models`); sends the key as both `Authorization: Bearer` and `api-subscription-key` (its docs list both). Streams, takes tools and `stream_options.include_usage` (usage in the last chunk; `prompt_tokens_details.cached_tokens` on cache hits). `reasoning_effort: "none"` turns thinking off for `deepseekv4.1-flash-1214`. Cost is estimated from the catalogue's rupee prices, as tin did.
- **Claude** (`anthropic` kind): a small native Messages API adapter (`server/models/llm/anthropic.go`) behind the same `llm.Backend` interface, not Anthropic's OpenAI-compatible layer, so streaming, tool calls, usage and thinking signatures all work. System messages become the top-level system prompt; tool results go back as `tool_result` blocks; `temperature` is never sent (current Claude models reject sampling parameters); `max_tokens` defaults to 16000. Each turn's native content comes back on `Done` (`Event.Blocks`) to keep on the assistant message, so thinking blocks go back unchanged. A refusal is an error, so the fallback can take over before any output. API version `2026-10-21`.
- Admin CLI `erid models ...` for setup without screens; keys from stdin only, never printed.
- `deploy/seed-models.sh <host>` or `--dev` (`make dev-models`): providers with keys from the Mac's env, catalogue, defaults, ₹500 budget, initial rate ₹92/USD. Reruns update.
- Live check: `ERID_LIVE=1 go test -run TestLive -v ./models/llm` sends a tiny streaming tool-call round trip to each provider with a key in the env.

**Live check for the agent (stage 0 of step 5, 2026-12-19)**
`ERID_LIVE=1 go test -run 'TestLiveAgent|TestLiveCrossProvider' -v ./models/llm`. Sarvam runs with `reasoning_effort: "none"` on every request, tools included.

| Feature | Sarvam `deepseekv4.1-flash-1214` | xAI `grok-4.20-0309-non-reasoning` |
|---|---|---|
| Two tool rounds, results fed back (second call needs the first result) | pass | pass |
| Two tool calls in one turn, both results accepted | pass | pass |
| Thinking off (`reasoning_effort: "none"`) with tools | pass | n/a |
| Streamed argument fragments assembled into valid JSON | pass (13 fragments for 2 calls) | pass (one fragment per call) |
| Tool call IDs present and unique | pass (`call-<uuid>`) | pass (`call-<uuid>-0`, `-1`) |
| `cached_tokens` on a repeated ~7.5k prompt start | pass (7424 of 7479 on the 2nd try) | pass (7552 of 7575) |
| Image input (64 px PNG data URI) | pass ("Red") | pass ("Red") |
| Round 1 on Sarvam, round 2 on xAI with Sarvam's tool IDs | pass | pass |

No client bugs found. **Fallback is per round:** the agent calls `Stream` once per model call, so each round of a turn falls back on its own if its model fails before sending anything; a round that fails after output keeps the partial text and ends the turn. Mixed history (Sarvam tool IDs sent to xAI) works.

**Later**
- Screens (web-only), once designed.
- DeepSeek's off-peak discount (tin had it as a hardcoded table); time-of-day prices if it matters.
- A Gemini native adapter, if its OpenAI endpoint falls short.
- Claude Haiku 5.5's higher price for prompts over 100k tokens, and xAI's for prompts over 200k (xAI reports its exact cost anyway).
- Pulling a provider's model list automatically.
- Price table updates from provider pages.

## Build plan (step 4, backend first)
Screens wait for their designs; the backend ships first.
1. **Master key (core):** `core.Box`, AES-256-GCM with a key file at `ERID_MASTER_KEY_FILE` (default `/etc/erid/master.key`, root:erid 0640). `erid master-key init` writes a new one. No key file → the models module is off; the rest of the app runs.
2. **Ported client (`server/models/llm`):** tin's `llm` package: OpenAI-compatible streaming, tool calls, `request` extras, usage parsing (cached tokens, xAI cost ticks, OpenRouter `cost`). Adds reasoning deltas, no redirects, key scrubbed from errors. Tin's hardcoded DeepSeek/Sarvam price tables are replaced by the catalogue's prices.
3. **Store (`server/models`):** tables `providers`, `models`, `model_defaults`, `usage`, `model_money`. Provider keys sealed with the master key, only a masked hint leaves the server.
4. **Interface:** `Client(ctx, profile)` and `ClientFor(ctx, modelID, profile)` return a ready client with fallback; every request is recorded in `usage`. `Record(ctx, Usage)` for other callers. `Summary(ctx)` for today, month, per model, top chats and the budget flag.
5. **API:** web-only management endpoints under `/api/models/` (providers + test, catalogue, defaults, usage, budget), in `api/openapi.yaml`, regenerated with `make gen` and `pnpm gen`.
6. **Tests:** encryption round trip, key never in a response or log, client against a fake OpenAI-compatible server (stream, tools, usage, error → fallback), cost maths, summaries, budget flag.
7. **Screens:** after their designs are approved.

## Screens
Providers and keys, model catalogue, defaults, usage. **Web-only, not designed yet.**

## Data
- `providers` (kind, sealed key, masked hint, last test), `models` (prices with `price_currency`), `model_defaults` (profile → model and fallback), `usage` (one row per request: `cost_inr`, plus `cost_amount` and `cost_currency` as billed; provider and model copied as text so deleting an entry keeps the log), `model_money` (one row: `monthly_inr` budget and `usd_inr` rate).
- Setup on 2026-12-19 (by the seed, all editable):

| Provider | Kind | Base URL | Models (price per million: in / cached / out) |
|---|---|---|---|
| sarvam | sarvam | https://api.sarvam.ai/v2 | `deepseekv4.1-flash-1214` ₹14 / ₹0.25 / ₹55 before GST (tin), thinking off |
| deepseek | openai | https://api.deepseek.com | `deepseek-v4-flash` $0.30 / $0.006 / $1.20 peak (tin, DeepSeek pricing page), thinking off |
| xai | openai | https://api.x.ai/v1 | `grok-4.3`, `grok-4.20-0309-non-reasoning` $1.25 / $0.20 / $2.50 under 200k (docs.x.ai) |
| anthropic | anthropic | https://api.anthropic.com/v1 | `claude-opus-5-5` $4 / $0.20 / $20, `claude-sonnet-5-5` $2 / $0.10 / $10, `claude-haiku-5-5` $0.10 / $0.01 / $0.50 (platform.claude.com pricing) |

- Defaults: main, nightly_plan and summaries → Sarvam flash; fallback DeepSeek flash if a DeepSeek key is set, otherwise xAI Grok 4.20 (fast). Live now: fallback Grok 4.20 (no DeepSeek account). Private Rocky: not set (owner's choice). Budget ₹500, warning at 80%. USD→INR ₹92.
- Deletes are refused (409 `in_use`) while a provider has models or a model is a profile's model or fallback.

## Interfaces
- `Client(ctx, profile)`: the profile's model with its fallback; `ErrNoModel` if unset. `ClientFor(ctx, modelID, profile)`: a per-chat model with the profile's fallback.
- `(*Client).Stream(ctx, llm.Request, Call{ChatID})` → `<-chan Event` (text, reasoning, tool calls, usage, error; which model, and whether the fallback took over). Every request is logged. `(*Client).Model()` gives context window, tools and vision.
- `Record(ctx, Usage)` for callers outside the client (image generation later). `Cost(model, usage)` → amount, currency, source. `Summary(ctx)`, `Money(ctx)`, `SetBudget(ctx, inr)`, `SetUSDINR(ctx, rate)`.
- `server/models/llm`: `Backend` (`Stream`, `Models`, `Scrub`) and `NewBackend(kind, baseURL, key)`; the ported OpenAI-compatible `Client` and the native `Anthropic` adapter (types `Request`, `Message` with `Blocks`, `Tool`, `ToolCall`, `Usage`, `Event` with `Blocks`).
- HTTP (web-only, signed in): `GET/POST /api/models/providers`, `PATCH/DELETE /api/models/providers/{id}`, `POST /api/models/providers/{id}/test`, `GET/POST /api/models/catalogue`, `PATCH/DELETE /api/models/catalogue/{id}`, `GET /api/models/defaults`, `PUT /api/models/defaults/{profile}`, `GET /api/models/usage`, `PUT /api/models/budget` (`monthly_inr`), `PUT /api/models/usd-inr`.
- CLI on the server: `erid models providers | add-provider <name> <kind> <base-url> | set-key <provider> | test <provider> [<model>] | catalogue | add-model <provider> <model> [flags] | defaults | set-default | set-fallback <profile> <provider> <model> | set-budget <rupees|none> | set-rate <usd-inr> | usage`.

## Open questions
- ~~Which providers first, default model, budget~~ → Sarvam, DeepSeek, xAI, Claude; main Rocky on Sarvam flash with DeepSeek flash as fallback; ₹500 a month (2026-12-19).
- ~~USD or INR~~ → INR, with an owner-set USD→INR rate (2026-12-19).
- Private Rocky's model: not set yet.
- Should the API-key screens ask for the passkey again (ARCHITECTURE §2)? Auth has no step-up check yet.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-19 · Money in INR (catalogue price currency, USD→INR rate, rupee budget and usage); Sarvam and native Claude providers; `erid models` CLI; `deploy/seed-models.sh`; live check (xAI passed).
- 2026-12-19 · Building. Backend built: master key (`core.Box`), `server/models` with tables, ported tin `llm` client (`server/models/llm`), connection test, `Client`/`ClientFor` with fallback and usage logging, cost from provider or price table, usage summary and 80% budget flag, `/api/models/*` endpoints, tests. Screens wait for designs.
- 2026-12-19 · Live agent check (`TestLiveAgent`, `TestLiveCrossProvider`): Sarvam and xAI pass tool rounds, parallel calls, thinking off, fragments, IDs, caching and images; fallback is per round.
- 2026-12-19 · `erid models remove-provider`; the seed falls back to Grok 4.20 (fast) when there is no DeepSeek key. Sarvam live as the default.
