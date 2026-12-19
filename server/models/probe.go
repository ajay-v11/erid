package models

import (
	"context"
	"errors"
	"time"

	"github.com/ajay-v11/erid/server/models/llm"
)

// TestResult is the outcome of a provider connection test.
type TestResult struct {
	OK          bool
	Error       string
	At          time.Time
	LatencyMS   int64
	ModelsFound int // from GET /models; 0 when a chat request was used
}

// TestProvider checks a provider's address and key. Without a model it
// lists the provider's models (GET /models), which is free. With modelID (a
// catalogue entry of this provider) it sends a tiny chat request instead,
// which proves the key can actually chat but costs a few tokens; it is
// logged under the "test" profile. Some hosts (OpenRouter) list models
// without checking the key, so test those with a model.
//
// A failed check is a result, not an error. The result is saved on the
// provider.
func (s *Service) TestProvider(ctx context.Context, id, modelID int64) (TestResult, error) {
	p, err := s.Provider(ctx, id)
	if err != nil {
		return TestResult{}, err
	}
	var m Model
	if modelID != 0 {
		if m, err = s.Model(ctx, modelID); errors.Is(err, ErrNotFound) || (err == nil && m.ProviderID != id) {
			return TestResult{}, invalid("model_id is not a model of this provider")
		} else if err != nil {
			return TestResult{}, err
		}
	}
	key, err := s.providerKey(ctx, id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		// An undecryptable key is a failed test, not a server error.
		return s.saveTest(ctx, id, TestResult{Error: err.Error(), At: s.now()})
	}
	client := llm.NewBackend(p.Kind, p.BaseURL, key)
	start := s.now()
	res := TestResult{}
	if modelID == 0 {
		var ids []string
		ids, err = client.Models(ctx)
		res.ModelsFound = len(ids)
	} else {
		err = s.chatProbe(ctx, client, m)
	}
	res.At = s.now()
	res.LatencyMS = res.At.Sub(start).Milliseconds()
	res.OK = err == nil
	if err != nil {
		res.Error = cut(client.Scrub(err.Error()), 300)
	}
	return s.saveTest(ctx, id, res)
}

func (s *Service) chatProbe(ctx context.Context, client llm.Backend, m Model) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req := prepare(llm.Request{
		Messages:  []llm.Message{{Role: "user", Content: "Reply with OK."}},
		MaxTokens: 16,
	}, m)
	start := s.now()
	var usage *llm.Usage
	var failure error
	for ev := range client.Stream(ctx, req) {
		if ev.Usage != nil {
			usage = ev.Usage
		}
		if ev.Err != nil {
			failure = ev.Err
		}
	}
	rec := Usage{Profile: "test", Provider: m.ProviderName, ModelID: m.ID, Model: m.Model, Latency: s.now().Sub(start)}
	if usage != nil {
		rec.TokensIn, rec.TokensOut, rec.TokensCached = usage.PromptTokens, usage.CompletionTokens, usage.CachedTokens()
		rec.CostAmount, rec.CostCurrency, rec.CostSource = Cost(m, *usage)
	}
	if failure != nil {
		rec.Error = failure.Error()
	}
	if err := s.Record(context.WithoutCancel(ctx), rec); err != nil {
		s.log.Error("models: recording usage failed", "err", err)
	}
	return failure
}

func (s *Service) saveTest(ctx context.Context, id int64, r TestResult) (TestResult, error) {
	var errText any
	if r.Error != "" {
		errText = r.Error
	}
	_, err := s.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE providers SET tested_at = ?, test_ok = ?, test_error = ? WHERE id = ?`, r.At.Unix(), r.OK, errText, id)
	return r, err
}
