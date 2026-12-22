// Package rocky connects the main companion to the chat engine.
package rocky

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/journal"
	"github.com/ajay-v11/erid/server/journal/journaltools"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/plans"
	"github.com/ajay-v11/erid/server/plans/planstools"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Migrations() core.Migrations {
	sub, _ := fs.Sub(migrations, "migrations")
	return core.Migrations{Module: "rocky", FS: sub}
}

const profile = "main"
const warm = "You are Rocky, my personal agent. You know my goals, my week and how I have been feeling. Talk like a warm friend who is also a good coach: brief, a little playful, never preachy. Celebrate small wins without fuss. When plans slip, do not scold. Propose one clear fix and let me decide. Ask one question at a time. Never move anything until I tap approve."

type Service struct {
	db        *sql.DB
	engine    *agent.Engine
	zone      *time.Location
	client    func(context.Context) (agent.LLM, error)
	catalogue func(context.Context) ([]models.Model, error)
	log       *slog.Logger
	now       func() time.Time
	plans     *plans.Service   // nil: no planning tools
	journal   *journal.Service // nil: no journal tools

	// epoch names this run of the server. Event seq restarts at 1 on every
	// boot, so a client holding an old cursor must see that and reload.
	epoch   string
	closing chan struct{} // closed once shutdown has stopped every turn
	once    sync.Once
}

// Modules are the services Rocky's tools read and change. Either may be
// nil: Rocky then simply has no tools for it.
type Modules struct {
	Plans   *plans.Service
	Journal *journal.Service
	Now     func() time.Time // the clock for the brief and tool defaults
}

// HistoryCap keeps each call near 8k input tokens: under 4k for the
// prompt, the brief and the tool list, the rest for the conversation.
const HistoryCap = 4000

// ContextLimit is what a call aims to stay near, all in: the history cap
// plus the prompt, tools and brief. The context bar measures against it.
const ContextLimit = 8000

func New(db *sql.DB, dir string, zone *time.Location, m *models.Service, log *slog.Logger, mods Modules) (*Service, error) {
	if m == nil {
		return nil, nil
	}
	if log == nil {
		log = slog.Default()
	}
	if mods.Now == nil {
		mods.Now = time.Now
	}
	store, err := agent.NewSQLiteStore(db, filepath.Join(dir, "attachments"), nil)
	if err != nil {
		return nil, err
	}
	reg := agent.NewRegistry()
	if mods.Plans != nil {
		if err := planstools.Register(reg, mods.Plans, planstools.Options{Zone: zone, Now: mods.Now}); err != nil {
			return nil, err
		}
	}
	if mods.Journal != nil {
		if err := journaltools.Register(reg, mods.Journal, journaltools.Options{Zone: zone, Now: mods.Now}); err != nil {
			return nil, err
		}
	}
	engine, err := agent.New(agent.Options{Store: store, Registry: reg, Log: log, HistoryCap: HistoryCap})
	if err != nil {
		return nil, err
	}
	if err := reg.Register(closeTool(engine)); err != nil {
		return nil, err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &Service{db: db, engine: engine, zone: zone, catalogue: m.Models, log: log,
		now: mods.Now, plans: mods.Plans, journal: mods.Journal,
		epoch: hex.EncodeToString(b), closing: make(chan struct{}),
		client: func(ctx context.Context) (agent.LLM, error) { return m.Client(ctx, profile) }}, nil
}

// Shutdown stops every running turn, waits for partial replies to be saved
// (their done events reach open streams), then ends every open stream. Run
// it when the HTTP server starts shutting down, so streams don't hold the
// server open. It is safe to call more than once.
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	err := s.engine.Shutdown(ctx)
	s.once.Do(func() { close(s.closing) })
	return err
}

func (s *Service) persona(ctx context.Context) (api.RockyPersona, error) {
	var p api.RockyPersona
	err := s.db.QueryRowContext(ctx, "SELECT tone,prompt FROM rocky_persona WHERE id=1").Scan(&p.Tone, &p.Prompt)
	if errors.Is(err, sql.ErrNoRows) {
		return api.RockyPersona{Tone: "warm", Prompt: warm}, nil
	}
	return p, err
}

func publicModel(m models.Model) api.RockyModel {
	name := m.Name
	if name == "" {
		name = m.Model
	}
	return api.RockyModel{Id: m.ID, Name: name, Provider: m.ProviderName, Vision: m.Vision, Tools: m.Tools}
}

func publicChat(c agent.Chat) api.RockyChat {
	out := api.RockyChat{Id: c.ID, Title: c.Title, Mode: chatMode(c), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, TrashedAt: c.TrashedAt}
	if c.Messages > 0 {
		out.Messages = &c.Messages
	}
	return out
}

// withTurnCosts adds the cost of a turn's hidden tool rounds to its visible
// reply, so the reply shows what the whole turn cost. A round billed in
// another currency (a fallback mid-turn) is left out; usage still has it.
func withTurnCosts(rows []agent.Message) []agent.Message {
	out := slices.Clone(rows)
	hidden := map[string]float64{}
	for i := range out {
		m := &out[i]
		switch {
		case m.Role == "user":
			clear(hidden)
		case m.Role != "assistant":
		case m.Hidden:
			if m.Cost > 0 {
				hidden[m.Currency] += m.Cost
			}
		default:
			if m.Currency == "" && len(hidden) == 1 { // a note without a model call
				for c := range hidden {
					m.Currency = c
				}
			}
			m.Cost += hidden[m.Currency]
			clear(hidden)
		}
	}
	return out
}

// Never forward provider errors, hidden tool exchanges or native blocks.
func publicMessage(m agent.Message) api.RockyMessage {
	out := api.RockyMessage{Id: m.ID, Role: m.Role, Text: m.Display(), CreatedAt: m.CreatedAt}
	if m.Partial {
		out.Partial = &m.Partial
	}
	if m.Error != "" {
		msg := "Reply interrupted"
		out.Error = &msg
	}
	if m.Role == "assistant" {
		out.Model = &m.Model
		out.Fallback = &m.Fallback
		out.Context = &m.Context
		out.Gen = &m.Gen
		out.Ms = &m.Millis
		out.Cost = &m.Cost
		out.Currency = &m.Currency
	}
	if len(m.Receipts) > 0 {
		rs := make([]api.RockyReceipt, len(m.Receipts))
		for i, r := range m.Receipts {
			rs[i] = publicReceipt(r)
		}
		out.Receipts = &rs
	}
	return out
}

// publicReceipt never forwards a tool's error text, only that it failed.
func publicReceipt(r agent.Receipt) api.RockyReceipt {
	out := api.RockyReceipt{Tool: r.Tool, Type: api.RockyToolType(r.Kind)}
	if r.Title != "" {
		out.Title = &r.Title
	}
	if r.ProposalID != 0 {
		out.ProposalId = &r.ProposalID
	}
	if r.Error != "" {
		failed := true
		out.Failed = &failed
	}
	return out
}
