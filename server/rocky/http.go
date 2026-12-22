package rocky

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/auth"
)

func (s *Service) Routes(mux *http.ServeMux, a *auth.Service) {
	mux.Handle("/api/rocky/", a.RequireSession(s.handler()))
}

func (s *Service) handler() http.Handler {
	mux := http.NewServeMux()
	for _, pattern := range []string{
		"GET /status", "GET /models", "GET /persona", "PUT /persona",
		"GET /chats", "POST /chats", "GET /chats/{id}", "PATCH /chats/{id}", "DELETE /chats/{id}",
		"POST /chats/{id}/restore", "GET /trash", "DELETE /trash", "DELETE /trash/{id}",
		"POST /chats/{id}/messages", "GET /chats/{id}/live", "POST /chats/{id}/stop",
		"GET /chats/{id}/proposals",
		"POST /proposals/{id}/apply", "POST /proposals/{id}/preview", "POST /proposals/{id}/recheck",
		"POST /proposals/{id}/dismiss", "POST /proposals/{id}/undo",
	} {
		method, path, _ := strings.Cut(pattern, " ")
		mux.HandleFunc(method+" /api/rocky"+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			var result any
			var err error
			if strings.HasPrefix(pattern, "POST /proposals/") {
				result, err = s.handleProposal(w, r, pattern)
			} else {
				result, err = s.handle(w, r, pattern)
			}
			if err != nil {
				s.failure(w, r, pattern, err)
				return
			}
			if result == nil {
				return
			}
			if pattern == "POST /chats" {
				w.WriteHeader(201)
			}
			_ = json.NewEncoder(w).Encode(result)
		})
	}
	return mux
}

var invalid = errors.New("invalid input")
var off = errors.New("Rocky is off")

// staleError answers 409 stale with the proposal as it is now.
type staleError struct{ p api.RockyProposal }

func (staleError) Error() string { return "stale" }

// proposalState: the proposal isn't in a state that allows this.
var proposalState = errors.New("proposal state")

// failure writes the error response. Server errors are logged with the
// route and chat id only: never message text, prompts or keys.
func (s *Service) failure(w http.ResponseWriter, r *http.Request, route string, err error) {
	status, code, msg := 500, api.Internal, "Something went wrong"
	var stale staleError
	var refused *agent.RefusedError
	switch {
	case errors.As(err, &stale):
		w.WriteHeader(409)
		_ = json.NewEncoder(w).Encode(api.Error{Error: api.Stale, Message: "Things changed since", Proposal: &stale.p})
		return
	case errors.As(err, &refused):
		status, code, msg = 400, api.BadRequest, refused.Msg
	case errors.Is(err, proposalState):
		status, code, msg = 409, api.Conflict, "Not possible in its current state"
	case errors.Is(err, agent.ErrInvalidOps):
		status, code, msg = 400, api.BadRequest, "Invalid request"
	case errors.Is(err, invalid), errors.Is(err, agent.ErrEmpty):
		status, code, msg = 400, api.BadRequest, "Invalid request"
	case errors.Is(err, agent.ErrNotFound), errors.Is(err, agent.ErrState):
		// ErrState: the chat was trashed between our check and Start.
		status, code, msg = 404, api.NotFound, "Chat not found"
	case errors.Is(err, agent.ErrBusy):
		status, code, msg = 409, api.Conflict, "Reply already running"
	case errors.Is(err, off):
		status, code, msg = 503, api.RockyOff, off.Error()
	}
	if status == 500 {
		log := slog.Default()
		if s != nil {
			log = s.log
		}
		log.Error("rocky: request failed", "route", route, "chat", r.PathValue("id"), "err", err)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.Error{Error: code, Message: msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

func (s *Service) handle(w http.ResponseWriter, r *http.Request, route string) (any, error) {
	ctx := r.Context()
	if route == "GET /status" {
		if s == nil {
			return api.RockyStatus{}, nil
		}
		client, err := s.client(ctx)
		if err != nil {
			return api.RockyStatus{}, nil
		}
		m := publicModel(client.Model())
		limit := ContextLimit
		return api.RockyStatus{Enabled: true, Model: &m, ContextLimit: &limit}, nil
	}
	if s == nil {
		return nil, off
	}
	store := s.engine.Store()
	switch route {
	case "GET /models":
		rows, err := s.catalogue(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]api.RockyModel, 0, len(rows))
		for _, m := range rows {
			out = append(out, publicModel(m))
		}
		return out, nil
	case "GET /persona":
		return s.persona(ctx)
	case "PUT /persona":
		var p api.RockyPersona
		if !decode(w, r, &p) || strings.TrimSpace(p.Prompt) == "" || utf8.RuneCountInString(p.Prompt) > 8000 || (p.Tone != "warm" && p.Tone != "calm" && p.Tone != "straight") {
			return nil, invalid
		}
		_, err := s.db.ExecContext(ctx, `INSERT INTO rocky_persona(id,tone,prompt) VALUES(1,?,?)
 ON CONFLICT(id) DO UPDATE SET tone=excluded.tone,prompt=excluded.prompt`, p.Tone, p.Prompt)
		return p, err
	case "GET /chats", "GET /trash":
		chats, err := store.Chats(ctx, profile, route == "GET /trash")
		if err != nil {
			return nil, err
		}
		out := make([]api.RockyChat, 0, len(chats))
		for _, c := range chats {
			out = append(out, publicChat(c))
		}
		return out, nil
	case "POST /chats":
		var in api.RockyChatInput
		if !decode(w, r, &in) || in.Mode != nil && !in.Mode.Valid() {
			return nil, invalid
		}
		if _, err := s.client(ctx); err != nil {
			return nil, off
		}
		mode := api.Goals
		if in.Mode != nil {
			mode = *in.Mode
		}
		c, err := store.CreateChat(ctx, agent.Chat{Profile: profile, Mode: string(mode), Title: "New chat"})
		return publicChat(c), err
	case "DELETE /trash":
		if _, err := s.engine.EmptyTrash(ctx, profile); err != nil {
			return nil, err
		}
		w.WriteHeader(204)
		return nil, nil
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return nil, invalid
	}
	c, err := store.Chat(ctx, id)
	if err != nil {
		return nil, err
	}
	// Restore and delete forever work on the trash; everything else on
	// chats that aren't in it.
	inTrash := route == "POST /chats/{id}/restore" || route == "DELETE /trash/{id}"
	if c.Profile != profile || (c.TrashedAt != nil) != inTrash {
		return nil, agent.ErrNotFound
	}
	switch route {
	case "DELETE /chats/{id}":
		if err := s.engine.Trash(ctx, id); err != nil {
			return nil, err
		}
		w.WriteHeader(204)
	case "POST /chats/{id}/restore":
		if !decode(w, r, &struct{}{}) {
			return nil, invalid
		}
		if err := s.engine.Restore(ctx, id); err != nil {
			return nil, err
		}
		c, err := store.Chat(ctx, id)
		return publicChat(c), err
	case "DELETE /trash/{id}":
		if err := s.engine.Delete(ctx, id); err != nil {
			return nil, err
		}
		w.WriteHeader(204)
	case "GET /chats/{id}":
		running := s.engine.Running(id)
		rows, err := store.Messages(ctx, id)
		if err != nil {
			return nil, err
		}
		out := api.RockyTranscript{Chat: publicChat(c), Running: running, Messages: []api.RockyMessage{}}
		for _, m := range withTurnCosts(rows) {
			if !m.Hidden {
				out.Messages = append(out.Messages, publicMessage(m))
			}
		}
		return out, nil
	case "PATCH /chats/{id}":
		var in api.RockyChatPatch
		if !decode(w, r, &in) || in.Mode == nil && in.Title == nil || in.Mode != nil && !in.Mode.Valid() {
			return nil, invalid
		}
		var patch agent.ChatPatch
		if in.Mode != nil {
			mode := string(*in.Mode)
			patch.Mode = &mode
		}
		if in.Title != nil {
			title := strings.Join(strings.Fields(*in.Title), " ")
			if title == "" || utf8.RuneCountInString(title) > 120 {
				return nil, invalid
			}
			patch.Title = &title
		}
		c, err := store.UpdateChat(ctx, id, patch)
		return publicChat(c), err
	case "GET /chats/{id}/proposals":
		rows, err := s.engine.Proposals(ctx, id)
		if err != nil {
			return nil, err
		}
		out := make([]api.RockyProposal, 0, len(rows))
		for _, p := range rows {
			out = append(out, publicProposal(p))
		}
		return out, nil
	case "POST /chats/{id}/stop":
		if !decode(w, r, &struct{}{}) {
			return nil, invalid
		}
		s.engine.Stop(id)
		w.WriteHeader(204)
	case "GET /chats/{id}/live":
		cursor := r.URL.Query().Get("after")
		if cursor == "" {
			cursor = r.Header.Get("Last-Event-ID")
		}
		var after int64
		if cursor != "" {
			after, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil || after < 0 {
				return nil, invalid
			}
		}
		// A cursor from another boot means nothing here (seq restarted):
		// replay the whole latest turn; its events carry the new epoch.
		if epoch := r.URL.Query().Get("epoch"); epoch != "" && epoch != s.epoch {
			after = 0
		}
		s.stream(w, r, id, after, 0)
	case "POST /chats/{id}/messages":
		var in api.RockyInput
		if !decode(w, r, &in) || utf8.RuneCountInString(in.Text) > 20000 {
			return nil, invalid
		}
		client, err := s.client(ctx)
		if err != nil {
			return nil, off
		}
		p, err := s.persona(ctx)
		if err != nil {
			return nil, err
		}
		mode := chatMode(c)
		cfg := agent.TurnConfig{LLM: client, System: system(mode, p.Prompt), Tools: s.tools(mode), Brief: s.brief(ctx, mode)}
		_, turn, err := s.engine.Start(ctx, id, agent.Input{Text: in.Text}, cfg)
		if err != nil {
			return nil, err
		}
		s.stream(w, r, id, 0, turn)
	}
	return nil, nil
}
