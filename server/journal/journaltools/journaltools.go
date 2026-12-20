// Package journaltools gives Rocky the Journal's tools: reading days and
// searching, logging a mood at once with Undo, and proposing entry text
// that waits for the owner. Journal itself never imports agent.
package journaltools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/journal"
	"github.com/ajay-v11/erid/server/models/llm"
)

// Module names the Journal's Applier in the registry.
const Module = "journal"

// Moods are the dial's words, by value.
var Moods = []string{"Heavy", "Low", "Okay", "Good", "Bright"}

type Options struct {
	Zone *time.Location
	Now  func() time.Time
}

type pack struct {
	j    *journal.Service
	zone *time.Location
	now  func() time.Time
}

func (k pack) today() string { return k.now().In(k.zone).Format(time.DateOnly) }

// Register adds the Journal's tools and its Applier to r.
func Register(r *agent.Registry, j *journal.Service, o Options) error {
	if o.Zone == nil {
		o.Zone = time.UTC
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	k := pack{j: j, zone: o.Zone, now: o.Now}
	r.SetApplier(Module, applier{j})
	day := map[string]any{"type": "string", "description": "YYYY-MM-DD; default today"}
	obj := func(p map[string]any, req ...string) map[string]any {
		o := map[string]any{"type": "object", "properties": p}
		if len(req) > 0 {
			o["required"] = req
		}
		return o
	}
	tools := []agent.Tool{
		{Kind: agent.KindRead, Def: llm.Function{Name: "journal_day", Description: "One day's journal entry, mood and moments.",
			Parameters: obj(map[string]any{"day": day})}, Run: k.readDay},
		{Kind: agent.KindRead, Def: llm.Function{Name: "journal_days", Description: "Mood and a snippet for each day in a window. Default the last 7 days.",
			Parameters: obj(map[string]any{"from": day, "to": day})}, Run: k.readDays},
		{Kind: agent.KindRead, Def: llm.Function{Name: "journal_search", Description: "Find days whose entry or moments contain every word.",
			Parameters: obj(map[string]any{"q": map[string]any{"type": "string"}}, "q")}, Run: k.search},
		{Kind: agent.KindLog, Module: Module, Def: llm.Function{Name: "journal_log_mood", Description: "Log the owner's mood when they say how they feel. Applies at once with Undo.",
			Parameters: obj(map[string]any{
				"day":   day,
				"value": map[string]any{"type": "integer", "minimum": 0, "maximum": 4, "description": "0 Heavy, 1 Low, 2 Okay, 3 Good, 4 Bright"},
				"word":  map[string]any{"type": "string", "description": "their words, e.g. tired but good"},
			}, "value")}, Run: k.logMood},
		{Kind: agent.KindPropose, Module: Module, Def: llm.Function{Name: "journal_propose_entry", Description: "Propose text for the day's journal page, in the owner's voice. Added at the end unless replace is true.",
			Parameters: obj(map[string]any{
				"day": day, "text": map[string]any{"type": "string"},
				"replace": map[string]any{"type": "boolean", "description": "only when asked"},
			}, "text")}, Run: k.proposeEntry},
	}
	for _, t := range tools {
		if err := r.Register(t); err != nil {
			return err
		}
	}
	return nil
}

func args[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("arguments: %w", err)
	}
	return v, nil
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + " …"
}

func moodText(m *api.JournalMood) string {
	if m == nil {
		return "no mood"
	}
	s := "mood " + Moods[min(max(m.Value, 0), 4)]
	if m.Word != "" {
		s += " (" + m.Word + ")"
	}
	return s
}

func (k pack) readDay(ctx context.Context, c agent.ToolCall) (agent.Result, error) {
	a, err := args[struct {
		Day string `json:"day"`
	}](c.Args)
	if err != nil {
		return agent.Result{}, err
	}
	if a.Day == "" {
		a.Day = k.today()
	}
	d, err := k.j.Day(ctx, a.Day)
	if err != nil {
		return agent.Result{}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s\n", d.Day, moodText(d.Mood))
	if d.Entry == nil || strings.TrimSpace(d.Entry.Text) == "" {
		b.WriteString("No entry yet.\n")
	} else {
		b.WriteString("Entry:\n" + cut(d.Entry.Text, 3000) + "\n")
	}
	for _, m := range d.Moments {
		b.WriteString("Moment: " + cut(m.Text, 200))
		if m.PhotoId != nil {
			b.WriteString(" [photo]")
		}
		b.WriteString("\n")
	}
	return agent.Result{Text: b.String()}, nil
}

func (k pack) readDays(ctx context.Context, c agent.ToolCall) (agent.Result, error) {
	a, err := args[struct {
		From string `json:"from"`
		To   string `json:"to"`
	}](c.Args)
	if err != nil {
		return agent.Result{}, err
	}
	if a.To == "" {
		a.To = k.today()
	}
	if a.From == "" {
		to, err := time.Parse(time.DateOnly, a.To)
		if err != nil {
			return agent.Result{}, errors.New("to must be YYYY-MM-DD")
		}
		a.From = to.AddDate(0, 0, -6).Format(time.DateOnly)
	}
	days, err := k.j.Days(ctx, a.From, a.To)
	if err != nil {
		return agent.Result{}, err
	}
	if len(days) == 0 {
		return agent.Result{Text: fmt.Sprintf("Nothing written %s → %s.", a.From, a.To)}, nil
	}
	var b strings.Builder
	for _, d := range days {
		fmt.Fprintf(&b, "%s · %s", d.Day, moodText(d.Mood))
		if d.HasEntry {
			b.WriteString(" · " + cut(d.Snippet, 160))
		}
		if d.MomentCount > 0 {
			fmt.Fprintf(&b, " · %d moments", d.MomentCount)
		}
		b.WriteString("\n")
	}
	return agent.Result{Text: b.String()}, nil
}

func (k pack) search(ctx context.Context, c agent.ToolCall) (agent.Result, error) {
	a, err := args[struct {
		Q string `json:"q"`
	}](c.Args)
	if err != nil {
		return agent.Result{}, err
	}
	hits, err := k.j.Search(ctx, a.Q)
	if err != nil {
		return agent.Result{}, err
	}
	if len(hits) == 0 {
		return agent.Result{Text: "No days match."}, nil
	}
	var b strings.Builder
	for _, h := range hits {
		var s strings.Builder
		for _, p := range h.Snippet {
			s.WriteString(p.Text)
		}
		fmt.Fprintf(&b, "%s · %s\n", h.Day, cut(s.String(), 200))
	}
	return agent.Result{Text: b.String()}, nil
}

func (k pack) logMood(_ context.Context, c agent.ToolCall) (agent.Result, error) {
	a, err := args[struct {
		Day   string `json:"day"`
		Value *int   `json:"value"`
		Word  string `json:"word"`
	}](c.Args)
	if err != nil {
		return agent.Result{}, err
	}
	if a.Value == nil || *a.Value < 0 || *a.Value > 4 {
		return agent.Result{}, errors.New("value must be 0 to 4")
	}
	if a.Day == "" {
		a.Day = k.today()
	}
	ops, _ := json.Marshal([]journal.Op{{Op: "mood.set", Day: a.Day, Value: a.Value, Word: strings.TrimSpace(a.Word)}})
	return agent.Result{Ops: ops, Title: "Mood: " + Moods[*a.Value]}, nil
}

func (k pack) proposeEntry(_ context.Context, c agent.ToolCall) (agent.Result, error) {
	a, err := args[struct {
		Day     string `json:"day"`
		Text    string `json:"text"`
		Replace bool   `json:"replace"`
	}](c.Args)
	if err != nil {
		return agent.Result{}, err
	}
	if strings.TrimSpace(a.Text) == "" {
		return agent.Result{}, errors.New("text is required")
	}
	if a.Day == "" {
		a.Day = k.today()
	}
	op := "entry.append"
	if a.Replace {
		op = "entry.set"
	}
	ops, _ := json.Marshal([]journal.Op{{Op: op, Day: a.Day, Text: a.Text}})
	title := "A line for today's page"
	if a.Day != k.today() {
		title = "A line for " + shortDay(a.Day)
	}
	return agent.Result{Ops: ops, Title: title}, nil
}

func shortDay(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return d.Format("Mon 2 Jan")
}

// Brief is the Journal's line in the Goals brief: today's mood and whether
// today's page is written.
func Brief(ctx context.Context, j *journal.Service, zone *time.Location, now time.Time) (string, error) {
	day := now.In(zone).Format(time.DateOnly)
	d, err := j.Day(ctx, day)
	if err != nil {
		return "", err
	}
	page := "not written"
	if d.Entry != nil && strings.TrimSpace(d.Entry.Text) != "" {
		page = fmt.Sprintf("%d words", len(strings.Fields(d.Entry.Text)))
	}
	return fmt.Sprintf("Journal today: %s; page %s.\n", moodText(d.Mood), page), nil
}

// ---- the Applier ----

type applier struct{ j *journal.Service }

type undoPayload struct {
	Undo  []journal.Op        `json:"undo"`
	After journal.Fingerprint `json:"after"`
}

func decode(raw json.RawMessage) ([]journal.Op, error) {
	var ops []journal.Op
	if err := json.Unmarshal(raw, &ops); err != nil {
		return nil, agent.Refused("ops must be a list of journal ops: %v", err)
	}
	for _, op := range ops {
		if op.Op == "restore" || len(op.State) > 0 {
			return nil, agent.Refused("restore ops are only for undo")
		}
	}
	return ops, nil
}

func (a applier) Preview(ctx context.Context, raw json.RawMessage) (agent.Preview, error) {
	ops, err := decode(raw)
	if err != nil {
		return agent.Preview{}, err
	}
	pv, err := a.j.Preview(ctx, ops)
	if err != nil {
		return agent.Preview{}, err
	}
	if !pv.OK {
		if pv.Error == nil {
			return agent.Preview{}, agent.Refused("the journal refused this change")
		}
		return agent.Preview{}, agent.Refused("op %d (%s): %s", pv.Error.Index, pv.Error.Op, pv.Error.Message)
	}
	card := api.RockyCard{Lines: []api.RockyCardLine{}, Pace: []api.RockyPace{}, Checks: []string{}}
	var parts []string
	for _, op := range ops {
		day := op.Day
		card.Day = &day
		switch op.Op {
		case "mood.set":
			word := Moods[*op.Value]
			card.Mood = &api.RockyMood{Value: *op.Value, Word: op.Word}
			l := api.RockyCardLine{Title: word, Change: ptr("mood"), Day: &day}
			if op.Word != "" {
				l.Meta = ptr(op.Word)
			}
			card.Lines = append(card.Lines, l)
			parts = append(parts, fmt.Sprintf("mood %s on %s", word, day))
		case "entry.append", "entry.set":
			text := op.Text
			card.Text = &text
			words := len(strings.Fields(text))
			ch := "added at the end"
			if op.Op == "entry.set" {
				ch = "replaces the entry"
				card.Checks = append(card.Checks, "replaces what is on the page")
			}
			card.Lines = append(card.Lines, api.RockyCardLine{Title: fmt.Sprintf("%d words", words), Change: &ch, Day: &day})
			parts = append(parts, fmt.Sprintf("%d words %s on %s", words, ch, day))
		}
	}
	fp, _ := json.Marshal(pv.Base)
	detail, _ := json.Marshal(card)
	return agent.Preview{Summary: strings.Join(parts, "; "), Detail: detail, Fingerprint: string(fp), CanUndo: true}, nil
}

func (a applier) Apply(ctx context.Context, raw json.RawMessage, fingerprint string) (agent.Applied, error) {
	ops, err := decode(raw)
	if err != nil {
		return agent.Applied{}, err
	}
	var base journal.Fingerprint
	if fingerprint != "" {
		if err := json.Unmarshal([]byte(fingerprint), &base); err != nil {
			return agent.Applied{}, errors.New("bad fingerprint")
		}
	}
	res, err := a.j.Apply(ctx, ops, base)
	var opErr *journal.OpError
	switch {
	case errors.Is(err, journal.ErrStale):
		return agent.Applied{}, fmt.Errorf("%w", agent.ErrStale)
	case errors.As(err, &opErr):
		return agent.Applied{}, agent.Refused("op %d (%s): %s", opErr.Index, opErr.Op, opErr.Message)
	case err != nil:
		return agent.Applied{}, err
	}
	undo, err := json.Marshal(undoPayload{Undo: res.Undo, After: res.After})
	return agent.Applied{Undo: undo, CanUndo: true}, err
}

func (a applier) Undo(ctx context.Context, raw json.RawMessage) error {
	var u undoPayload
	if err := json.Unmarshal(raw, &u); err != nil {
		return err
	}
	err := a.j.Undo(ctx, u.Undo, u.After)
	if errors.Is(err, journal.ErrStale) {
		return fmt.Errorf("%w", agent.ErrStale)
	}
	return err
}

func ptr[T any](v T) *T { return &v }
