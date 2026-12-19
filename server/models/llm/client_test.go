package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestMergesExtraFieldsAtTopLevel(t *testing.T) {
	req := Request{
		Model: "deepseek-flash",
		Extra: map[string]any{"thinking": map[string]any{"type": "disabled"}},
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	if string(body["model"]) != `"deepseek-flash"` {
		t.Fatalf("model changed: %s", body["model"])
	}
	if string(body["thinking"]) != `{"type":"disabled"}` {
		t.Fatalf("thinking: %s", body["thinking"])
	}
	if _, ok := body["Extra"]; ok {
		t.Fatal("Extra leaked as its own field")
	}
	if _, ok := body["temperature"]; ok {
		t.Fatal("unset temperature should be omitted")
	}
}

func TestRequestRejectsReservedFields(t *testing.T) {
	req := Request{Model: "m", Extra: map[string]any{"messages": []string{}}}
	if _, err := json.Marshal(req); err == nil {
		t.Fatal("overriding messages should fail")
	}
}

func collect(t *testing.T, ch <-chan Event) (text, reasoning string, calls []ToolCall, usage *Usage, err error) {
	t.Helper()
	for ev := range ch {
		text += ev.Delta
		reasoning += ev.Reasoning
		if len(ev.ToolCalls) > 0 {
			calls = ev.ToolCalls
		}
		if ev.Usage != nil {
			usage = ev.Usage
		}
		if ev.Err != nil {
			err = ev.Err
		}
	}
	return
}

func TestStreamTextReasoningAndCachedUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["stream"] != true || body["stream_options"] == nil {
			t.Errorf("body %v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"hmm\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n")
		fmt.Fprint(w, "data:{\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":20,\"total_tokens\":120,\"prompt_cache_hit_tokens\":40,\"prompt_cache_miss_tokens\":60}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	text, reasoning, _, usage, err := collect(t, New(srv.URL+"/v1", "").Stream(context.Background(), Request{Model: "m"}))
	if err != nil || text != "hello" || reasoning != "hmm" {
		t.Fatalf("text %q reasoning %q err %v", text, reasoning, err)
	}
	if usage == nil || usage.CachedTokens() != 40 || usage.CompletionTokens != 20 {
		t.Fatalf("usage %+v", usage)
	}
	if _, ok := usage.ReportedCostUSD(); ok {
		t.Fatal("no cost was reported")
	}
}

func TestStreamAccumulatesToolCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tools []Tool `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Tools) != 1 || body.Tools[0].Function.Name != "add_task" {
			t.Errorf("tools %+v", body.Tools)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"add_task\",\"arguments\":\"{\\\"title\\\":\"}}]}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"gym\\\"}\"}}]}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	req := Request{Model: "m", Tools: []Tool{{Type: "function", Function: Function{Name: "add_task"}}}}
	_, _, calls, _, err := collect(t, New(srv.URL+"/v1", "").Stream(context.Background(), req))
	if err != nil || len(calls) != 1 {
		t.Fatalf("calls %+v err %v", calls, err)
	}
	if calls[0].ID != "call_1" || calls[0].Function.Name != "add_task" || calls[0].Function.Arguments != `{"title":"gym"}` {
		t.Fatalf("call %+v", calls[0])
	}
}

func TestStreamReportedCosts(t *testing.T) {
	for _, tc := range []struct {
		name, usage string
		want        float64
	}{
		{"xai ticks", `{"prompt_tokens":10,"completion_tokens":2,"cost_in_usd_ticks":4318500}`, 0.00043185},
		{"openrouter cost", `{"prompt_tokens":10,"completion_tokens":2,"cost":0.0021}`, 0.0021},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer test-key-1" {
					t.Errorf("auth header %q", got)
				}
				fmt.Fprintf(w, "data: {\"choices\":[],\"usage\":%s}\n\ndata: [DONE]\n\n", tc.usage)
			}))
			defer srv.Close()
			_, _, _, usage, err := collect(t, New(srv.URL, "test-key-1").Stream(context.Background(), Request{Model: "m"}))
			if err != nil || usage == nil {
				t.Fatalf("usage %v err %v", usage, err)
			}
			got, ok := usage.ReportedCostUSD()
			if !ok || math.Abs(got-tc.want) > 1e-12 {
				t.Fatalf("cost %v %v, want %v", got, ok, tc.want)
			}
		})
	}
}

func TestErrorsAreScrubbedOfTheKey(t *testing.T) {
	const key = "fake-secret-key-for-tests"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			http.Error(w, `{"error":"bad key `+key+`"}`, http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, "data: {\"error\":{\"message\":\"echo "+key+"\"}}\n\n")
	}))
	defer srv.Close()
	c := New(srv.URL+"/v1", key)

	_, err := c.Models(context.Background())
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 401 || strings.Contains(err.Error(), key) {
		t.Fatalf("models err %v", err)
	}
	_, _, _, _, err = collect(t, c.Stream(context.Background(), Request{Model: "m"}))
	if err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("stream err %v", err)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var hit bool
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/models", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := New(srv.URL, "k").Models(context.Background()); err == nil || hit {
		t.Fatalf("err %v, redirect followed %v", err, hit)
	}
}

func TestModelsLists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"a"},{"id":"b"}]}`)
	}))
	defer srv.Close()
	ids, err := New(srv.URL, "").Models(context.Background())
	if err != nil || len(ids) != 2 || ids[1] != "b" {
		t.Fatalf("ids %v err %v", ids, err)
	}
}
