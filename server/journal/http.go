package journal

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/auth"
)

// Routes registers Journal endpoints on a mux wrapped by the global CSRF middleware.
func (s *Service) Routes(mux *http.ServeMux, a *auth.Service) {
	route := func(pattern string, handler http.HandlerFunc) {
		mux.Handle(pattern, a.RequireSession(handler))
	}
	route("GET /api/journal/days/{day}", s.handleDay)
	route("PUT /api/journal/days/{day}/entry", s.handleEntry)
	route("PUT /api/journal/days/{day}/mood", s.handleMood)
	route("DELETE /api/journal/days/{day}/mood", s.handleDeleteMood)
	route("POST /api/journal/days/{day}/moments", s.handleCreateMoment)
	route("PATCH /api/journal/moments/{id}", s.handleUpdateMoment)
	route("DELETE /api/journal/moments/{id}", s.handleDeleteMoment)
	route("POST /api/journal/photos", s.handleUpload)
	route("GET /api/journal/photos/{id}", s.handlePhoto)
	route("GET /api/journal/days", s.handleDays)
	route("GET /api/journal/search", s.handleSearch)
	route("GET /api/journal/export.zip", s.handleExport)
	mux.HandleFunc("/api/journal/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, api.NotFound, "not found")
	})
}

type requestError struct {
	status int
	code   api.ErrorCode
	msg    string
}

func (e *requestError) Error() string { return e.msg }

func invalid(msg string) error { return &requestError{http.StatusBadRequest, api.BadRequest, msg} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code api.ErrorCode, msg string) {
	writeJSON(w, status, api.Error{Error: code, Message: msg})
}

func noContent(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) respondErr(w http.ResponseWriter, op string, err error) {
	var e *requestError
	switch {
	case errors.As(err, &e):
		writeError(w, e.status, e.code, e.msg)
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, api.NotFound, "not found")
	default:
		// Do not log journal text, search queries, filenames or SQL values.
		s.log.Error("journal: request failed", "operation", op)
		writeError(w, http.StatusInternalServerError, api.Internal, "something went wrong")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeLimitedJSON(w, r, v, 64<<10, "64 KiB")
}

func decodeLimitedJSON(w http.ResponseWriter, r *http.Request, v any, limit int64, size string) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, api.PayloadTooLarge, "JSON body exceeds "+size)
		return false
	}
	if err != nil || !utf8.Valid(b) || !strings.HasPrefix(strings.TrimSpace(string(b)), "{") || json.Unmarshal(b, v) != nil {
		writeError(w, http.StatusBadRequest, api.BadRequest, "malformed JSON object")
		return false
	}
	return true
}

func validDay(day string) bool {
	date, err := time.Parse(time.DateOnly, day)
	return err == nil && date.Year() > 0 && date.Format(time.DateOnly) == day
}

func pathDay(w http.ResponseWriter, r *http.Request) (string, bool) {
	day := r.PathValue("day")
	if !validDay(day) {
		writeError(w, http.StatusBadRequest, api.BadRequest, "day must be a valid YYYY-MM-DD date")
		return "", false
	}
	return day, true
}

func pathMoment(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, api.BadRequest, "invalid moment ID")
		return 0, false
	}
	return id, true
}

// Keep FTS snippet delimiters out of stored text.
func validText(text string) bool {
	return !strings.ContainsAny(text, "\x00\x01\x02")
}
