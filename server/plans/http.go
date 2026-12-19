package plans

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/auth"
)

type requestError struct {
	status int
	code   api.ErrorCode
	msg    string
}

func (e *requestError) Error() string { return e.msg }

func invalid(msg string) error  { return &requestError{400, api.BadRequest, msg} }
func conflict(msg string) error { return &requestError{409, api.Conflict, msg} }

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Service) respondError(w http.ResponseWriter, r *http.Request, err error) {
	var e *requestError
	switch {
	case errors.As(err, &e):
	case errors.Is(err, sql.ErrNoRows):
		e = &requestError{404, api.NotFound, "not found"}
	default:
		// Log the registered route, never task or ritual text.
		s.opts.Log.Error("plans: request failed", "route", r.Pattern)
		e = &requestError{500, api.Internal, "something went wrong"}
	}
	writeJSON(w, e.status, api.Error{Error: e.code, Message: e.msg})
}

type handler func(work, *http.Request) (any, error)

// Routes registers all Planning endpoints behind auth on the globally
// CSRF-wrapped mux.
func (s *Service) Routes(mux *http.ServeMux, a *auth.Service) {
	route := func(method, path string, status int, handle handler) {
		mux.Handle(method+" /api/plans"+path, a.RequireSession(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			var payload []byte
			if method != http.MethodGet {
				var err error
				payload, err = readBody(rw, r)
				if err != nil {
					s.respondError(rw, r, err)
					return
				}
			}
			// Buffer writes before taking SQLite's single connection.
			r.Body = io.NopCloser(bytes.NewReader(payload))
			ctx := r.Context()
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				s.respondError(rw, r, err)
				return
			}
			defer tx.Rollback()
			req := work{ctx, tx, s.opts.Now().In(s.opts.Timezone)}
			out, err := handle(req, r)
			if err == nil {
				err = tx.Commit()
			}
			if err != nil {
				s.respondError(rw, r, err)
				return
			}
			// Future Planning events are published here, after commit.
			writeJSON(rw, status, out)
		})))
	}
	route("GET", "/today", 200, getToday)
	route("GET", "/goals", 200, listGoals)
	route("POST", "/goals", 201, createGoal)
	route("GET", "/goals/{id}", 200, getGoal)
	route("GET", "/goals/{id}/activity", 200, getGoalActivity)
	route("PUT", "/goals/{id}", 200, updateGoal)
	route("DELETE", "/goals/{id}", 204, archiveGoal)
	route("PUT", "/goals/{id}/roadmap", 200, replaceRoadmap)
	route("PUT", "/roadmap-items/{id}/done", 200, setRoadmapDone)
	route("POST", "/tasks", 201, createTask)
	route("GET", "/tasks/{id}", 200, getTask)
	route("PUT", "/tasks/{id}", 200, updateTask)
	route("DELETE", "/tasks/{id}", 204, deleteTask)
	route("PUT", "/tasks/{id}/done", 200, setTaskDone)
	route("PUT", "/tasks/{id}/skip", 200, setTaskSkipped)
	route("PUT", "/tasks/{id}/move", 200, moveTask)
	route("GET", "/days/{day}", 200, getDay)
	route("PUT", "/days/{day}/order", 200, reorderTasks)
	route("GET", "/weeks/{week}", 200, getWeek)
	route("PUT", "/weeks/{week}", 200, setWeek)
	route("GET", "/months/{month}", 200, getMonth)
	route("PUT", "/months/{month}", 200, setMonth)
	route("POST", "/phases", 201, createPhase)
	route("GET", "/phases/current", 200, getCurrentPhase)
	route("GET", "/phases/{id}", 200, getPhase)
	route("PUT", "/phases/{id}", 200, updatePhase)
	route("DELETE", "/phases/{id}", 204, cancelPhase)
	route("PUT", "/phases/{id}/close", 200, closePhase)
	route("GET", "/rituals/{kind}/{period}", 200, getRitual)
	route("POST", "/rituals/{kind}/{period}", 200, saveRitual)
	route("GET", "/history", 200, getHistory)
	mux.Handle("/api/plans/", a.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.respondError(w, r, sql.ErrNoRows)
	})))
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, &requestError{413, api.PayloadTooLarge, "JSON body exceeds 64 KiB"}
	}
	if err != nil || !utf8.Valid(b) || !strings.HasPrefix(strings.TrimSpace(string(b)), "{") || !json.Valid(b) {
		return nil, invalid("malformed JSON object")
	}
	return b, nil
}

func body[T any](r *http.Request) (T, error) {
	var out T
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()
	if decoder.Decode(&out) != nil {
		return out, invalid("malformed JSON object")
	}
	return out, nil
}
