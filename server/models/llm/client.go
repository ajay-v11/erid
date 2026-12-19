// Package llm is a minimal chat client: streaming, tool calls,
// provider-specific request extras and usage parsing. Client speaks the
// OpenAI-compatible API (xAI, DeepSeek, OpenRouter, Sarvam, Gemini's OpenAI
// endpoint); Anthropic speaks Claude's native Messages API behind the same
// Backend interface. NewBackend picks one by provider kind.
//
// Ported from the owner's tin CLI (internal/llm). Left behind: llama-server
// helpers (/props) and tin's hardcoded price tables; Erid prices requests
// from the model catalogue instead (see package models).
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

type Part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

type ImageURL struct {
	URL string `json:"url"`
}

// Message content is a plain string, or a []Part when images are attached.
// Assistant messages that call tools carry ToolCalls; tool results carry
// ToolCallID and their content is the function's return value.
type Message struct {
	Role       string     `json:"role"`
	Content    any        `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`

	// Blocks are an assistant turn's native content blocks, from the Done
	// event of a backend that sends them (Anthropic: thinking, text and
	// tool_use, with signatures). Keep them on the assistant message so the
	// next request sends them back unchanged; other backends ignore them.
	Blocks []json.RawMessage `json:"-"`
}

// Tool describes a function the model may call.
type Tool struct {
	Type     string   `json:"type"` // "function"
	Function Function `json:"function"`
}

type Function struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters,omitempty"`
}

// ToolCall is one function call the model asked for.
type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type,omitempty"` // "function"
	Function ToolCallFunction `json:"function"`
}

type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON, as a string
}

type Request struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Stream      bool      `json:"stream"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Tools       []Tool    `json:"tools,omitempty"`

	StreamOptions *StreamOptions `json:"stream_options,omitempty"`

	// Extra is merged into the top level of the request body. It carries
	// provider-specific switches, e.g. DeepSeek's
	// {"thinking": {"type": "disabled"}}. The fields the client builds itself
	// (model, messages, stream, stream_options, tools) can't be replaced.
	Extra map[string]any `json:"-"`
}

// Reserved are the request fields the client always controls.
var Reserved = map[string]bool{
	"model": true, "messages": true, "stream": true, "stream_options": true,
	"tools": true, "tool_choice": true,
}

// MarshalJSON writes the usual fields plus Extra at the top level.
func (r Request) MarshalJSON() ([]byte, error) {
	type plain Request // same fields without this method, so no recursion
	base, err := json.Marshal(plain(r))
	if err != nil || len(r.Extra) == 0 {
		return base, err
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(base, &body); err != nil {
		return nil, err
	}
	for k, v := range r.Extra {
		if Reserved[k] {
			return nil, fmt.Errorf("request field %q is set by the client", k)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("request field %q: %w", k, err)
		}
		body[k] = raw
	}
	return json.Marshal(body)
}

type StreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// Usage is the provider's own token count for one exchange.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`

	// DeepSeek splits the prompt into cache hits and misses; OpenAI-style
	// hosts report cached tokens in prompt_tokens_details.
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens,omitempty"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens,omitempty"`
	PromptDetails         struct {
		Cached int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`

	// xAI reports the exact billed cost: 1 USD = 10,000,000,000 ticks.
	CostTicks int64 `json:"cost_in_usd_ticks,omitempty"`
	// OpenRouter reports the billed cost in USD credits.
	Cost *float64 `json:"cost,omitempty"`
}

// CachedTokens is the part of the prompt served from the provider's cache.
func (u Usage) CachedTokens() int {
	c := max(u.PromptCacheHitTokens, u.PromptDetails.Cached)
	return min(max(c, 0), max(u.PromptTokens, 0))
}

// ReportedCostUSD is the cost the provider reported, if it did.
func (u Usage) ReportedCostUSD() (float64, bool) {
	switch {
	case u.CostTicks > 0:
		return float64(u.CostTicks) / 1e10, true
	case u.Cost != nil && *u.Cost >= 0:
		return *u.Cost, true
	}
	return 0, false
}

// HTTPError is a non-200 answer from the provider. Body is cut short and
// scrubbed of the API key.
type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string {
	msg := fmt.Sprintf("provider returned %d %s", e.Status, http.StatusText(e.Status))
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

type Client struct {
	BaseURL string // ends in /v1 (or the provider's equivalent)
	APIKey  string
	HTTP    *http.Client

	// KeyHeaders name the headers that carry the key: "Authorization" sends
	// it as a Bearer token, any other name sends it as is. Empty means
	// Authorization only.
	KeyHeaders []string
	// Header is sent with every request (e.g. anthropic-version).
	Header http.Header
}

// New returns a client that never follows redirects, so a key is never
// replayed to another host.
func New(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: strings.TrimSuffix(baseURL, "/"),
		APIKey:  apiKey,
		HTTP: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) auth(req *http.Request) {
	for k, v := range c.Header {
		req.Header[k] = v
	}
	if c.APIKey == "" {
		return
	}
	names := c.KeyHeaders
	if len(names) == 0 {
		names = []string{"Authorization"}
	}
	for _, h := range names {
		if strings.EqualFold(h, "Authorization") {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		} else {
			req.Header.Set(h, c.APIKey)
		}
	}
}

// Scrub removes the API key from s.
func (c *Client) Scrub(s string) string {
	if c.APIKey == "" {
		return s
	}
	return strings.ReplaceAll(s, c.APIKey, "[key]")
}

func (c *Client) scrubErr(err error) error {
	if err == nil || c.APIKey == "" || !strings.Contains(err.Error(), c.APIKey) {
		return err
	}
	return fmt.Errorf("%s", c.Scrub(err.Error()))
}

func (c *Client) readError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2000))
	return &HTTPError{Status: resp.StatusCode, Body: c.Scrub(strings.TrimSpace(string(b)))}
}

// Models lists the model IDs the provider serves (GET /models). With a
// timeout of 10 s it doubles as a connection check.
func (c *Client) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", c.BaseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	c.auth(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, c.scrubErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, c.readError(resp)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&list); err != nil {
		return nil, fmt.Errorf("reading model list: %w", err)
	}
	ids := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		ids = append(ids, m.ID)
	}
	return ids, nil
}

// Event is one item from the stream: a text or reasoning delta, tool calls,
// usage, or the final error/done.
type Event struct {
	Delta     string
	Reasoning string     // thinking text, from models that stream it
	Usage     *Usage     // sent once, near the end
	ToolCalls []ToolCall // sent once, before Done, when the model calls tools
	Err       error
	Done      bool
	// Blocks, on Done from the Anthropic backend: the assistant turn's
	// native content, to keep on the assistant Message (Message.Blocks).
	Blocks []json.RawMessage
}

// Stream sends req and delivers deltas on the returned channel, which is
// closed after a Done or Err event. Cancel ctx to abort.
func (c *Client) Stream(ctx context.Context, req Request) <-chan Event {
	snapshot := *c
	c = &snapshot
	ch := make(chan Event, 64)
	req.Stream = true
	req.StreamOptions = &StreamOptions{IncludeUsage: true}
	// send gives up once ctx is cancelled so the goroutine never leaks
	// after the reader stops.
	send := func(e Event) {
		select {
		case ch <- e:
		case <-ctx.Done():
		}
	}
	go func() {
		defer close(ch)
		body, err := json.Marshal(req)
		if err != nil {
			send(Event{Err: fmt.Errorf("encoding request: %w", err)})
			return
		}
		hreq, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			send(Event{Err: err})
			return
		}
		hreq.Header.Set("Content-Type", "application/json")
		hreq.Header.Set("Accept", "text/event-stream")
		c.auth(hreq)
		resp, err := c.HTTP.Do(hreq)
		if err != nil {
			send(Event{Err: c.scrubErr(err)})
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			send(Event{Err: c.readError(resp)})
			return
		}

		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		calls := map[int]*ToolCall{}
		flushTools := func() {
			if len(calls) == 0 {
				return
			}
			idx := make([]int, 0, len(calls))
			for i := range calls {
				idx = append(idx, i)
			}
			sort.Ints(idx)
			out := make([]ToolCall, 0, len(idx))
			for _, i := range idx {
				out = append(out, *calls[i])
			}
			calls = map[int]*ToolCall{}
			send(Event{ToolCalls: out})
		}
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "[DONE]" {
				flushTools()
				send(Event{Done: true})
				return
			}
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content          string `json:"content"`
						ReasoningContent string `json:"reasoning_content"` // DeepSeek, xAI
						Reasoning        string `json:"reasoning"`         // OpenRouter
						ToolCalls        []struct {
							Index    int    `json:"index"`
							ID       string `json:"id"`
							Type     string `json:"type"`
							Function struct {
								Name      string `json:"name"`
								Arguments string `json:"arguments"`
							} `json:"function"`
						} `json:"tool_calls"`
					} `json:"delta"`
				} `json:"choices"`
				Usage *Usage `json:"usage"`
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}
			if chunk.Error != nil {
				send(Event{Err: fmt.Errorf("provider: %s", c.Scrub(chunk.Error.Message))})
				return
			}
			if chunk.Usage != nil {
				send(Event{Usage: chunk.Usage})
			}
			if len(chunk.Choices) == 0 {
				continue
			}
			d := chunk.Choices[0].Delta
			for _, tc := range d.ToolCalls {
				call := calls[tc.Index]
				if call == nil {
					call = &ToolCall{Type: "function"}
					calls[tc.Index] = call
				}
				if tc.ID != "" {
					call.ID = tc.ID
				}
				if tc.Type != "" {
					call.Type = tc.Type
				}
				call.Function.Name += tc.Function.Name
				call.Function.Arguments += tc.Function.Arguments
			}
			if r := d.ReasoningContent + d.Reasoning; r != "" {
				send(Event{Reasoning: r})
			}
			if d.Content != "" {
				send(Event{Delta: d.Content})
			}
		}
		if err := sc.Err(); err != nil {
			send(Event{Err: c.scrubErr(err)})
			return
		}
		flushTools()
		send(Event{Done: true})
	}()
	return ch
}
