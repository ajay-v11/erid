package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Chat is one conversation.
type Chat struct {
	ID          int64      `json:"id"`
	Profile     string     `json:"profile"`
	Title       string     `json:"title"`
	Mode        string     `json:"mode"`
	ModelID     *int64     `json:"model_id,omitempty"` // nil: the profile's model
	Temperature *float64   `json:"temperature,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	TrashedAt   *time.Time `json:"trashed_at,omitempty"`
	// Messages counts the ones the owner sees (theirs and the replies).
	// Only Chats fills it.
	Messages int `json:"messages,omitempty"`
}

// ChatPatch changes a chat's settings; nil fields stay as they are.
type ChatPatch struct {
	Title       *string
	Mode        *string
	ModelID     *int64 // with ClearModel false
	ClearModel  bool
	Temperature *float64
	ClearTemp   bool
}

// Proposal statuses.
const (
	StatusPending    = "pending"
	StatusApplied    = "applied"
	StatusDismissed  = "dismissed"
	StatusSuperseded = "superseded"
	StatusStale      = "stale"
	StatusFailed     = "failed"
	StatusUndone     = "undone"
)

// Proposal is a change a tool asked for: a pending card (KindPropose) or
// an applied log with its undo (KindLog).
type Proposal struct {
	ID       int64           `json:"id"`
	ChatID   int64           `json:"chat_id"`
	ToolKind Kind            `json:"tool_kind"`
	Module   string          `json:"module"`
	Kind     string          `json:"kind"` // the tool that made it
	Title    string          `json:"title"`
	Ops      json.RawMessage `json:"ops"`
	Preview  Preview         `json:"preview"`
	Undo     json.RawMessage `json:"-"`
	CanUndo  bool            `json:"can_undo"`
	Status   string          `json:"status"`
	Error    string          `json:"error,omitempty"`
	// Notify: the owner acted on it and Rocky hasn't been told yet.
	Notify    bool      `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var (
	ErrNotFound = errors.New("not found")
	// ErrBusy: a turn is already running in this chat.
	ErrBusy = errors.New("a reply is already running in this chat")
	// ErrState: the proposal isn't in a state that allows this.
	ErrState = errors.New("proposal can't do that in its current state")
)

// Store keeps chats, messages, attachments and proposals. The SQLite
// store is the main one; private Rocky will get an encrypted one behind
// the same interface. Every method is one short transaction: the engine
// never holds one while it waits on a model or a tool.
type Store interface {
	CreateChat(ctx context.Context, c Chat) (Chat, error)
	Chat(ctx context.Context, id int64) (Chat, error)
	// Chats lists a profile's chats, newest first: live ones, or the trash.
	Chats(ctx context.Context, profile string, trashed bool) ([]Chat, error)
	UpdateChat(ctx context.Context, id int64, p ChatPatch) (Chat, error)
	// SetTrashed moves a chat to the trash (at non-nil) or back out.
	SetTrashed(ctx context.Context, id int64, at *time.Time) error
	// DeleteChat removes a chat with its messages, attachments (files too)
	// and proposals.
	DeleteChat(ctx context.Context, id int64) error
	// TrashedBefore lists chats trashed before t.
	TrashedBefore(ctx context.Context, t time.Time) ([]int64, error)

	// Messages returns a chat's messages in order, with attachments.
	Messages(ctx context.Context, chatID int64) ([]Message, error)
	// AddMessages appends messages to a chat in one transaction and links
	// each one's attachments to it. It returns them with ID, Seq and time.
	AddMessages(ctx context.Context, chatID int64, msgs ...Message) ([]Message, error)
	// SetSummary sets or clears (empty) a message's compaction summary.
	SetSummary(ctx context.Context, messageID int64, summary string) error
	// DeleteMessage removes one message; its attachments become unsent.
	DeleteMessage(ctx context.Context, messageID int64) error

	// PutAttachment stores an unsent attachment and its bytes.
	PutAttachment(ctx context.Context, a Attachment, data []byte) (Attachment, error)
	Attachment(ctx context.Context, id string) (Attachment, error)
	AttachmentData(ctx context.Context, id string) ([]byte, error)
	// CleanAttachments deletes attachments never sent (or whose message is
	// gone) created before t, and stray files with no row. It returns how
	// many it removed.
	CleanAttachments(ctx context.Context, before time.Time) (int, error)

	// CreateProposal saves p. A pending proposal supersedes the chat's
	// older pending ones of the same Kind, in the same transaction.
	CreateProposal(ctx context.Context, p Proposal) (Proposal, error)
	Proposal(ctx context.Context, id int64) (Proposal, error)
	Proposals(ctx context.Context, chatID int64) ([]Proposal, error)
	// UpdateProposal saves p's ops, preview, undo, can-undo, status, error
	// and notify flag, but only if its status is still from; otherwise
	// ErrState.
	UpdateProposal(ctx context.Context, p Proposal, from string) (Proposal, error)
	// TakeFeedback returns the chat's proposals flagged Notify, oldest
	// change first, and clears the flag, in one transaction.
	TakeFeedback(ctx context.Context, chatID int64) ([]Proposal, error)
}
