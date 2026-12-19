// Package rocky connects the main companion to the chat engine.
package rocky

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"path/filepath"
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
}

func New(db *sql.DB, dir string, zone *time.Location, m *models.Service) (*Service, error) {
	if m == nil {
		return nil, nil
	}
	store, err := agent.NewSQLiteStore(db, filepath.Join(dir, "attachments"), nil)
	if err != nil {
		return nil, err
	}
	engine, err := agent.New(agent.Options{Store: store})
	if err != nil {
		return nil, err
	}
	return &Service{db: db, engine: engine, zone: zone, catalogue: m.Models,
		client: func(ctx context.Context) (agent.LLM, error) { return m.Client(ctx, profile) }}, nil
}

func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	return s.engine.Shutdown(ctx)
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
