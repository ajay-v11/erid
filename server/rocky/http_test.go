package rocky

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/models/llm"
)

type scripted struct {
	release  chan struct{}
	requests chan llm.Request
}

func (f *scripted) Model() models.Model {
	return models.Model{ID: 1, Name: "Test model", Vision: true, ContextWindow: 32000, Request: map[string]any{"hidden": true}}
}
func (f *scripted) Stream(ctx context.Context, req llm.Request, _ models.Call) <-chan models.Event {
	f.requests <- req
	ch := make(chan models.Event, 3)
	ch <- models.Event{Model: f.Model(), Event: llm.Event{Delta: "Hello", Reasoning: "internal reasoning"}}
	go func() {
		defer close(ch)
		select {
		case <-ctx.Done():
			return
		case <-f.release:
			ch <- models.Event{Model: f.Model(), Event: llm.Event{Delta: " there", Done: true}}
		}
	}()
	return ch
}

func setup(t *testing.T) (*Service, *scripted) {
	t.Helper()
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := core.Migrate(t.Context(), db, agent.Migrations(), Migrations()); err != nil {
		t.Fatal(err)
	}
	s, err := New(db, dir, time.UTC, &models.Service{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	f := &scripted{make(chan struct{}), make(chan llm.Request, 4)}
	s.client = func(context.Context) (agent.LLM, error) { return f, nil }
	s.catalogue = func(context.Context) ([]models.Model, error) { return []models.Model{f.Model()}, nil }
	return s, f
}

func call(t *testing.T, s *Service, method, path, body string, status int) string {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, "/api/rocky"+path, strings.NewReader(body))
	s.handler().ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestStatusAndScope(t *testing.T) {
	if got := call(t, nil, "GET", "/status", "", 200); !strings.Contains(got, `"enabled":false`) {
		t.Fatal(got)
	}
	call(t, nil, "POST", "/chats", "{}", 503)
	s, _ := setup(t)
	for _, path := range []string{"/status", "/models"} {
		got := call(t, s, "GET", path, "", 200)
		if !strings.Contains(got, "Test model") || strings.Contains(got, "hidden") {
			t.Fatal(got)
		}
	}
	if got := call(t, s, "GET", "/persona", "", 200); !strings.Contains(got, warm) {
		t.Fatal(got)
	}
	call(t, s, "PUT", "/persona", `{"tone":"bad","prompt":"a"}`, 400)
	call(t, s, "PUT", "/persona", `{"tone":"warm","prompt":" "}`, 400)
	if _, err := s.engine.NewChat(t.Context(), "other", "excluded"); err != nil {
		t.Fatal(err)
	}
	if got := call(t, s, "GET", "/chats", "", 200); strings.TrimSpace(got) != "[]" {
		t.Fatal(got)
	}
	for _, suffix := range []string{"", "/live", "/messages", "/stop"} {
		method := "GET"
		if suffix == "/messages" || suffix == "/stop" {
			method = "POST"
		}
		call(t, s, method, "/chats/1"+suffix, "{}", 404)
	}
	call(t, s, "POST", "/chats", "{}", 201)
	call(t, s, "GET", "/chats/2/live?after=-1", "", 400)
	call(t, s, "POST", "/chats/2/messages", `{"text":" "}`, 400)
	if err := s.engine.Trash(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	call(t, s, "GET", "/chats/2", "", 404)
}

func TestDisconnectReplayAndStop(t *testing.T) {
	for _, stop := range []bool{false, true} {
		t.Run(fmt.Sprintf("stop=%v", stop), func(t *testing.T) {
			s, f := setup(t)
			call(t, s, "PUT", "/persona", `{"tone":"calm","prompt":"Speak softly."}`, 200)
			if got := call(t, s, "POST", "/chats", "{}", 201); !strings.Contains(got, `"mode":"goals"`) {
				t.Fatal(got)
			}
			srv := httptest.NewServer(s.handler())
			defer srv.Close()
			client := srv.Client()
			client.Timeout = 4 * time.Second
			resp, err := client.Post(srv.URL+"/api/rocky/chats/1/messages", "application/json", strings.NewReader(`{"text":"Hi"}`))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.Header.Get("Content-Type") != "text/event-stream" {
				t.Fatal(resp.Status)
			}
			var e api.RockyEvent
			scan := bufio.NewScanner(resp.Body)
			for scan.Scan() {
				data, ok := strings.CutPrefix(scan.Text(), "data: ")
				if !ok {
					continue
				}
				if strings.Contains(data, "internal reasoning") {
					t.Fatal(data)
				}
				if err := json.Unmarshal([]byte(data), &e); err != nil {
					t.Fatal(err)
				}
				if e.Type == "delta" {
					break
				}
			}
			if e.Type != "delta" || e.Text == nil || *e.Text != "Hello" {
				t.Fatalf("missing live delta: %v", scan.Err())
			}
			resp.Body.Close()
			req := <-f.requests
			if !strings.HasSuffix(fmt.Sprint(req.Messages[0].Content), "Speak softly.") {
				t.Fatal("missing persona")
			}
			call(t, s, "POST", "/chats/1/messages", `{"text":"duplicate"}`, 409)
			follow, err := client.Get(fmt.Sprintf("%s/api/rocky/chats/1/live?after=%d", srv.URL, e.Seq))
			if err != nil {
				t.Fatal(err)
			}
			defer follow.Body.Close()
			if stop {
				call(t, s, "POST", "/chats/1/stop", "{}", 204)
			} else {
				close(f.release)
			}
			b, err := io.ReadAll(follow.Body)
			if err != nil {
				t.Fatal(err)
			}
			events := string(b)
			if !strings.Contains(events, `"type":"done"`) || strings.Contains(events, `"type":"start"`) || strings.Contains(events, `"stopped":true`) != stop {
				t.Fatal(events)
			}
			if err := s.engine.Wait(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
			var tr api.RockyTranscript
			if err := json.Unmarshal([]byte(call(t, s, "GET", "/chats/1", "", 200)), &tr); err != nil {
				t.Fatal(err)
			}
			want := "Hello there"
			if stop {
				want = "Hello"
			}
			if tr.Running || len(tr.Messages) != 2 || tr.Messages[1].Text != want || (tr.Messages[1].Partial != nil && *tr.Messages[1].Partial) != stop {
				t.Fatalf("%+v", tr)
			}
			if got := call(t, s, "GET", "/chats/1/live", "", 200); !strings.Contains(got, `"type":"start"`) || !strings.Contains(got, `"type":"done"`) {
				t.Fatal(got)
			}
		})
	}
}
