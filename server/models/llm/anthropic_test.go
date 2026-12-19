package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sse(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		var typ struct {
			Type string `json:"type"`
		}
		_ = json.Unmarshal([]byte(e), &typ)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ.Type, e)
	}
}

func TestAnthropicRequestShape(t *testing.T) {
	temp := 0.7
	req := Request{
		Model:       "claude-sonnet-5-5",
		Temperature: &temp,
		Messages: []Message{
			{Role: "system", Content: "You are Rocky."},
			{Role: "user", Content: []Part{{Type: "text", Text: "look"}, {Type: "image_url", ImageURL: &ImageURL{URL: "data:image/png;base64,AAAA"}}}},
			{Role: "assistant", Content: "", ToolCalls: []ToolCall{{ID: "t1", Function: ToolCallFunction{Name: "add_task", Arguments: `{"title":"gym"}`}}}},
			{Role: "tool", ToolCallID: "t1", Content: "added"},
			{Role: "user", Content: "thanks"},
			{Role: "assistant", Blocks: []json.RawMessage{json.RawMessage(`{"type":"thinking","thinking":"","signature":"sig"}`), json.RawMessage(`{"type":"text","text":"ok"}`)}},
			{Role: "user", Content: "again"},
		},
		Tools: []Tool{{Type: "function", Function: Function{Name: "add_task", Description: "Add a task", Parameters: map[string]any{"type": "object"}}}},
		Extra: map[string]any{"output_config": map[string]any{"effort": "low"}},
	}
	b, err := anthropicBody(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		System    string `json:"system"`
		Stream    bool   `json:"stream"`
		Messages  []struct {
			Role    string           `json:"role"`
			Content []map[string]any `json:"content"`
		} `json:"messages"`
		Tools        []map[string]any `json:"tools"`
		OutputConfig map[string]any   `json:"output_config"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "temperature") {
		t.Fatal("temperature must not be sent")
	}
	if body.System != "You are Rocky." || body.MaxTokens != anthropicMaxTokens || !body.Stream || body.OutputConfig["effort"] != "low" {
		t.Fatalf("body %s", b)
	}
	roles := []string{}
	for _, m := range body.Messages {
		roles = append(roles, m.Role)
	}
	// The tool result and the next user text share one user turn.
	if strings.Join(roles, ",") != "user,assistant,user,assistant,user" {
		t.Fatalf("roles %v", roles)
	}
	img := body.Messages[0].Content[1]
	if img["type"] != "image" || img["source"].(map[string]any)["media_type"] != "image/png" {
		t.Fatalf("image %v", img)
	}
	use := body.Messages[1].Content[0]
	if use["type"] != "tool_use" || use["id"] != "t1" || use["input"].(map[string]any)["title"] != "gym" {
		t.Fatalf("tool_use %v", use)
	}
	res := body.Messages[2].Content
	if res[0]["type"] != "tool_result" || res[0]["tool_use_id"] != "t1" || res[1]["text"] != "thanks" {
		t.Fatalf("tool result turn %v", res)
	}
	if body.Messages[3].Content[0]["signature"] != "sig" {
		t.Fatalf("blocks not sent back unchanged: %v", body.Messages[3].Content)
	}
	if body.Tools[0]["name"] != "add_task" || body.Tools[0]["input_schema"] == nil {
		t.Fatalf("tools %v", body.Tools)
	}
}

func TestAnthropicStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "sk-ant-test-key-123456" ||
			r.Header.Get("anthropic-version") != AnthropicVersion || r.Header.Get("Authorization") != "" {
			t.Errorf("request %s %v", r.URL.Path, r.Header)
		}
		sse(w,
			`{"type":"message_start","message":{"usage":{"input_tokens":50,"cache_read_input_tokens":30,"cache_creation_input_tokens":0,"output_tokens":1}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hmm"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"SIG"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"On it"}}`,
			`{"type":"content_block_stop","index":1}`,
			`{"type":"ping"}`,
			`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"add_task","input":{}}}`,
			`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"title\":"}}`,
			`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"\"gym\"}"}}`,
			`{"type":"content_block_stop","index":2}`,
			`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":42}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer srv.Close()

	b := NewBackend(KindAnthropic, srv.URL+"/v1", "sk-ant-test-key-123456")
	var text, reasoning string
	var calls []ToolCall
	var usage *Usage
	var blocks []json.RawMessage
	for ev := range b.Stream(context.Background(), Request{Model: "claude-haiku-5-5"}) {
		if ev.Err != nil {
			t.Fatal(ev.Err)
		}
		text += ev.Delta
		reasoning += ev.Reasoning
		if ev.ToolCalls != nil {
			calls = ev.ToolCalls
		}
		if ev.Usage != nil {
			usage = ev.Usage
		}
		if ev.Done {
			blocks = ev.Blocks
		}
	}
	if text != "On it" || reasoning != "hmm" {
		t.Fatalf("text %q reasoning %q", text, reasoning)
	}
	if len(calls) != 1 || calls[0].ID != "toolu_1" || calls[0].Function.Arguments != `{"title":"gym"}` {
		t.Fatalf("calls %+v", calls)
	}
	if usage == nil || usage.PromptTokens != 80 || usage.CachedTokens() != 30 || usage.CompletionTokens != 42 {
		t.Fatalf("usage %+v", usage)
	}
	if len(blocks) != 3 || !strings.Contains(string(blocks[0]), `"signature":"SIG"`) || !strings.Contains(string(blocks[2]), `"input":{"title":"gym"}`) {
		t.Fatalf("blocks %s", blocks)
	}
}

func TestAnthropicRefusalAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("x-api-key"), "bad") {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key sk-bad-key-0000000"}}`)
			return
		}
		sse(w,
			`{"type":"message_start","message":{"usage":{"input_tokens":5,"output_tokens":0}}}`,
			`{"type":"message_delta","delta":{"stop_reason":"refusal"},"usage":{"output_tokens":0}}`,
			`{"type":"message_stop"}`,
		)
	}))
	defer srv.Close()

	_, _, _, usage, err := collect(t, NewBackend(KindAnthropic, srv.URL, "sk-ok-key-00000000").Stream(context.Background(), Request{Model: "m"}))
	if err == nil || !strings.Contains(err.Error(), "refusal") || usage == nil || usage.PromptTokens != 5 {
		t.Fatalf("refusal: usage %+v err %v", usage, err)
	}
	_, _, _, _, err = collect(t, NewBackend(KindAnthropic, srv.URL, "sk-bad-key-0000000").Stream(context.Background(), Request{Model: "m"}))
	if err == nil || strings.Contains(err.Error(), "sk-bad-key-0000000") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("auth error %v", err)
	}
}

func TestSarvamSendsBothKeyHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("api-subscription-key") != "sarvam-key" || r.Header.Get("Authorization") != "Bearer sarvam-key" {
			t.Errorf("headers %v", r.Header)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	text, _, _, _, err := collect(t, NewBackend(KindSarvam, srv.URL+"/v2", "sarvam-key").Stream(context.Background(), Request{Model: "m"}))
	if err != nil || text != "ok" {
		t.Fatalf("%q %v", text, err)
	}
}
