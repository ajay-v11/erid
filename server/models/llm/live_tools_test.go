package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestLiveAgent checks what the agent engine needs from a provider, one
// subtest per feature. It costs a few cents, so it only runs with
// ERID_LIVE=1, for each provider whose key is in the environment:
//
//	ERID_LIVE=1 go test -run TestLiveAgent -v ./models/llm
//
// Keys are read from the environment and never printed.
func TestLiveAgent(t *testing.T) {
	if os.Getenv("ERID_LIVE") != "1" {
		t.Skip("set ERID_LIVE=1 to call real providers")
	}
	for _, p := range []struct {
		name, env, kind, base, model string
		extra                        map[string]any
	}{
		{"sarvam", "SARVAM_API_KEY", KindSarvam, "https://api.sarvam.ai/v2", "deepseekv4.1-flash-1214", map[string]any{"reasoning_effort": "none"}},
		{"xai", "XAI_API_KEY", KindOpenAI, "https://api.x.ai/v1", "grok-4.20-0309-non-reasoning", nil},
		{"deepseek", "DEEPSEEK_API_KEY", KindOpenAI, "https://api.deepseek.com", "deepseek-v4-flash", map[string]any{"thinking": map[string]any{"type": "disabled"}}},
		{"anthropic", "ANTHROPIC_API_KEY", KindAnthropic, "https://api.anthropic.com/v1", "claude-haiku-5-5", nil},
	} {
		t.Run(p.name, func(t *testing.T) {
			key := os.Getenv(p.env)
			if key == "" {
				t.Skip(p.env + " not set")
			}
			rec := &recorder{}
			b := NewBackend(p.kind, p.base, key)
			switch c := b.(type) {
			case *Client:
				c.HTTP.Transport = rec
			case *Anthropic:
				c.Client.HTTP.Transport = rec
			}
			lt := &liveTurn{b: b, model: p.model, extra: p.extra}

			t.Run("two_rounds", func(t *testing.T) { liveTwoRounds(t, lt) })
			t.Run("parallel_calls", func(t *testing.T) { liveParallel(t, lt, rec) })
			t.Run("cached_tokens", func(t *testing.T) { liveCache(t, lt) })
			t.Run("image", func(t *testing.T) { liveImage(t, lt) })
		})
	}
}

type liveTurn struct {
	b     Backend
	model string
	extra map[string]any
}

type liveResult struct {
	text   string
	calls  []ToolCall
	blocks []json.RawMessage
	usage  *Usage
}

func (l *liveTurn) run(t *testing.T, msgs []Message, tools []Tool) liveResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var r liveResult
	req := Request{Model: l.model, Messages: msgs, Tools: tools, MaxTokens: 400, Extra: l.extra}
	for ev := range l.b.Stream(ctx, req) {
		if ev.Err != nil {
			t.Fatal(ev.Err)
		}
		r.text += ev.Delta
		if ev.ToolCalls != nil {
			r.calls = ev.ToolCalls
		}
		if ev.Usage != nil {
			r.usage = ev.Usage
		}
		if ev.Done {
			r.blocks = ev.Blocks
		}
	}
	return r
}

func fn(name, desc string, props map[string]any, required ...string) Tool {
	return Tool{Type: "function", Function: Function{Name: name, Description: desc,
		Parameters: map[string]any{"type": "object", "properties": props, "required": required}}}
}

var str = map[string]any{"type": "string"}

func checkCalls(t *testing.T, calls []ToolCall) {
	t.Helper()
	seen := map[string]bool{}
	for _, c := range calls {
		if c.ID == "" {
			t.Errorf("tool call %s has no ID", c.Function.Name)
		}
		if seen[c.ID] {
			t.Errorf("duplicate tool call ID %q", c.ID)
		}
		seen[c.ID] = true
		var args map[string]any
		if err := json.Unmarshal([]byte(c.Function.Arguments), &args); err != nil {
			t.Errorf("tool call %s: arguments %q are not JSON: %v", c.Function.Name, c.Function.Arguments, err)
		}
	}
}

// liveTwoRounds: the second call needs the first call's result, so the
// model must take two tool rounds before it answers.
func liveTwoRounds(t *testing.T, l *liveTurn) {
	tools := []Tool{
		fn("lookup_code", "Look up the secret code for a name.", map[string]any{"name": str}, "name"),
		fn("save_code", "Save a code. Only works with a code from lookup_code.", map[string]any{"code": str}, "code"),
	}
	msgs := []Message{
		{Role: "system", Content: "You use tools exactly as asked. Call one tool at a time."},
		{Role: "user", Content: "Look up the secret code for Rocky with lookup_code, then save that code with save_code, then tell me the code."},
	}
	results := map[string]string{"lookup_code": `{"code":"ERID-4417"}`, "save_code": `{"ok":true}`}
	var names []string
	for round := 1; round <= 4; round++ {
		r := l.run(t, msgs, tools)
		if len(r.calls) == 0 {
			if !strings.Contains(r.text, "4417") {
				t.Fatalf("final answer %q lacks the code", r.text)
			}
			t.Logf("rounds %d, calls %v, answer %q", round-1, names, r.text)
			if len(names) < 2 || names[0] != "lookup_code" || names[len(names)-1] != "save_code" {
				t.Fatalf("calls %v, want lookup_code then save_code", names)
			}
			return
		}
		checkCalls(t, r.calls)
		msgs = append(msgs, Message{Role: "assistant", Content: r.text, ToolCalls: r.calls, Blocks: r.blocks})
		for _, c := range r.calls {
			names = append(names, c.Function.Name)
			if c.Function.Name == "save_code" && !strings.Contains(c.Function.Arguments, "ERID-4417") {
				t.Fatalf("save_code got %s, not the looked-up code", c.Function.Arguments)
			}
			msgs = append(msgs, Message{Role: "tool", ToolCallID: c.ID, Content: results[c.Function.Name]})
		}
	}
	t.Fatalf("no final answer after 4 rounds: %v", names)
}

// liveParallel: two calls in one turn, with arguments long enough to arrive
// in several stream fragments.
func liveParallel(t *testing.T, l *liveTurn, rec *recorder) {
	tools := []Tool{fn("add_task", "Add a task to today's plan.",
		map[string]any{"title": str, "note": str}, "title", "note")}
	msgs := []Message{
		{Role: "system", Content: "You plan the user's day. When asked for several tasks, call add_task for all of them in the same turn."},
		{Role: "user", Content: "Add two tasks in one go: 'gym' with the note 'leg day, squats and deadlifts, then stretch for ten minutes', and 'reading' with the note 'finish chapter seven of Project Hail Mary before bed'."},
	}
	rec.reset()
	r := l.run(t, msgs, tools)
	checkCalls(t, r.calls)
	if len(r.calls) != 2 {
		t.Fatalf("got %d tool calls in one turn, want 2: %+v", len(r.calls), r.calls)
	}
	got := r.calls[0].Function.Arguments + r.calls[1].Function.Arguments
	if !strings.Contains(got, "gym") || !strings.Contains(got, "reading") || !strings.Contains(got, "deadlifts") {
		t.Fatalf("arguments %s", got)
	}
	t.Logf("ids %q %q; argument fragments in the stream: %d", r.calls[0].ID, r.calls[1].ID, rec.fragments())

	// Feed both results back; the model must accept the pair.
	msgs = append(msgs, Message{Role: "assistant", Content: r.text, ToolCalls: r.calls, Blocks: r.blocks})
	for _, c := range r.calls {
		msgs = append(msgs, Message{Role: "tool", ToolCallID: c.ID, Content: `{"ok":true}`})
	}
	r = l.run(t, msgs, tools)
	if strings.TrimSpace(r.text) == "" && len(r.calls) == 0 {
		t.Fatal("empty reply after two tool results")
	}
}

// liveCache: the same long prompt start twice; the second should hit the
// provider's prefix cache.
func liveCache(t *testing.T, l *liveTurn) {
	var b strings.Builder
	b.WriteString("You are Rocky, a planning companion. Reference notes follow; answer briefly.\n")
	for i := range 300 {
		b.WriteString("Note ")
		b.WriteString(strings.Repeat("x", i%7+1))
		b.WriteString(": keep plans small, honest and kind; one thing at a time; rest is part of the plan.\n")
	}
	msgs := []Message{{Role: "system", Content: b.String()}, {Role: "user", Content: "Say ok."}}
	var cached, prompt int
	for try := 1; try <= 4; try++ {
		r := l.run(t, msgs, nil)
		if r.usage == nil {
			t.Fatal("no usage")
		}
		prompt, cached = r.usage.PromptTokens, r.usage.CachedTokens()
		t.Logf("try %d: prompt %d cached %d", try, prompt, cached)
		if try > 1 && cached > 0 {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("no cached tokens after repeats (prompt %d)", prompt)
}

// liveImage: a small generated PNG as a data URI.
func liveImage(t *testing.T, l *liveTurn) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.Set(x, y, color.RGBA{220, 20, 20, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	msgs := []Message{{Role: "user", Content: []Part{
		{Type: "image_url", ImageURL: &ImageURL{URL: uri}},
		{Type: "text", Text: "What colour is this image? Answer in one word."},
	}}}
	r := l.run(t, msgs, nil)
	t.Logf("answer %q", r.text)
	if !strings.Contains(strings.ToLower(r.text), "red") {
		t.Fatalf("answer %q, want red", r.text)
	}
}

// recorder counts tool-argument fragments in streamed responses.
type recorder struct {
	mu    sync.Mutex
	count int
}

func (r *recorder) reset() { r.mu.Lock(); r.count = 0; r.mu.Unlock() }
func (r *recorder) fragments() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count
}

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	resp.Body = &countingBody{ReadCloser: resp.Body, r: r}
	return resp, nil
}

type countingBody struct {
	io.ReadCloser
	r    *recorder
	tail []byte
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	data := append(c.tail, p[:n]...)
	for _, needle := range [][]byte{[]byte(`"arguments":"`), []byte(`"partial_json":"`)} {
		k := bytes.Count(data, needle) - bytes.Count(c.tail, needle)
		c.r.mu.Lock()
		c.r.count += k
		c.r.mu.Unlock()
	}
	if len(data) > 32 {
		data = data[len(data)-32:]
	}
	c.tail = append([]byte(nil), data...)
	return n, err
}

// TestLiveCrossProvider: Sarvam takes the first tool round and xAI the
// second, as when a later round in a turn falls back. xAI must accept
// Sarvam's tool call IDs in the history.
//
//	ERID_LIVE=1 go test -run TestLiveCrossProvider -v ./models/llm
func TestLiveCrossProvider(t *testing.T) {
	if os.Getenv("ERID_LIVE") != "1" {
		t.Skip("set ERID_LIVE=1 to call real providers")
	}
	sk, xk := os.Getenv("SARVAM_API_KEY"), os.Getenv("XAI_API_KEY")
	if sk == "" || xk == "" {
		t.Skip("needs SARVAM_API_KEY and XAI_API_KEY")
	}
	sarvam := &liveTurn{b: NewBackend(KindSarvam, "https://api.sarvam.ai/v2", sk), model: "deepseekv4.1-flash-1214",
		extra: map[string]any{"reasoning_effort": "none"}}
	xai := &liveTurn{b: NewBackend(KindOpenAI, "https://api.x.ai/v1", xk), model: "grok-4.20-0309-non-reasoning"}
	tools := []Tool{fn("lookup_code", "Look up the secret code for a name.", map[string]any{"name": str}, "name")}
	msgs := []Message{{Role: "user", Content: "Use lookup_code to find Rocky's code, then tell me the code."}}
	r := sarvam.run(t, msgs, tools)
	if len(r.calls) == 0 {
		t.Fatalf("sarvam made no tool call: %q", r.text)
	}
	msgs = append(msgs, Message{Role: "assistant", Content: r.text, ToolCalls: r.calls})
	for _, c := range r.calls {
		msgs = append(msgs, Message{Role: "tool", ToolCallID: c.ID, Content: `{"code":"ERID-4417"}`})
	}
	r = xai.run(t, msgs, tools)
	t.Logf("xai answer %q", r.text)
	if !strings.Contains(r.text, "4417") {
		t.Fatalf("xai answer %q lacks the code", r.text)
	}
}
