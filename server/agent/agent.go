// Package agent is the chat engine both Rockys run on: chats and their
// messages, request building and context trimming, compaction, a tool
// registry with a module's Applier behind each change, proposals and
// receipts with undo, and turns that run detached from the HTTP request
// and stream through a per-chat event log a client can resume.
//
// Ported from the owner's tin CLI (internal/chat, internal/attach and the
// turn logic in internal/ui), without the terminal UI. It depends only on
// models (and core for migrations). Modules never import it; tool packs
// adapt them.
//
// The server has one SQLite connection. The engine never holds a
// transaction while it waits on a model or a tool: every save is its own
// short transaction through the Store.
package agent

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/models/llm"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations returns this module's migrations for core.Migrate.
func Migrations() core.Migrations {
	fsys, _ := fs.Sub(migrations, "migrations")
	return core.Migrations{Module: "agent", FS: fsys}
}

// LLM is a ready model client; *models.Client is one.
type LLM interface {
	Stream(ctx context.Context, req llm.Request, call models.Call) <-chan models.Event
	Model() models.Model
}

// Summarizer turns a transcript into a short summary (compaction).
type Summarizer func(ctx context.Context, transcript string) (string, error)

// Defaults.
const (
	DefaultMaxRounds     = 6
	DefaultHistoryCap    = 12000 // tokens
	DefaultCompactAt     = 0.70  // of the history cap
	DefaultMaxImagePx    = 1568
	DefaultInlineText    = 8000 // bytes of a text attachment sent whole
	DefaultMaxToolResult = 6000 // bytes of a tool result sent to the model
	TrashDays            = 30
	// AttachmentGrace: an unsent attachment is kept this long before
	// cleanup (it may be waiting in the input).
	AttachmentGrace = 24 * time.Hour
)

type Options struct {
	Store    Store
	Registry *Registry // nil: no tools
	Now      func() time.Time
	Log      *slog.Logger

	MaxRounds     int     // tool rounds per message; 0 = DefaultMaxRounds
	HistoryCap    int     // tokens; 0 = DefaultHistoryCap
	CompactAt     float64 // share of HistoryCap that triggers auto-compaction; 0 = DefaultCompactAt
	MaxImagePx    int
	InlineText    int
	MaxToolResult int
}

// Engine runs chats. One turn runs at a time per chat.
type Engine struct {
	store Store
	tools *Registry
	now   func() time.Time
	log   *slog.Logger
	o     Options

	bus *bus

	mu      sync.Mutex
	runs    map[int64]*run
	turnSeq int64
	debug   map[int64]string // chat → last request sent, images shortened
	wg      sync.WaitGroup

	applyMu sync.Mutex // one apply or undo at a time

	imgMu    sync.Mutex
	imgCache map[string]string
}

type run struct {
	turn   int64
	cancel context.CancelFunc
	done   chan struct{}
}

// New builds an engine over a store.
func New(o Options) (*Engine, error) {
	if o.Store == nil {
		return nil, errors.New("agent: a store is required")
	}
	if o.Registry == nil {
		o.Registry = NewRegistry()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.MaxRounds <= 0 {
		o.MaxRounds = DefaultMaxRounds
	}
	if o.HistoryCap <= 0 {
		o.HistoryCap = DefaultHistoryCap
	}
	if o.CompactAt <= 0 || o.CompactAt >= 1 {
		o.CompactAt = DefaultCompactAt
	}
	if o.MaxImagePx <= 0 {
		o.MaxImagePx = DefaultMaxImagePx
	}
	if o.InlineText <= 0 {
		o.InlineText = DefaultInlineText
	}
	if o.MaxToolResult <= 0 {
		o.MaxToolResult = DefaultMaxToolResult
	}
	return &Engine{
		store: o.Store, tools: o.Registry, now: o.Now, log: o.Log, o: o,
		bus: newBus(), runs: map[int64]*run{}, debug: map[int64]string{}, imgCache: map[string]string{},
	}, nil
}

// Store is the engine's store.
func (e *Engine) Store() Store { return e.store }

// Registry is the engine's tool registry.
func (e *Engine) Registry() *Registry { return e.tools }

// ---- chats ----

// NewChat starts a chat for a profile.
func (e *Engine) NewChat(ctx context.Context, profile, title string) (Chat, error) {
	return e.store.CreateChat(ctx, Chat{Profile: profile, Title: title})
}

// Trash moves a chat to the trash. A running turn is stopped first.
func (e *Engine) Trash(ctx context.Context, chatID int64) error {
	e.Stop(chatID)
	e.wait(chatID)
	t := e.now()
	return e.store.SetTrashed(ctx, chatID, &t)
}

// Restore takes a chat out of the trash.
func (e *Engine) Restore(ctx context.Context, chatID int64) error {
	return e.store.SetTrashed(ctx, chatID, nil)
}

// Delete removes a chat for good, with its attachments and proposals.
func (e *Engine) Delete(ctx context.Context, chatID int64) error {
	e.Stop(chatID)
	e.wait(chatID)
	if err := e.store.DeleteChat(ctx, chatID); err != nil {
		return err
	}
	e.bus.forget(chatID)
	e.mu.Lock()
	delete(e.debug, chatID)
	e.mu.Unlock()
	return nil
}

// EmptyTrash deletes every chat a profile has in the trash and returns
// how many it deleted.
func (e *Engine) EmptyTrash(ctx context.Context, profile string) (int, error) {
	chats, err := e.store.Chats(ctx, profile, true)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range chats {
		if err := e.Delete(ctx, c.ID); err != nil && !errors.Is(err, ErrNotFound) {
			return n, err
		}
		n++
	}
	return n, nil
}

// PurgeTrash deletes chats trashed more than TrashDays ago and returns how
// many it deleted.
func (e *Engine) PurgeTrash(ctx context.Context) (int, error) {
	ids, err := e.store.TrashedBefore(ctx, e.now().AddDate(0, 0, -TrashDays))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if err := e.Delete(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
			return n, err
		}
		n++
	}
	return n, nil
}

// CleanAttachments removes attachments never sent within AttachmentGrace,
// ones whose message is gone, and stray files.
func (e *Engine) CleanAttachments(ctx context.Context) (int, error) {
	return e.store.CleanAttachments(ctx, e.now().Add(-AttachmentGrace))
}

// Attach stores an upload for a chat's next message. It sniffs the type.
func (e *Engine) Attach(ctx context.Context, chatID int64, name string, data []byte) (Attachment, error) {
	if _, err := e.store.Chat(ctx, chatID); err != nil {
		return Attachment{}, err
	}
	kind, mime, err := Sniff(name, data)
	if err != nil {
		return Attachment{}, err
	}
	return e.store.PutAttachment(ctx, Attachment{ChatID: chatID, Kind: kind, Mime: mime, Name: cleanName(name)}, data)
}

// ReadAttachment returns a text attachment's content (for a tool such as
// attachment_read). Only attachments of chatID.
func (e *Engine) ReadAttachment(ctx context.Context, chatID int64, id string) (Attachment, string, error) {
	a, err := e.store.Attachment(ctx, id)
	if err != nil || a.ChatID != chatID {
		return Attachment{}, "", ErrNotFound
	}
	if a.Kind != KindText {
		return a, "", fmt.Errorf("attachment %s is an image", id)
	}
	b, err := e.store.AttachmentData(ctx, id)
	return a, string(b), err
}

func cleanName(n string) string {
	n = strings.TrimSpace(n)
	if i := strings.LastIndexAny(n, `/\`); i >= 0 {
		n = n[i+1:]
	}
	if r := []rune(n); len(r) > 120 {
		n = string(r[:120])
	}
	return n
}

// LastRequest is the last request sent for a chat, images shortened (the
// debug view). Empty if none since the server started.
func (e *Engine) LastRequest(chatID int64) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.debug[chatID]
}

// ---- turns: running, stopping, following ----

// Running reports whether a turn is running in the chat.
func (e *Engine) Running(chatID int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.runs[chatID] != nil
}

// Stop stops a chat's running turn, if any. What arrived so far is kept.
func (e *Engine) Stop(chatID int64) bool {
	e.mu.Lock()
	r := e.runs[chatID]
	e.mu.Unlock()
	if r == nil {
		return false
	}
	r.cancel()
	return true
}

// Wait blocks until the chat's running turn (if any) ends or ctx is done.
func (e *Engine) Wait(ctx context.Context, chatID int64) error {
	e.mu.Lock()
	r := e.runs[chatID]
	e.mu.Unlock()
	if r == nil {
		return nil
	}
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *Engine) wait(chatID int64) { _ = e.Wait(context.Background(), chatID) }

// Subscribe follows a chat: the kept events of its current or last turn
// after seq (0 for all), then live ones. Call cancel when done. The
// channel also closes if the reader falls far behind; resubscribe with
// the last Seq seen.
func (e *Engine) Subscribe(chatID, after int64) (replay []Event, live <-chan Event, cancel func()) {
	return e.bus.subscribe(chatID, after)
}

// Shutdown stops every running turn and waits for them to save.
func (e *Engine) Shutdown(ctx context.Context) error {
	e.mu.Lock()
	for _, r := range e.runs {
		r.cancel()
	}
	e.mu.Unlock()
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
