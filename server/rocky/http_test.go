package rocky

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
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
	s, err := New(db, dir, time.UTC, &models.Service{}, nil, Modules{})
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

// Shutting the server down mid-reply must not wait on the open stream:
// the turn stops, its partial reply is saved, the stream ends with done.
func TestShutdownDuringStream(t *testing.T) {
	s, _ := setup(t)
	call(t, s, "POST", "/chats", "{}", 201)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s.handler()}
	srv.RegisterOnShutdown(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	go srv.Serve(ln)
	resp, err := http.Post("http://"+ln.Addr().String()+"/api/rocky/chats/1/messages", "application/json", strings.NewReader(`{"text":"Hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(line, `"type":"delta"`) {
			break
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v after %v", err, time.Since(start))
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("shutdown took %v", d)
	}
	rest, _ := io.ReadAll(r)
	if !strings.Contains(string(rest), `"type":"done"`) {
		t.Fatalf("stream ended without done: %s", rest)
	}
	var tr api.RockyTranscript
	if err := json.Unmarshal([]byte(call(t, s, "GET", "/chats/1", "", 200)), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.Running || len(tr.Messages) != 2 || tr.Messages[1].Text != "Hello" || tr.Messages[1].Partial == nil || !*tr.Messages[1].Partial {
		t.Fatalf("%+v", tr)
	}
}

// A cursor from an earlier boot is ignored: the whole latest turn replays,
// stamped with the current epoch, so the client knows to reload.
func TestStaleEpochReplaysTurn(t *testing.T) {
	s, f := setup(t)
	call(t, s, "POST", "/chats", "{}", 201)
	close(f.release)
	call(t, s, "POST", "/chats/1/messages", `{"text":"Hi"}`, 200)
	got := call(t, s, "GET", "/chats/1/live?after=999&epoch="+s.epoch, "", 200)
	if strings.Contains(got, "data:") {
		t.Fatal(got)
	}
	got = call(t, s, "GET", "/chats/1/live?after=999&epoch=old", "", 200)
	if !strings.Contains(got, `"type":"start"`) || !strings.Contains(got, `"epoch":"`+s.epoch+`"`) {
		t.Fatal(got)
	}
}

func TestFailureStatus(t *testing.T) {
	s, _ := setup(t)
	for err, want := range map[error]int{
		fmt.Errorf("chat is in the trash: %w", agent.ErrState): 404,
		agent.ErrBusy:            409,
		off:                      503,
		fmt.Errorf("db: locked"): 500,
	} {
		w := httptest.NewRecorder()
		s.failure(w, httptest.NewRequest("POST", "/api/rocky/chats/1/messages", nil), "POST /chats/{id}/messages", err)
		if w.Code != want {
			t.Fatalf("%v: %d, want %d", err, w.Code, want)
		}
	}
}

func TestRenameTrashRestoreDelete(t *testing.T) {
	s, f := setup(t)
	ctx := t.Context()
	if got := call(t, s, "GET", "/status", "", 200); !strings.Contains(got, fmt.Sprintf(`"context_limit":%d`, ContextLimit)) {
		t.Fatal(got)
	}
	call(t, s, "POST", "/chats", "{}", 201)
	call(t, s, "POST", "/chats", `{"mode":"general"}`, 201)
	// A message and its reply count; the hidden ones don't.
	if _, err := s.engine.Store().AddMessages(ctx, 1,
		agent.Message{Role: "user", Text: "hi"}, agent.Message{Role: "assistant", Text: "hello"},
		agent.Message{Role: "tool", Text: "{}", Hidden: true}); err != nil {
		t.Fatal(err)
	}
	var list []api.RockyChat
	_ = json.Unmarshal([]byte(call(t, s, "GET", "/chats", "", 200)), &list)
	// Newest first by the millisecond, so the order of these two can vary.
	slices.SortFunc(list, func(a, b api.RockyChat) int { return cmp.Compare(b.Id, a.Id) })
	if len(list) != 2 || list[1].Id != 1 || list[1].Messages == nil || *list[1].Messages != 2 || list[0].Messages != nil {
		t.Fatalf("list %+v", list)
	}

	call(t, s, "PATCH", "/chats/1", `{}`, 400)
	call(t, s, "PATCH", "/chats/1", `{"title":"   "}`, 400)
	call(t, s, "PATCH", "/chats/1", fmt.Sprintf(`{"title":%q}`, strings.Repeat("a", 121)), 400)
	var c api.RockyChat
	_ = json.Unmarshal([]byte(call(t, s, "PATCH", "/chats/1", `{"title":"  Evening   check-in "}`, 200)), &c)
	if c.Title != "Evening check-in" || c.Mode != api.Goals {
		t.Fatalf("rename %+v", c)
	}
	_ = json.Unmarshal([]byte(call(t, s, "PATCH", "/chats/1", `{"title":"Gym","mode":"general"}`, 200)), &c)
	if c.Title != "Gym" || c.Mode != api.General {
		t.Fatalf("patch %+v", c)
	}

	// Trash stops a running reply first.
	w := httptest.NewRecorder()
	go s.handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/rocky/chats/1/messages", strings.NewReader(`{"text":"go"}`)))
	<-f.requests
	call(t, s, "DELETE", "/chats/1", "", 204)
	if s.engine.Running(1) {
		t.Fatal("trash left the reply running")
	}
	call(t, s, "DELETE", "/chats/1", "", 404)
	call(t, s, "GET", "/chats/1", "", 404)
	call(t, s, "PATCH", "/chats/1", `{"title":"x"}`, 404)
	call(t, s, "DELETE", "/trash/2", "", 404) // not in the trash
	call(t, s, "POST", "/chats/2/restore", "{}", 404)
	_ = json.Unmarshal([]byte(call(t, s, "GET", "/chats", "", 200)), &list)
	if len(list) != 1 || list[0].Id != 2 {
		t.Fatalf("list after trash %+v", list)
	}
	_ = json.Unmarshal([]byte(call(t, s, "GET", "/trash", "", 200)), &list)
	if len(list) != 1 || list[0].Id != 1 || list[0].TrashedAt == nil || list[0].Messages == nil {
		t.Fatalf("trash %+v", list)
	}

	_ = json.Unmarshal([]byte(call(t, s, "POST", "/chats/1/restore", "{}", 200)), &c)
	if c.Id != 1 || c.TrashedAt != nil {
		t.Fatalf("restore %+v", c)
	}
	call(t, s, "GET", "/chats/1", "", 200)
	if got := call(t, s, "GET", "/trash", "", 200); strings.TrimSpace(got) != "[]" {
		t.Fatal(got)
	}

	// Delete forever, one and then all.
	call(t, s, "DELETE", "/chats/1", "", 204)
	call(t, s, "DELETE", "/trash/1", "", 204)
	if _, err := s.engine.Store().Chat(ctx, 1); err == nil {
		t.Fatal("deleted chat is still there")
	}
	call(t, s, "DELETE", "/trash/1", "", 404)
	call(t, s, "POST", "/chats", "{}", 201)
	call(t, s, "DELETE", "/chats/2", "", 204)
	call(t, s, "DELETE", "/chats/3", "", 204)
	call(t, s, "DELETE", "/trash", "", 204)
	for _, path := range []string{"/trash", "/chats"} {
		if got := call(t, s, "GET", path, "", 200); strings.TrimSpace(got) != "[]" {
			t.Fatalf("%s %s", path, got)
		}
	}
}
