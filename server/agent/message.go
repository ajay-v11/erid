package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/models/llm"
)

// Message is one saved message. Tool exchanges are kept so the model's
// context stays valid, but they are Hidden from the transcript.
//
// Ported from tin's chat.Message.
type Message struct {
	ID     int64  `json:"id"`
	ChatID int64  `json:"chat_id"`
	Seq    int    `json:"seq"`
	Role   string `json:"role"` // user, assistant or tool
	// Text is what the model sees (it may carry more than the owner typed);
	// Shown, when set, is what the owner sees.
	Text    string `json:"text"`
	Shown   string `json:"shown,omitempty"`
	Hidden  bool   `json:"hidden,omitempty"`
	Partial bool   `json:"partial,omitempty"` // stopped or failed mid-reply
	Error   string `json:"error,omitempty"`   // why the turn ended early

	ToolCalls  []llm.ToolCall    `json:"tool_calls,omitempty"`
	ToolCallID string            `json:"tool_call_id,omitempty"`
	Blocks     []json.RawMessage `json:"-"`

	Attachments []Attachment `json:"attachments,omitempty"`
	// Receipts are what tools did while composing a reply: logs applied,
	// proposals made, reads that failed.
	Receipts []Receipt `json:"receipts,omitempty"`

	// Assistant messages (one per model call): the model that wrote it,
	// context in use after it (the provider's count when Exact), tokens
	// generated, time taken and cost in the currency billed.
	Model    string  `json:"model,omitempty"`
	Fallback bool    `json:"fallback,omitempty"`
	Context  int     `json:"context,omitempty"`
	Exact    bool    `json:"exact,omitempty"`
	Gen      int     `json:"gen,omitempty"`
	Millis   int64   `json:"ms,omitempty"`
	Cost     float64 `json:"cost,omitempty"`
	Currency string  `json:"currency,omitempty"`

	// Summary, when set, is a compaction summary of the chat through this
	// message; the model sees it in place of everything up to here.
	Summary string `json:"summary,omitempty"`

	CreatedAt time.Time `json:"created_at"`
}

// Display is what the transcript shows for this message.
func (m Message) Display() string {
	if m.Shown != "" {
		return m.Shown
	}
	return m.Text
}

// TokPerS is the generation speed, when known.
func (m Message) TokPerS() float64 {
	if m.Millis <= 0 || m.Gen <= 0 {
		return 0
	}
	return float64(m.Gen) / (float64(m.Millis) / 1000)
}

// Receipt is one tool's visible trace on a reply.
type Receipt struct {
	Tool       string `json:"tool"`
	Kind       Kind   `json:"kind"`
	ProposalID int64  `json:"proposal_id,omitempty"`
	Title      string `json:"title,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ---- context accounting ----

const imageTokens = 280 // rough cost of one image in the prompt

// estimate is a rough token count: a third of the bytes.
func estimate(m Message) int {
	n := len(m.Text)/3 + 8
	for _, a := range m.Attachments {
		if a.Kind == KindImage {
			n += imageTokens
		} else {
			n += a.promptBytes() / 3
		}
	}
	for _, c := range m.ToolCalls {
		n += len(c.Function.Name)/3 + len(c.Function.Arguments)/3
	}
	return n
}

// ContextUsed is how many tokens the conversation takes up: the provider's
// count from the last reply plus an estimate for anything after it. exact
// is true when no estimating was needed.
func ContextUsed(system string, msgs []Message) (n int, exact bool) {
	start := 0
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Context > 0 {
			n, exact, start = msgs[i].Context, msgs[i].Exact, i+1
			break
		}
	}
	if start == 0 {
		n = len(system) / 3
	}
	for _, m := range msgs[start:] {
		n += estimate(m)
		exact = false
	}
	return n, exact
}

// ---- requests ----

// RequestOptions shape one model call.
type RequestOptions struct {
	Summary     string // compaction summary, prefixed to the first user turn
	Temperature *float64
	MaxTokens   int
	ContextSize int // the model's window in tokens; 0 means unknown
	// HistoryCap caps the history's estimated tokens; 0 means only the
	// window limits it.
	HistoryCap int
	Tools      []llm.Tool
	Extra      map[string]any
	// Vision says the model takes images. Without it images become a
	// one-line note.
	Vision bool
	// Image turns an image attachment into a data URI.
	Image func(Attachment) (string, error)
	// KeepToolTurns is how many recent user turns keep their full tool
	// results; older ones are sent as a one-line stub. 0 means 2.
	KeepToolTurns int
	// Brief is appended to the newest user message in this request only.
	Brief string
}

// BuildRequest is the only place a request's messages are assembled. The
// system prompt is sent exactly as given, as the single system message,
// and only when it is non-empty. It also returns how many of the oldest
// messages were left out to fit the budget.
func BuildRequest(system string, history []Message, o RequestOptions) (llm.Request, int) {
	history = mergeRoles(stubOldResults(sendable(history), o.KeepToolTurns))
	_, start := budget(system, history, o)
	return assemble(system, history[start:], o), start
}

// Budget estimates the history tokens that would be sent and how many
// messages would be left out, without reading images.
func Budget(system string, history []Message, o RequestOptions) (used, dropped int) {
	return budget(system, mergeRoles(stubOldResults(sendable(history), o.KeepToolTurns)), o)
}

// HistoryTokens estimates the whole history as it would be sent, before
// any trimming. Auto-compaction compares it with the cap.
func HistoryTokens(history []Message, keepToolTurns int) int {
	n := 0
	for _, m := range mergeRoles(stubOldResults(sendable(history), keepToolTurns)) {
		n += estimate(m)
	}
	return n
}

// sendable drops what the model never sees: assistant messages with no
// text and no tool calls (a turn that ended with only receipts or an error).
func sendable(in []Message) []Message {
	out := make([]Message, 0, len(in))
	for _, m := range in {
		if m.Role == "assistant" && strings.TrimSpace(m.Text) == "" && len(m.ToolCalls) == 0 {
			continue
		}
		out = append(out, m)
	}
	return out
}

// stubOldResults replaces tool results older than the last keep user turns
// with a one-line stub, so old reads don't keep costing tokens.
func stubOldResults(in []Message, keep int) []Message {
	if keep <= 0 {
		keep = 2
	}
	cut, seen := -1, 0
	for i := len(in) - 1; i >= 0; i-- {
		if in[i].Role == "user" {
			seen++
			if seen == keep {
				cut = i
				break
			}
		}
	}
	if cut <= 0 {
		return in
	}
	names := map[string]string{}
	out := make([]Message, len(in))
	copy(out, in)
	for i := range out[:cut] {
		for _, c := range out[i].ToolCalls {
			names[c.ID] = c.Function.Name
		}
		if out[i].Role == "tool" {
			out[i].Text = fmt.Sprintf(`{"note":"old %s result left out; call the tool again if you need it"}`, names[out[i].ToolCallID])
		}
	}
	return out
}

func budget(system string, history []Message, o RequestOptions) (int, int) {
	ctx := o.ContextSize
	if ctx <= 0 {
		ctx = 16384
	}
	limit := ctx*85/100 - o.MaxTokens - len(system)/3 - len(o.Summary)/3 - len(o.Brief)/3
	if len(o.Tools) > 0 {
		schema, _ := json.Marshal(o.Tools)
		limit -= len(schema) / 3
	}
	if o.HistoryCap > 0 && o.HistoryCap < limit {
		limit = o.HistoryCap
	}
	used := 0
	start := len(history)
	for start > 0 {
		c := estimate(history[start-1])
		if used+c > limit && start < len(history) {
			break
		}
		used += c
		start--
	}
	// The conversation must open with a user turn. If trimming cut into a
	// tool exchange, move forward to the next user; if there is none, keep
	// the user that started the exchange so the call and its result stay
	// together.
	firstUser := -1
	for i := start; i < len(history); i++ {
		if history[i].Role == "user" {
			firstUser = i
			break
		}
	}
	if firstUser >= 0 {
		start = firstUser
	} else {
		for i := start - 1; i >= 0; i-- {
			if history[i].Role == "user" {
				start = i
				break
			}
		}
	}
	used = 0
	for _, m := range history[start:] {
		used += estimate(m)
	}
	return used, start
}

func assemble(system string, history []Message, o RequestOptions) llm.Request {
	var msgs []llm.Message
	if system != "" {
		msgs = append(msgs, llm.Message{Role: "system", Content: system})
	}
	last := -1
	if o.Brief != "" {
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Role == "user" {
				last = i
				break
			}
		}
	}
	for i, m := range history {
		if i == 0 && o.Summary != "" && m.Role == "user" {
			m.Text = "Earlier conversation summary (background only):\n" + o.Summary + "\n\nUser message:\n" + m.Text
		}
		if i == last {
			m.Text += "\n\n" + o.Brief
		}
		msgs = append(msgs, toLLM(m, o))
	}
	return llm.Request{
		Messages:    msgs,
		Temperature: o.Temperature,
		MaxTokens:   o.MaxTokens,
		Tools:       o.Tools,
		Extra:       o.Extra,
	}
}

func toLLM(m Message, o RequestOptions) llm.Message {
	out := llm.Message{Role: m.Role, ToolCalls: m.ToolCalls, ToolCallID: m.ToolCallID, Blocks: m.Blocks}
	var parts []llm.Part
	var notes []string
	for _, a := range m.Attachments {
		switch {
		case a.Kind == KindText:
			notes = append(notes, a.promptText())
		case !o.Vision:
			notes = append(notes, fmt.Sprintf("[image %q not sent: this model can't see images]", a.Name))
		case o.Image == nil:
			notes = append(notes, fmt.Sprintf("[image %q not available]", a.Name))
		default:
			uri, err := o.Image(a)
			if err != nil {
				notes = append(notes, fmt.Sprintf("[image %q no longer available]", a.Name))
				continue
			}
			parts = append(parts, llm.Part{Type: "image_url", ImageURL: &llm.ImageURL{URL: uri}})
		}
	}
	text := m.Text
	if len(notes) > 0 {
		text = strings.TrimSpace(strings.Join(notes, "\n\n") + "\n\n" + text)
	}
	if len(parts) == 0 {
		out.Content = text
		return out
	}
	if text != "" {
		parts = append(parts, llm.Part{Type: "text", Text: text})
	}
	out.Content = parts
	return out
}

// mergeRoles joins back-to-back messages from the same role, since some
// models reject non-alternating turns. Tool exchanges are never merged.
func mergeRoles(in []Message) []Message {
	var out []Message
	for _, m := range in {
		if m.Role == "tool" || len(m.ToolCalls) > 0 {
			out = append(out, m)
			continue
		}
		if n := len(out); n > 0 && out[n-1].Role == m.Role && len(out[n-1].ToolCalls) == 0 && m.Role != "tool" {
			prev := out[n-1]
			prev.Text = strings.TrimSpace(prev.Text + "\n\n" + m.Text)
			prev.Attachments = append(append([]Attachment{}, prev.Attachments...), m.Attachments...)
			prev.Context, prev.Exact = m.Context, m.Exact
			out[n-1] = prev
			continue
		}
		out = append(out, m)
	}
	return out
}

// ---- exchange checks ----

var (
	ErrUnmatchedResult = errors.New("unmatched tool result")
	ErrOpenExchange    = errors.New("incomplete tool exchange")
	ErrDuplicateCall   = errors.New("duplicate tool call ID")
)

// CheckExchanges reports whether every tool call is answered by a result
// right after it and every result answers a call. A history that passes
// is valid to send. Ported from tin's branch check.
func CheckExchanges(msgs []Message) error {
	pending := map[string]bool{}
	for _, m := range msgs {
		if m.Role == "tool" {
			if !pending[m.ToolCallID] {
				return ErrUnmatchedResult
			}
			delete(pending, m.ToolCallID)
			continue
		}
		if len(pending) != 0 {
			return ErrOpenExchange
		}
		for _, c := range m.ToolCalls {
			if pending[c.ID] {
				return ErrDuplicateCall
			}
			pending[c.ID] = true
		}
	}
	if len(pending) != 0 {
		return ErrOpenExchange
	}
	return nil
}

// openCalls returns the tool calls at the end of msgs that have no result
// yet (a turn cut short by a crash).
func openCalls(msgs []Message) []llm.ToolCall {
	for i := len(msgs) - 1; i >= 0; i-- {
		if len(msgs[i].ToolCalls) == 0 {
			if msgs[i].Role == "tool" {
				continue
			}
			return nil
		}
		answered := map[string]bool{}
		for _, m := range msgs[i+1:] {
			answered[m.ToolCallID] = true
		}
		var open []llm.ToolCall
		for _, c := range msgs[i].ToolCalls {
			if !answered[c.ID] {
				open = append(open, c)
			}
		}
		return open
	}
	return nil
}

// ---- debug ----

var dataURIRe = regexp.MustCompile(`data:image/[a-z]+;base64,[A-Za-z0-9+/=]+`)

// DebugJSON pretty-prints a request with image data shortened.
func DebugJSON(req llm.Request) string {
	b, _ := json.MarshalIndent(req, "", "  ")
	return dataURIRe.ReplaceAllStringFunc(string(b), func(s string) string {
		return fmt.Sprintf("%s…<%d bytes>", s[:strings.Index(s, ",")+1], len(s))
	})
}
