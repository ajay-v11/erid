package llm

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLive sends a tiny streaming tool-call round trip to each provider
// whose key is in the environment. It costs a few tokens, so it only runs
// with ERID_LIVE=1:
//
//	ERID_LIVE=1 go test -run TestLive -v ./models/llm
//
// Keys are read from the environment and never printed.
func TestLive(t *testing.T) {
	if os.Getenv("ERID_LIVE") != "1" {
		t.Skip("set ERID_LIVE=1 to call real providers")
	}
	for _, p := range []struct {
		name, env, kind, base, model string
		extra                        map[string]any
	}{
		{"xai", "XAI_API_KEY", KindOpenAI, "https://api.x.ai/v1", "grok-4.20-0309-non-reasoning", nil},
		{"deepseek", "DEEPSEEK_API_KEY", KindOpenAI, "https://api.deepseek.com", "deepseek-v4-flash", map[string]any{"thinking": map[string]any{"type": "disabled"}}},
		{"sarvam", "SARVAM_API_KEY", KindSarvam, "https://api.sarvam.ai/v2", "deepseekv4.1-flash-1214", map[string]any{"reasoning_effort": "none"}},
		{"anthropic", "ANTHROPIC_API_KEY", KindAnthropic, "https://api.anthropic.com/v1", "claude-haiku-5-5", nil},
	} {
		t.Run(p.name, func(t *testing.T) {
			key := os.Getenv(p.env)
			if key == "" {
				t.Skip(p.env + " not set")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			b := NewBackend(p.kind, p.base, key)
			tools := []Tool{{Type: "function", Function: Function{
				Name: "add_task", Description: "Add a task to today's plan.",
				Parameters: map[string]any{"type": "object", "properties": map[string]any{
					"title": map[string]any{"type": "string"}}, "required": []string{"title"}},
			}}}
			msgs := []Message{
				{Role: "system", Content: "You plan the user's day. Use tools when asked."},
				{Role: "user", Content: "Add a task called gym. Use the add_task tool."},
			}
			req := Request{Model: p.model, Messages: msgs, Tools: tools, MaxTokens: 300, Extra: p.extra}
			turn := func(req Request) (text string, calls []ToolCall, blocks []json.RawMessage, u *Usage) {
				t.Helper()
				for ev := range b.Stream(ctx, req) {
					if ev.Err != nil {
						t.Fatal(ev.Err)
					}
					text += ev.Delta
					if ev.ToolCalls != nil {
						calls = ev.ToolCalls
					}
					if ev.Usage != nil {
						u = ev.Usage
					}
					if ev.Done {
						blocks = ev.Blocks
					}
				}
				return
			}
			_, calls, blocks, u := turn(req)
			if len(calls) != 1 || calls[0].Function.Name != "add_task" || !strings.Contains(calls[0].Function.Arguments, "gym") {
				t.Fatalf("tool calls %+v", calls)
			}
			if u == nil || u.PromptTokens == 0 {
				t.Fatalf("no usage in the stream: %+v", u)
			}
			t.Logf("turn 1: tool call %s(%s), usage in %d out %d cached %d", calls[0].Function.Name,
				calls[0].Function.Arguments, u.PromptTokens, u.CompletionTokens, u.CachedTokens())

			asst := Message{Role: "assistant", ToolCalls: calls, Blocks: blocks}
			req.Messages = append(msgs, asst, Message{Role: "tool", ToolCallID: calls[0].ID, Content: `{"ok":true}`})
			text, _, _, u := turn(req)
			if strings.TrimSpace(text) == "" || u == nil {
				t.Fatalf("turn 2: text %q usage %+v", text, u)
			}
			cost, reported := u.ReportedCostUSD()
			t.Logf("turn 2: %q, usage in %d out %d; reported cost $%.6f (%v)", text, u.PromptTokens, u.CompletionTokens, cost, reported)
		})
	}
}
