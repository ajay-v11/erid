package journal_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/journal"
)

type saved struct {
	UpdatedAt int64   `json:"updated_at"`
	Text      *string `json:"text"`
}

func (h *harness) save(text string, base int64, status int) saved {
	h.t.Helper()
	body, _ := json.Marshal(map[string]any{"text": text, "base_updated_at": base})
	return decode[saved](h.t, h.do("PUT", today+"/entry", string(body), status))
}

func (h *harness) entry() string {
	h.t.Helper()
	got := decode[api.JournalDay](h.t, h.do("GET", today, "", 200))
	if got.Entry == nil {
		return ""
	}
	return got.Entry.Text
}

// An editor that loaded the day before Rocky appended keeps autosaving its
// stale draft; the append must survive, and a deletion after seeing it holds.
func TestAppendSurvivesStaleAutosave(t *testing.T) {
	h := newHarness(t, true)
	loaded := h.save("Morning walk.", 0, 200)
	h.now = h.now.Add(time.Second)

	appended, err := h.journal.AppendEntry(t.Context(), day, "Rocky: you finished the graph set.")
	if err != nil || appended.Text != "Morning walk.\n\nRocky: you finished the graph set." || appended.UpdatedAt <= loaded.UpdatedAt {
		t.Fatalf("append: %+v %v", appended, err)
	}

	// The editor still has the old text and base, and the owner types more.
	stale := h.save("Morning walk. Then tea.", loaded.UpdatedAt, 200)
	want := "Morning walk. Then tea.\n\nRocky: you finished the graph set."
	if stale.Text == nil || *stale.Text != want || h.entry() != want {
		t.Fatalf("stale save lost the append: %+v / %q", stale, h.entry())
	}
	// A queued save from the same stale draft still keeps it.
	queued := h.save("Morning walk. Then tea and toast.", loaded.UpdatedAt, 200)
	if queued.Text == nil || h.entry() != "Morning walk. Then tea and toast.\n\nRocky: you finished the graph set." {
		t.Fatalf("queued save: %+v / %q", queued, h.entry())
	}
	// Once the editor has the merged text, deleting the paragraph sticks.
	h.now = h.now.Add(time.Second)
	cut := h.save("Morning walk.", queued.UpdatedAt, 200)
	if cut.Text != nil || h.entry() != "Morning walk." {
		t.Fatalf("deliberate deletion was undone: %+v / %q", cut, h.entry())
	}
	if later := h.save("Later edit.", loaded.UpdatedAt, 200); later.Text != nil || h.entry() != "Later edit." {
		t.Fatal("a stale save brought back a deleted paragraph")
	}
	// Saves without a base are last-write-wins, as before.
	h.save("Plain.", 0, 200)
	h.do("PUT", today+"/entry", `{"text":"Plain again."}`, 200)
	if h.entry() != "Plain again." {
		t.Fatalf("no-base save: %q", h.entry())
	}
}

func TestAppendCreatesEntryInSameSecond(t *testing.T) {
	h := newHarness(t, true)
	first, err := h.journal.AppendEntry(t.Context(), day, "One.")
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.journal.AppendEntry(t.Context(), day, "Two.")
	if err != nil || second.Text != "One.\n\nTwo." || second.UpdatedAt <= first.UpdatedAt {
		t.Fatalf("second append: %+v %v", second, err)
	}
	// An empty editor that saves later with no base of its own keeps both.
	got := h.save("Typed.", 0, 200)
	if got.Text == nil || h.entry() != "Typed.\n\nOne.\n\nTwo." {
		t.Fatalf("empty-editor save: %+v %q", got, h.entry())
	}
	if _, err := h.journal.AppendEntry(t.Context(), day, "  "); !errors.Is(err, journal.ErrInvalid) {
		t.Fatalf("blank append: %v", err)
	}
}

func TestTypedJournalReads(t *testing.T) {
	h := newHarness(t, true)
	ctx := t.Context()
	if _, err := h.journal.SetEntry(ctx, day, "Walked by the lake.\nSecond line.", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.journal.SetMood(ctx, day, 3, "calm"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.journal.SetMood(ctx, day, 9, ""); !errors.Is(err, journal.ErrInvalid) {
		t.Fatalf("bad mood: %v", err)
	}
	d, err := h.journal.Day(ctx, day)
	if err != nil || d.Entry == nil || d.Mood == nil || d.Mood.Word != "calm" {
		t.Fatalf("Day: %+v %v", d, err)
	}
	days, err := h.journal.Days(ctx, "2026-12-01", "2026-12-31")
	if err != nil || len(days) != 1 || days[0].Snippet != "Walked by the lake. Second line." || days[0].Mood.Value != 3 {
		t.Fatalf("Days: %+v %v", days, err)
	}
	hits, err := h.journal.Search(ctx, "lak")
	if err != nil || len(hits) != 1 || hits[0].Day != day {
		t.Fatalf("Search: %+v %v", hits, err)
	}
	if _, err := h.journal.Day(ctx, "2026-02-30"); !errors.Is(err, journal.ErrInvalid) {
		t.Fatalf("bad day: %v", err)
	}
}

func TestJournalOps(t *testing.T) {
	h := newHarness(t, true)
	ctx := t.Context()
	h.save("Before.", 0, 200)
	before := h.do("GET", today, "", 200).Body.String()
	var ops []journal.Op
	if err := json.Unmarshal([]byte(fmt.Sprintf(`[{"op":"entry.append","day":%q,"text":"Rocky's note."},
		{"op":"mood.set","day":%q,"value":4,"word":"bright"}]`, day, day)), &ops); err != nil {
		t.Fatal(err)
	}
	preview, err := h.journal.Preview(ctx, ops)
	if err != nil || !preview.OK || len(preview.Changes) != 1 || preview.Changes[0].After.Text != "Before.\n\nRocky's note." ||
		preview.Changes[0].MoodBefore != nil || preview.Changes[0].MoodAfter.Value != 4 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if got := h.do("GET", today, "", 200).Body.String(); got != before {
		t.Fatalf("preview wrote: %s", got)
	}
	h.now = h.now.Add(time.Second)
	h.save("Before, edited.", 0, 200)
	if _, err := h.journal.Apply(ctx, ops, preview.Base); !errors.Is(err, journal.ErrStale) {
		t.Fatalf("stale apply: %v", err)
	}
	preview, _ = h.journal.Preview(ctx, ops)
	res, err := h.journal.Apply(ctx, ops, preview.Base)
	if err != nil || h.entry() != "Before, edited.\n\nRocky's note." {
		t.Fatalf("apply: %+v %v %q", res, err, h.entry())
	}
	raw, _ := json.Marshal(res)
	var stored journal.Result
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(time.Second)
	if err := h.journal.Undo(ctx, stored.Undo, stored.After); err != nil {
		t.Fatal(err)
	}
	got := decode[api.JournalDay](t, h.do("GET", today, "", 200))
	if got.Entry.Text != "Before, edited." || got.Mood != nil {
		t.Fatalf("undo: %+v", got)
	}
	// The undone append is gone for good: a stale editor doesn't bring it back.
	if s := h.save("Before, edited. More.", 1, 200); s.Text != nil {
		t.Fatalf("undone append came back: %q", *s.Text)
	}
	if err := h.journal.Undo(ctx, stored.Undo, stored.After); !errors.Is(err, journal.ErrStale) {
		t.Fatalf("second undo: %v", err)
	}
	bad := []journal.Op{{Op: "mood.set", Day: day}}
	if _, err := h.journal.Apply(ctx, bad, journal.Fingerprint{}); err == nil {
		t.Fatal("mood without a value applied")
	}
	if !reflect.DeepEqual(got.Moments, []api.JournalMoment{}) {
		t.Fatalf("moments: %+v", got.Moments)
	}
}

// A stale draft that already has the appended words inside a longer line,
// or the same line from before, still gets the appended paragraph back.
func TestAppendMergeIsExact(t *testing.T) {
	h := newHarness(t, true)
	loaded := h.save("Ran 5k today.", 0, 200)
	h.now = h.now.Add(time.Second)
	if _, err := h.journal.AppendEntry(t.Context(), day, "Ran 5k"); err != nil {
		t.Fatal(err)
	}
	want := "Ran 5k today. Felt good.\n\nRan 5k"
	if got := h.save("Ran 5k today. Felt good.", loaded.UpdatedAt, 200); got.Text == nil || h.entry() != want {
		t.Fatalf("append inside a longer line was dropped: %+v / %q", got, h.entry())
	}
	// Re-saving the merged text from the same stale base adds no copy.
	if got := h.save(want, loaded.UpdatedAt, 200); got.Text != nil || h.entry() != want {
		t.Fatalf("merged re-save: %+v / %q", got, h.entry())
	}

	h.now = h.now.Add(time.Second)
	loaded = h.save("Tea.", 0, 200)
	h.now = h.now.Add(time.Second)
	if _, err := h.journal.AppendEntry(t.Context(), day, "Tea."); err != nil {
		t.Fatal(err)
	}
	if got := h.save("Tea.", loaded.UpdatedAt, 200); got.Text == nil || h.entry() != "Tea.\n\nTea." {
		t.Fatalf("same paragraph from before: %+v / %q", got, h.entry())
	}
}

// Pruning month-old appends on one day doesn't make another day stale.
func TestAppendPruneKeepsOtherDaysFresh(t *testing.T) {
	h := newHarness(t, true)
	ctx := t.Context()
	if _, err := h.journal.AppendEntry(ctx, "2026-11-01", "Old note."); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(31 * 24 * time.Hour)
	ops := []journal.Op{{Op: "mood.set", Day: "2026-11-01", Value: new(int), Word: "late"}}
	preview, err := h.journal.Preview(ctx, ops)
	if err != nil || !preview.OK {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if _, err := h.journal.AppendEntry(ctx, "2027-01-11", "New note."); err != nil {
		t.Fatal(err)
	}
	res, err := h.journal.Apply(ctx, ops, preview.Base)
	if err != nil {
		t.Fatalf("apply after an unrelated prune: %v", err)
	}
	if _, err := h.journal.AppendEntry(ctx, "2027-01-12", "Another."); err != nil {
		t.Fatal(err)
	}
	if err := h.journal.Undo(ctx, res.Undo, res.After); err != nil {
		t.Fatalf("undo after an unrelated append: %v", err)
	}
}
