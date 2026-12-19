package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// AnthropicVersion is the Messages API version sent in anthropic-version.
const AnthropicVersion = "2026-10-21"

// anthropicMaxTokens is used when neither the request nor the catalogue
// sets max output tokens; the Messages API requires one.
const anthropicMaxTokens = 16000

// Anthropic speaks Claude's native Messages API (POST {base}/messages,
// base https://api.anthropic.com/v1) behind the Backend interface. It maps
// the OpenAI-shaped Request: system messages become the top-level system
// prompt, tool calls become tool_use blocks, tool results become
// tool_result blocks in a user turn. Temperature is never sent: current
// Claude models reject sampling parameters. Thinking stays at the model's
// default unless the catalogue's request extras set it. Each turn's native
// content comes back on Done (Event.Blocks) so thinking signatures can be
// sent back unchanged.
type Anthropic struct {
	*Client
}

type anthropicBlock = map[string]any

// anthropicBody builds the request body.
func anthropicBody(req Request) ([]byte, error) {
	var system []string
	type turn struct {
		Role    string `json:"role"`
		Content []any  `json:"content"`
	}
	var turns []turn
	add := func(role string, blocks ...any) {
		if len(blocks) == 0 {
			return
		}
		// Consecutive turns of one role are merged, so every tool result
		// for a turn lands in a single user message.
		if n := len(turns); n > 0 && turns[n-1].Role == role {
			turns[n-1].Content = append(turns[n-1].Content, blocks...)
			return
		}
		turns = append(turns, turn{Role: role, Content: blocks})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "system", "developer":
			if t := contentText(m.Content); t != "" {
				system = append(system, t)
			}
		case "assistant":
			if len(m.Blocks) > 0 {
				blocks := make([]any, len(m.Blocks))
				for i, b := range m.Blocks {
					blocks[i] = b
				}
				add("assistant", blocks...)
				continue
			}
			blocks := contentBlocks(m.Content)
			for _, tc := range m.ToolCalls {
				input := json.RawMessage(tc.Function.Arguments)
				if !json.Valid(input) || !bytes.HasPrefix(bytes.TrimSpace(input), []byte("{")) {
					input = json.RawMessage("{}")
				}
				blocks = append(blocks, anthropicBlock{"type": "tool_use", "id": tc.ID, "name": tc.Function.Name, "input": input})
			}
			add("assistant", blocks...)
		case "tool":
			add("user", anthropicBlock{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": contentText(m.Content)})
		default:
			add("user", contentBlocks(m.Content)...)
		}
	}
	body := map[string]any{
		"model":      req.Model,
		"max_tokens": req.MaxTokens,
		"messages":   turns,
		"stream":     true,
	}
	if req.MaxTokens <= 0 {
		body["max_tokens"] = anthropicMaxTokens
	}
	if len(system) > 0 {
		body["system"] = strings.Join(system, "\n\n")
	}
	if len(req.Tools) > 0 {
		tools := make([]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			schema := t.Function.Parameters
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			tool := anthropicBlock{"name": t.Function.Name, "input_schema": schema}
			if t.Function.Description != "" {
				tool["description"] = t.Function.Description
			}
			tools = append(tools, tool)
		}
		body["tools"] = tools
	}
	for k, v := range req.Extra {
		if Reserved[k] || k == "system" || k == "max_tokens" {
			return nil, fmt.Errorf("request field %q is set by the client", k)
		}
		body[k] = v
	}
	return json.Marshal(body)
}

// contentText flattens message content to text.
func contentText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []Part:
		var b strings.Builder
		for _, p := range v {
			if p.Type == "text" {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return ""
}

// contentBlocks converts message content to text and image blocks.
func contentBlocks(c any) []any {
	switch v := c.(type) {
	case string:
		if v == "" {
			return nil
		}
		return []any{anthropicBlock{"type": "text", "text": v}}
	case []Part:
		var out []any
		for _, p := range v {
			switch {
			case p.Type == "text" && p.Text != "":
				out = append(out, anthropicBlock{"type": "text", "text": p.Text})
			case p.Type == "image_url" && p.ImageURL != nil:
				out = append(out, anthropicBlock{"type": "image", "source": imageSource(p.ImageURL.URL)})
			}
		}
		return out
	}
	return nil
}

// imageSource turns a data: URL into a base64 source, anything else into
// a URL source.
func imageSource(u string) anthropicBlock {
	if rest, ok := strings.CutPrefix(u, "data:"); ok {
		if meta, data, ok := strings.Cut(rest, ","); ok && strings.HasSuffix(meta, ";base64") {
			return anthropicBlock{"type": "base64", "media_type": strings.TrimSuffix(meta, ";base64"), "data": data}
		}
	}
	return anthropicBlock{"type": "url", "url": u}
}

// Stream sends req to the Messages API and translates its events.
func (a *Anthropic) Stream(ctx context.Context, req Request) <-chan Event {
	c := *a.Client
	ch := make(chan Event, 64)
	send := func(e Event) {
		select {
		case ch <- e:
		case <-ctx.Done():
		}
	}
	go func() {
		defer close(ch)
		body, err := anthropicBody(req)
		if err != nil {
			send(Event{Err: fmt.Errorf("encoding request: %w", err)})
			return
		}
		hreq, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+"/messages", bytes.NewReader(body))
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

		type block struct {
			raw     anthropicBlock
			partial strings.Builder // tool_use input JSON
		}
		var blocks []*block
		var usage struct {
			In, CacheRead, CacheWrite, Out int
		}
		stop := ""
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			data, ok := strings.CutPrefix(sc.Text(), "data:")
			if !ok {
				continue
			}
			var ev struct {
				Type    string          `json:"type"`
				Index   int             `json:"index"`
				Block   json.RawMessage `json:"content_block"`
				Delta   json.RawMessage `json:"delta"`
				Message *struct {
					Usage map[string]any `json:"usage"`
				} `json:"message"`
				Usage map[string]any `json:"usage"`
				Error *struct {
					Type    string `json:"type"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal([]byte(strings.TrimSpace(data)), &ev) != nil {
				continue
			}
			readUsage := func(u map[string]any) {
				num := func(k string) (int, bool) { f, ok := u[k].(float64); return int(f), ok }
				if v, ok := num("input_tokens"); ok {
					usage.In = v
				}
				if v, ok := num("cache_read_input_tokens"); ok {
					usage.CacheRead = v
				}
				if v, ok := num("cache_creation_input_tokens"); ok {
					usage.CacheWrite = v
				}
				if v, ok := num("output_tokens"); ok {
					usage.Out = v
				}
			}
			switch ev.Type {
			case "message_start":
				if ev.Message != nil {
					readUsage(ev.Message.Usage)
				}
			case "content_block_start":
				b := &block{}
				if json.Unmarshal(ev.Block, &b.raw) != nil || b.raw == nil {
					continue
				}
				for len(blocks) <= ev.Index {
					blocks = append(blocks, nil)
				}
				blocks[ev.Index] = b
				if t, _ := b.raw["text"].(string); t != "" && b.raw["type"] == "text" {
					send(Event{Delta: t})
				}
			case "content_block_delta":
				if ev.Index >= len(blocks) || blocks[ev.Index] == nil {
					continue
				}
				b := blocks[ev.Index]
				var d struct {
					Type        string `json:"type"`
					Text        string `json:"text"`
					Thinking    string `json:"thinking"`
					Signature   string `json:"signature"`
					PartialJSON string `json:"partial_json"`
				}
				if json.Unmarshal(ev.Delta, &d) != nil {
					continue
				}
				switch d.Type {
				case "text_delta":
					t, _ := b.raw["text"].(string)
					b.raw["text"] = t + d.Text
					if d.Text != "" {
						send(Event{Delta: d.Text})
					}
				case "thinking_delta":
					t, _ := b.raw["thinking"].(string)
					b.raw["thinking"] = t + d.Thinking
					if d.Thinking != "" {
						send(Event{Reasoning: d.Thinking})
					}
				case "signature_delta":
					b.raw["signature"] = d.Signature
				case "input_json_delta":
					b.partial.WriteString(d.PartialJSON)
				}
			case "message_delta":
				var d struct {
					StopReason string `json:"stop_reason"`
				}
				if json.Unmarshal(ev.Delta, &d) == nil && d.StopReason != "" {
					stop = d.StopReason
				}
				readUsage(ev.Usage)
			case "error":
				msg := "stream error"
				if ev.Error != nil {
					msg = ev.Error.Type + ": " + ev.Error.Message
				}
				send(Event{Err: fmt.Errorf("provider: %s", c.Scrub(msg))})
				return
			case "message_stop":
				goto done
			}
		}
		if err := sc.Err(); err != nil {
			send(Event{Err: c.scrubErr(err)})
			return
		}
		if stop == "" {
			send(Event{Err: errors.New("provider: stream ended early")})
			return
		}
	done:
		u := &Usage{
			PromptTokens:     usage.In + usage.CacheRead + usage.CacheWrite,
			CompletionTokens: usage.Out,
		}
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
		u.PromptDetails.Cached = usage.CacheRead
		send(Event{Usage: u})
		if stop == "refusal" {
			send(Event{Err: errors.New("provider: the model declined this request (refusal)")})
			return
		}
		var calls []ToolCall
		raw := make([]json.RawMessage, 0, len(blocks))
		for _, b := range blocks {
			if b == nil {
				continue
			}
			if b.raw["type"] == "tool_use" {
				args := strings.TrimSpace(b.partial.String())
				if args == "" || !json.Valid([]byte(args)) {
					args = "{}"
				}
				b.raw["input"] = json.RawMessage(args)
				id, _ := b.raw["id"].(string)
				name, _ := b.raw["name"].(string)
				calls = append(calls, ToolCall{ID: id, Type: "function", Function: ToolCallFunction{Name: name, Arguments: args}})
			}
			j, err := json.Marshal(b.raw)
			if err != nil {
				continue
			}
			raw = append(raw, j)
		}
		if len(calls) > 0 {
			send(Event{ToolCalls: calls})
		}
		send(Event{Done: true, Blocks: raw})
	}()
	return ch
}
