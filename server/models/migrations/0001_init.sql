-- AI models: providers and their sealed API keys, the model catalogue,
-- which model each profile uses, the usage log, the monthly budget and the
-- USD→INR rate. Money is INR; USD prices and costs convert at the rate.

CREATE TABLE providers (
	id            INTEGER PRIMARY KEY,
	name          TEXT    NOT NULL UNIQUE,
	kind          TEXT    NOT NULL DEFAULT 'openai' CHECK (kind IN ('openai', 'sarvam', 'anthropic')),
	base_url      TEXT    NOT NULL,
	api_key       BLOB,            -- sealed with the master key (core.Box)
	key_hint      TEXT    NOT NULL DEFAULT '',
	created_at    INTEGER NOT NULL,
	updated_at    INTEGER NOT NULL,
	tested_at     INTEGER,
	test_ok       INTEGER,
	test_error    TEXT
) STRICT;

CREATE TABLE models (
	id                INTEGER PRIMARY KEY,
	provider_id       INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
	model             TEXT    NOT NULL,  -- the provider's model ID, sent in requests
	name              TEXT    NOT NULL,
	context_window    INTEGER NOT NULL DEFAULT 0,
	max_output_tokens INTEGER NOT NULL DEFAULT 0,
	temperature       REAL,
	tools             INTEGER NOT NULL DEFAULT 1,
	vision            INTEGER NOT NULL DEFAULT 0,
	request           TEXT    NOT NULL DEFAULT '{}', -- JSON object merged into every request
	price_currency    TEXT    NOT NULL DEFAULT 'USD' CHECK (price_currency IN ('USD', 'INR')),
	price_input       REAL,   -- per million tokens, in price_currency
	price_output      REAL,
	price_cached      REAL,
	created_at        INTEGER NOT NULL,
	updated_at        INTEGER NOT NULL,
	UNIQUE (provider_id, model)
) STRICT;

CREATE TABLE model_defaults (
	profile     TEXT    PRIMARY KEY CHECK (profile IN ('main', 'private', 'nightly_plan', 'summaries')),
	model_id    INTEGER REFERENCES models(id) ON DELETE RESTRICT,
	fallback_id INTEGER REFERENCES models(id) ON DELETE RESTRICT,
	updated_at  INTEGER NOT NULL
) STRICT;

-- One row per request. Provider and model are copied as text so the log
-- survives a deleted catalogue entry.
CREATE TABLE usage (
	id            INTEGER PRIMARY KEY,
	at            INTEGER NOT NULL,  -- unix ms
	profile       TEXT    NOT NULL,
	chat_id       TEXT,
	provider      TEXT    NOT NULL,
	model_id      INTEGER,
	model         TEXT    NOT NULL,
	tokens_in     INTEGER NOT NULL DEFAULT 0,
	tokens_out    INTEGER NOT NULL DEFAULT 0,
	tokens_cached INTEGER NOT NULL DEFAULT 0,
	cost_inr      REAL,              -- rupees; NULL when a USD cost had no rate to convert at
	cost_amount   REAL    NOT NULL DEFAULT 0, -- the cost as billed, in cost_currency
	cost_currency TEXT    NOT NULL DEFAULT 'INR' CHECK (cost_currency IN ('USD', 'INR')),
	cost_source   TEXT    NOT NULL CHECK (cost_source IN ('provider', 'prices', 'none')),
	latency_ms    INTEGER NOT NULL DEFAULT 0,
	error         TEXT
) STRICT;
CREATE INDEX usage_at ON usage(at);
CREATE INDEX usage_chat ON usage(chat_id, at) WHERE chat_id IS NOT NULL;

-- One row: the monthly budget and the USD→INR rate, both set by the owner.
CREATE TABLE model_money (
	id          INTEGER PRIMARY KEY CHECK (id = 1),
	monthly_inr REAL,
	usd_inr     REAL CHECK (usd_inr IS NULL OR usd_inr > 0),
	updated_at  INTEGER NOT NULL
) STRICT;
