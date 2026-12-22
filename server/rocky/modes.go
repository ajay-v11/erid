package rocky

import (
	"context"
	"strings"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/journal/journaltools"
	"github.com/ajay-v11/erid/server/plans/planstools"
)

// The prompt is three fixed blocks: Erid, then the mode, then the persona
// the owner wrote, last. They change only when the owner changes the mode
// or the persona, so providers can cache them with the history. What
// changes every turn (the time, today's plan) is the brief, which goes
// with the newest message instead (agent.TurnConfig.Brief).

const eridBlock = `You are Rocky, the companion inside Erid, the owner's personal app for goals, plans and a journal. Dates are the owner's local dates (YYYY-MM-DD). Weeks run Monday to Sunday (YYYY-Www). Keep replies short.`

const goalsBlock = `Mode: Goals. You can read and change the owner's plans and journal with tools.
- Use the brief and the read tools to find IDs. Never invent an ID.
- Logs (plans_log_done, plans_log_skip, plans_tick_roadmap, journal_log_mood) apply at once with Undo. Use them only for what the owner says happened.
- Everything else is a proposal: the owner sees a card and decides. Nothing changes until they apply it. Say what you propose in a line or two; the card shows the details.
- A new proposal of the same kind replaces the pending one.
- When the owner says no to a pending card, call close_proposal; only then say it's closed.
- Month targets lock and can't be undone. A phase can't be undone once it starts. Say so when you propose them.
- If a tool returns an error, fix the call or ask one question.`

const generalBlock = `Mode: General. Talk about anything. You can glance at today's plan, recent progress and recent journal days, but you can't change plans or the journal here. If the owner asks for a change, say it needs Goals mode and offer to switch (in the chat header).`

func chatMode(c agent.Chat) api.RockyMode {
	if c.Mode == string(api.General) {
		return api.General
	}
	return api.Goals
}

// generalTools are the reads General mode keeps. No logs, no proposals.
var generalTools = map[string]bool{"plans_today": true, "plans_progress": true, "journal_days": true}

// tools lists the registry tools a mode offers.
func (s *Service) tools(mode api.RockyMode) []string {
	var out []string
	for _, name := range s.engine.Registry().Names() {
		if mode == api.Goals || generalTools[name] {
			out = append(out, name)
		}
	}
	return out
}

func system(mode api.RockyMode, persona string) string {
	block := goalsBlock
	if mode == api.General {
		block = generalBlock
	}
	return eridBlock + "\n\n" + block + "\n\n" + persona
}

// brief is this turn's fresh context. A module that fails to answer is
// left out rather than failing the message.
func (s *Service) brief(ctx context.Context, mode api.RockyMode) string {
	now := s.now()
	if mode == api.General || s.plans == nil {
		return "Now: " + now.In(s.zone).Format("Mon 2 Jan 2006 15:04") + " (" + s.zone.String() + ")."
	}
	var b strings.Builder
	b.WriteString("Brief (fresh this turn):\n")
	if text, err := planstools.Brief(ctx, s.plans, s.zone, now); err == nil {
		b.WriteString(text)
	} else {
		s.log.Error("rocky: planning brief failed", "err", err)
		b.WriteString("Now: " + now.In(s.zone).Format("Mon 2 Jan 2006 15:04") + ".\n")
	}
	if s.journal != nil {
		if text, err := journaltools.Brief(ctx, s.journal, s.zone, now); err == nil {
			b.WriteString(text)
		}
	}
	return strings.TrimSpace(b.String())
}
