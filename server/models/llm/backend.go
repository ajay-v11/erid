package llm

import (
	"context"
	"net/http"
)

// Provider kinds, as stored on a provider.
const (
	KindOpenAI    = "openai"    // OpenAI-compatible chat completions
	KindSarvam    = "sarvam"    // OpenAI-compatible, plus Sarvam's api-subscription-key header
	KindAnthropic = "anthropic" // Claude's native Messages API
)

// Kinds lists every provider kind.
var Kinds = []string{KindOpenAI, KindSarvam, KindAnthropic}

// Backend is one provider's chat API.
type Backend interface {
	// Stream sends req and delivers events until a Done or Err event, then
	// closes the channel. Cancel ctx to abort.
	Stream(ctx context.Context, req Request) <-chan Event
	// Models lists the provider's model IDs; it doubles as a key check.
	Models(ctx context.Context) ([]string, error)
	// Scrub removes the API key from s.
	Scrub(s string) string
}

// NewBackend returns the client for a provider kind. Unknown kinds get the
// OpenAI-compatible client.
func NewBackend(kind, baseURL, apiKey string) Backend {
	c := New(baseURL, apiKey)
	switch kind {
	case KindSarvam:
		// Sarvam's docs list both headers; its examples send only
		// api-subscription-key.
		c.KeyHeaders = []string{"Authorization", "api-subscription-key"}
	case KindAnthropic:
		c.KeyHeaders = []string{"x-api-key"}
		c.Header = http.Header{"Anthropic-Version": {AnthropicVersion}}
		return &Anthropic{Client: c}
	}
	return c
}
