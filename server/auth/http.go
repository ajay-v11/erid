package auth

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"

	"github.com/ajay-v11/erid/server/api"
)

const (
	deviceCookie  = "__Host-erid_device"
	sessionCookie = "__Host-erid_session"
	maxBody       = 64 << 10
)

// Routes registers the auth endpoints (see api/openapi.yaml). The whole
// handler must also be wrapped in CSRF.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/device", s.handleGetDevice)
	mux.HandleFunc("POST /api/auth/device", s.handleCreateDevice)

	mux.HandleFunc("POST /api/auth/passkey/begin", s.handlePasskeyBegin)
	mux.HandleFunc("POST /api/auth/passkey/finish", s.handlePasskeyFinish)
	mux.HandleFunc("POST /api/auth/password", s.handlePassword)

	mux.HandleFunc("POST /api/auth/setup/redeem", s.handleSetupRedeem)
	mux.HandleFunc("POST /api/auth/setup/passkey/begin", s.handleSetupPasskeyBegin)
	mux.HandleFunc("POST /api/auth/setup/passkey/finish", s.handleSetupPasskeyFinish)
	mux.HandleFunc("POST /api/auth/setup/password", s.handleSetupPassword)
	mux.HandleFunc("POST /api/auth/setup/totp", s.handleSetupTOTP)
	mux.HandleFunc("POST /api/auth/setup/confirm", s.handleSetupConfirm)

	mux.Handle("GET /api/auth/devices", s.RequireSession(http.HandlerFunc(s.handleListDevices)))
	mux.Handle("POST /api/auth/devices/{id}/signout", s.RequireSession(http.HandlerFunc(s.handleSignOutDevice)))
	mux.Handle("POST /api/auth/signout", s.RequireSession(http.HandlerFunc(s.handleSignOut)))
	mux.Handle("POST /api/auth/signout-all", s.RequireSession(http.HandlerFunc(s.handleSignOutAll)))
	mux.Handle("GET /api/auth/methods", s.RequireSession(http.HandlerFunc(s.handleMethods)))
	mux.Handle("POST /api/auth/passkeys/begin", s.RequireSession(http.HandlerFunc(s.handleAddPasskeyBegin)))
	mux.Handle("POST /api/auth/passkeys/finish", s.RequireSession(http.HandlerFunc(s.handleAddPasskeyFinish)))
}

// CSRF refuses any request that can change state (anything but GET, HEAD,
// OPTIONS) unless its Origin is exactly origin and its body is JSON.
// The journal photo upload requires multipart instead. Wrap the whole server in it.
func CSRF(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			if r.Header.Get("Origin") != origin || len(r.Header.Values("Origin")) != 1 {
				writeError(w, http.StatusForbidden, api.ForbiddenOrigin, "cross-origin request refused")
				return
			}
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			want, message := "application/json", "send JSON"
			if r.Method == http.MethodPost && r.URL.EscapedPath() == "/api/journal/photos" {
				want, message = "multipart/form-data", "send multipart/form-data"
			}
			if err != nil || mt != want {
				writeError(w, http.StatusUnsupportedMediaType, api.UnsupportedMediaType, message)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP is the caller's address. X-Forwarded-For is trusted only from
// loopback (Caddy on the same VM), and then only its last hop, which Caddy
// wrote itself.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return host
	}
	xff := r.Header.Values("X-Forwarded-For")
	if len(xff) == 0 {
		return host
	}
	hops := strings.Split(xff[len(xff)-1], ",")
	last := strings.TrimSpace(hops[len(hops)-1])
	if net.ParseIP(last) == nil {
		return host
	}
	return last
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code api.ErrorCode, msg string) {
	writeJSON(w, status, api.Error{Error: code, Message: msg})
}

func writeInternal(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, api.Internal, "something went wrong")
}

// readBody reads a capped JSON body.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		writeError(w, http.StatusBadRequest, api.BadRequest, "body too large or unreadable")
		return nil, false
	}
	return b, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	b, ok := readBody(w, r)
	if !ok {
		return false
	}
	if err := json.Unmarshal(b, v); err != nil {
		writeError(w, http.StatusBadRequest, api.BadRequest, "malformed JSON")
		return false
	}
	return true
}

// errHTTP carries an API error out of a transaction.
type errHTTP struct {
	status int
	body   api.Error
}

func (e *errHTTP) Error() string { return string(e.body.Error) + ": " + e.body.Message }

func httpErr(status int, code api.ErrorCode, msg string) *errHTTP {
	return &errHTTP{status: status, body: api.Error{Error: code, Message: msg}}
}

// errReason is the short, non-secret reason for an error, for auth_attempts.
func errReason(err error) string {
	var he *errHTTP
	if errors.As(err, &he) {
		return string(he.body.Error)
	}
	return "error"
}

// respondErr writes an errHTTP as is, and anything else as a logged 500.
func (s *Service) respondErr(w http.ResponseWriter, r *http.Request, err error) {
	var he *errHTTP
	if errors.As(err, &he) {
		writeJSON(w, he.status, he.body)
		return
	}
	s.log.Error("auth: request failed", "path", r.URL.Path, "err", err)
	writeInternal(w)
}
