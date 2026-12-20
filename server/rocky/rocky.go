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
	"sync"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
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

	// epoch names this run of the server. Event seq restarts at 1 on every
	// boot, so a client holding an old cursor must see that and reload.
	epoch   string
	closing chan struct{} // closed once shutdown has stopped every turn
	once    sync.Once
}

func New(db *sql.DB, dir string, zone *time.Location, m *models.Service, log *slog.Logger) (*Service, error) {
	if m == nil {
		return nil, nil
	}
	if log == nil {
		log = slog.Default()
	}
	store, err := agent.NewSQLiteStore(db, filepath.Join(dir, "attachments"), nil)
	if err != nil {
		return nil, err
	}
	engine, err := agent.New(agent.Options{Store: store, Log: log})
	if err != nil {
		return nil, err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return &Service{db: db, engine: engine, zone: zone, catalogue: m.Models, log: log,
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
	return api.RockyChat{Id: c.ID, Title: c.Title, Mode: c.Mode, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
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
	return out
}
