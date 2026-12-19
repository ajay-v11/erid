package agent

import (
	"sync"
)

// Event types, in the order a turn sends them.
const (
	EvStart      = "start"      // a turn began
	EvCompacting = "compacting" // auto-compaction is summarising older turns
	EvCompacted  = "compacted"  // with Text: the summary; with Error: it failed and was skipped
	EvRound      = "round"      // a model call began: Round, Model, Fallback
	EvDelta      = "delta"      // Text: reply text
	EvReasoning  = "reasoning"  // Text: thinking text
	EvTool       = "tool"       // Tool: a tool started
	EvReceipt    = "receipt"    // Receipt (and Proposal for logs and proposals)
	EvMessage    = "message"    // Message: a message was saved
	EvRestored   = "restored"   // Message: the user message taken back (empty reply)
	EvDone       = "done"       // the turn ended; Error says why, if it failed; Stopped if stopped
)

// Event is one thing that happened in a chat's turn. Seq grows across the
// whole engine, so a client can resume with "everything after Seq".
type Event struct {
	Seq      int64     `json:"seq"`
	ChatID   int64     `json:"chat_id"`
	Turn     int64     `json:"turn"`
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	Round    int       `json:"round,omitempty"`
	Model    string    `json:"model,omitempty"`
	Fallback bool      `json:"fallback,omitempty"`
	Tool     string    `json:"tool,omitempty"`
	Receipt  *Receipt  `json:"receipt,omitempty"`
	Proposal *Proposal `json:"proposal,omitempty"`
	Message  *Message  `json:"message,omitempty"`
	Error    string    `json:"error,omitempty"`
	Stopped  bool      `json:"stopped,omitempty"`
}

// chatLog keeps one chat's events for the current (or last) turn, so a
// client that reconnects gets everything it missed.
type chatLog struct {
	turn   int64
	events []Event
	subs   map[*sub]bool
}

type sub struct {
	ch     chan Event
	closed bool
}

// bus fans events out to subscribers and keeps each chat's latest turn.
type bus struct {
	mu   sync.Mutex
	seq  int64
	logs map[int64]*chatLog
}

func newBus() *bus { return &bus{logs: map[int64]*chatLog{}} }

func (b *bus) log(chatID int64) *chatLog {
	l := b.logs[chatID]
	if l == nil {
		l = &chatLog{subs: map[*sub]bool{}}
		b.logs[chatID] = l
	}
	return l
}

// begin starts a new turn's log, dropping the last one.
func (b *bus) begin(chatID, turn int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.log(chatID)
	l.turn, l.events = turn, nil
}

// publish stamps e with the next Seq, keeps it and sends it on. A
// subscriber too slow to keep up is closed; it reconnects and replays.
func (b *bus) publish(e Event) Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	e.Seq = b.seq
	l := b.log(e.ChatID)
	e.Turn = l.turn
	l.events = append(l.events, e)
	for s := range l.subs {
		select {
		case s.ch <- e:
		default:
			s.closed = true
			close(s.ch)
			delete(l.subs, s)
		}
	}
	return e
}

// subscribe returns the chat's kept events after seq, and a channel for the
// ones that follow. The channel closes when cancel is called or the
// subscriber falls behind.
func (b *bus) subscribe(chatID, after int64) (replay []Event, ch <-chan Event, cancel func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.log(chatID)
	for _, e := range l.events {
		if e.Seq > after {
			replay = append(replay, e)
		}
	}
	s := &sub{ch: make(chan Event, 256)}
	l.subs[s] = true
	return replay, s.ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if !s.closed {
			s.closed = true
			close(s.ch)
			delete(l.subs, s)
		}
	}
}

// forget drops a deleted chat's log.
func (b *bus) forget(chatID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if l := b.logs[chatID]; l != nil {
		for s := range l.subs {
			if !s.closed {
				s.closed = true
				close(s.ch)
			}
		}
		delete(b.logs, chatID)
	}
}
