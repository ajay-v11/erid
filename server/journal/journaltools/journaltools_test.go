package journaltools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/journal"
)

func TestJournalTools(t *testing.T) {
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if err := core.Migrate(ctx, db, journal.Migrations()); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 12, 16, 21, 0, 0, 0, time.UTC) }
	j, err := journal.New(db, journal.Options{DataDir: dir, Timezone: time.UTC, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.SetEntry(ctx, "2026-12-15", "A long walk by the lake.", nil); err != nil {
		t.Fatal(err)
	}
	r := agent.NewRegistry()
	if err := Register(r, j, Options{Zone: time.UTC, Now: now}); err != nil {
		t.Fatal(err)
	}
	run := func(name, args string) (agent.Result, error) {
		tool, _ := r.Tool(name)
		return tool.Run(context.Background(), agent.ToolCall{Name: name, Args: json.RawMessage(args)})
	}
	if res, _ := run("journal_days", "{}"); !strings.Contains(res.Text, "2026-12-15 · no mood · A long walk") {
		t.Fatal(res.Text)
	}
	if res, _ := run("journal_search", `{"q":"lake"}`); !strings.Contains(res.Text, "2026-12-15") {
		t.Fatal(res.Text)
	}
	if res, _ := run("journal_day", `{"day":"2026-12-15"}`); !strings.Contains(res.Text, "Entry:\nA long walk") {
		t.Fatal(res.Text)
	}

	a, _ := r.Applier(Module)
	mood, err := run("journal_log_mood", `{"value":3,"word":"tired but good"}`)
	if err != nil || mood.Title != "Mood: Good" {
		t.Fatalf("%+v %v", mood, err)
	}
	if _, err := run("journal_log_mood", `{"value":7}`); err == nil {
		t.Fatal("a mood is 0 to 4")
	}
	pv, err := a.Preview(ctx, mood.Ops)
	if err != nil || pv.Summary != "mood Good on 2026-12-16" {
		t.Fatalf("%+v %v", pv, err)
	}
	applied, err := a.Apply(ctx, mood.Ops, pv.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := j.Day(ctx, "2026-12-16"); d.Mood == nil || d.Mood.Word != "tired but good" {
		t.Fatalf("%+v", d.Mood)
	}
	if b, _ := Brief(ctx, j, time.UTC, now()); b != "Journal today: mood Good (tired but good); page not written.\n" {
		t.Fatalf("brief %q", b)
	}
	if err := a.Undo(ctx, applied.Undo); err != nil {
		t.Fatal(err)
	}
	if d, _ := j.Day(ctx, "2026-12-16"); d.Mood != nil {
		t.Fatal("mood not undone")
	}

	entry, _ := run("journal_propose_entry", `{"text":"Two graph problems before dinner."}`)
	pv, err = a.Preview(ctx, entry.Ops)
	if err != nil || !strings.Contains(string(pv.Detail), `"text":"Two graph problems before dinner."`) {
		t.Fatalf("%+v %v", pv, err)
	}
	if d, _ := j.Day(ctx, "2026-12-16"); d.Entry != nil {
		t.Fatal("a preview writes nothing")
	}
	var refused *agent.RefusedError
	if _, err := a.Preview(ctx, json.RawMessage(`[{"op":"restore","state":[{"day":"2026-12-16"}]}]`)); err == nil || !asRefused(err, &refused) {
		t.Fatalf("restore from outside: %v", err)
	}
}

func asRefused(err error, target **agent.RefusedError) bool {
	r, ok := err.(*agent.RefusedError)
	*target = r
	return ok
}
