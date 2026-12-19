package models

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/ajay-v11/erid/server/models/llm"
)

// Client is a ready chat client for one profile: the chosen model first,
// then the fallback if the first fails before it answers. Every request is
// written to the usage log.
type Client struct {
	s       *Service
	profile string
	chain   []target
}

type target struct {
	model Model
	llm   llm.Backend
}

// Call describes one request for the usage log.
type Call struct {
	ChatID string // dropped for the private profile
}

// Event is an llm.Event plus which catalogue model produced it.
type Event struct {
	llm.Event
	Model    Model
	Fallback bool // true once the fallback model took over
}

// Client returns a client for profile's default model and its fallback.
// It returns ErrNoModel if the profile has no model set.
func (s *Service) Client(ctx context.Context, profile string) (*Client, error) {
	d, err := s.Default(ctx, profile)
	if err != nil {
		return nil, err
	}
	if d.ModelID == nil {
		return nil, ErrNoModel
	}
	return s.ClientFor(ctx, *d.ModelID, profile)
}

// ClientFor returns a client for a specific model (a per-chat override),
// with profile's fallback behind it when that is a different model.
func (s *Service) ClientFor(ctx context.Context, modelID int64, profile string) (*Client, error) {
	d, err := s.Default(ctx, profile)
	if err != nil {
		return nil, err
	}
	c := &Client{s: s, profile: profile}
	ids := []int64{modelID}
	if d.FallbackID != nil && *d.FallbackID != modelID {
		ids = append(ids, *d.FallbackID)
	}
	for _, id := range ids {
		m, err := s.Model(ctx, id)
		if err != nil {
			return nil, err
		}
		p, err := s.Provider(ctx, m.ProviderID)
		if err != nil {
			return nil, err
		}
		key, err := s.providerKey(ctx, m.ProviderID)
		if err != nil {
			return nil, err
		}
		c.chain = append(c.chain, target{model: m, llm: llm.NewBackend(p.Kind, p.BaseURL, key)})
	}
	return c, nil
}

// Model is the primary model: its context window, tool and vision support.
func (c *Client) Model() Model { return c.chain[0].model }

// Stream sends req to the primary model, filling in the model ID and the
// catalogue's temperature, max output tokens and request extras where req
// leaves them unset. If the primary fails before sending anything, the
// fallback gets the same request. Tools are dropped for a model that
// doesn't support them. The channel closes after a Done or Err event.
func (c *Client) Stream(ctx context.Context, req llm.Request, call Call) <-chan Event {
	out := make(chan Event, 64)
	send := func(e Event) bool {
		select {
		case out <- e:
			return true
		case <-ctx.Done():
			return false
		}
	}
	go func() {
		defer close(out)
		for i, t := range c.chain {
			last := i == len(c.chain)-1
			start := c.s.now()
			var usage *llm.Usage
			var failure error
			started := false
			for ev := range t.llm.Stream(ctx, prepare(req, t.model)) {
				if ev.Usage != nil {
					usage = ev.Usage
				}
				if ev.Err != nil {
					failure = ev.Err
					if !started && !last && ctx.Err() == nil {
						break // try the fallback
					}
				}
				if ev.Delta != "" || ev.Reasoning != "" || len(ev.ToolCalls) > 0 {
					started = true
				}
				if !send(Event{Event: ev, Model: t.model, Fallback: i > 0}) {
					break
				}
			}
			if failure == nil && ctx.Err() != nil {
				failure = ctx.Err()
			}
			c.record(ctx, t.model, call, usage, c.s.now().Sub(start), failure)
			if failure == nil || started || last || ctx.Err() != nil {
				return
			}
			c.s.log.Warn("models: falling back", "profile", c.profile, "from", t.model.ID, "to", c.chain[i+1].model.ID)
		}
	}()
	return out
}

func prepare(req llm.Request, m Model) llm.Request {
	req.Model = m.Model
	if req.Temperature == nil && m.Temperature != nil {
		t := *m.Temperature
		req.Temperature = &t
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = m.MaxOutputTokens
	}
	if !m.Tools {
		req.Tools = nil
	}
	if len(m.Request) > 0 {
		extra := maps.Clone(m.Request)
		maps.Copy(extra, req.Extra)
		req.Extra = extra
	}
	return req
}

func (c *Client) record(ctx context.Context, m Model, call Call, u *llm.Usage, latency time.Duration, failure error) {
	rec := Usage{
		At: c.s.now(), Profile: c.profile, ChatID: call.ChatID,
		Provider: m.ProviderName, ModelID: m.ID, Model: m.Model, Latency: latency,
	}
	if u != nil {
		rec.TokensIn, rec.TokensOut, rec.TokensCached = u.PromptTokens, u.CompletionTokens, u.CachedTokens()
		rec.CostAmount, rec.CostCurrency, rec.CostSource = Cost(m, *u)
	}
	if failure != nil {
		rec.Error = failure.Error()
		if errors.Is(failure, context.Canceled) {
			rec.Error = "cancelled"
		}
	}
	if err := c.s.Record(context.WithoutCancel(ctx), rec); err != nil {
		c.s.log.Error("models: recording usage failed", "err", err)
	}
}

// Cost is what one request cost, in the currency it was billed in: the
// provider's reported cost when it gives one (always USD), otherwise the
// catalogue prices in the model's price currency (cached tokens at the
// cached price, or the input price when none is set). Without prices it is
// 0 with source "none". Record converts it to rupees.
func Cost(m Model, u llm.Usage) (amount float64, currency, source string) {
	if c, ok := u.ReportedCostUSD(); ok {
		return c, CurrencyUSD, "provider"
	}
	currency = m.PriceCurrency
	if currency == "" {
		currency = CurrencyUSD
	}
	if m.PriceInput == nil || m.PriceOutput == nil {
		return 0, currency, "none"
	}
	cached := u.CachedTokens()
	cachedPrice := *m.PriceInput
	if m.PriceCached != nil {
		cachedPrice = *m.PriceCached
	}
	in := max(u.PromptTokens-cached, 0)
	return (float64(in)**m.PriceInput + float64(cached)*cachedPrice + float64(u.CompletionTokens)**m.PriceOutput) / 1e6, currency, "prices"
}
