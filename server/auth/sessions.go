package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

// Session is what RequireSession puts in the request context.
type Session struct {
	ID       int64
	DeviceID int64
}

type ctxKey struct{}

// SessionFrom returns the session RequireSession found.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(ctxKey{}).(Session)
	return s, ok
}

func (s *Service) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		MaxAge: int(sessionTTL / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/",
		MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// issueSession replaces the device's session with a new one, inside tx.
// The cookie is written only after the caller's transaction commits, by
// calling the returned func.
func (s *Service) issueSession(ctx context.Context, tx *sql.Tx, deviceID int64, method string) (func(http.ResponseWriter), error) {
	now := s.now().Unix()
	token := base64.RawURLEncoding.EncodeToString(randomBytes(32))
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE device_id = ?`, deviceID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, device_id, method, created_at, last_used_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`, hashToken(token), deviceID, method, now, now, now+int64(sessionTTL/time.Second)); err != nil {
		return nil, err
	}
	return func(w http.ResponseWriter) { s.setSessionCookie(w, token) }, nil
}

// currentSession returns the valid session for this request, or nil. Valid
// means: the session cookie matches an unexpired session, its device is
// still paired and unexpired, and the request carries that same device's
// cookie. With a non-nil w it slides the expiry (writing at most every few
// minutes) and refreshes the cookie.
func (s *Service) currentSession(w http.ResponseWriter, r *http.Request) (*Session, error) {
	sc, err := r.Cookie(sessionCookie)
	if err != nil || sc.Value == "" {
		return nil, nil
	}
	dc, err := r.Cookie(deviceCookie)
	if err != nil || dc.Value == "" {
		return nil, nil
	}
	ctx := r.Context()
	now := s.now().Unix()
	var sess Session
	var lastUsed int64
	err = s.db.QueryRowContext(ctx, `SELECT s.id, s.device_id, s.last_used_at
		FROM sessions s JOIN devices d ON d.id = s.device_id
		WHERE s.token_hash = ? AND s.expires_at > ?
		  AND d.token_hash = ? AND d.paired_at IS NOT NULL AND d.expires_at > ?`,
		hashToken(sc.Value), now, hashToken(dc.Value), now).Scan(&sess.ID, &sess.DeviceID, &lastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if w != nil && now-lastUsed >= int64(sessionTouchEvery/time.Second) {
		if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_used_at = ?, expires_at = ? WHERE id = ?`,
			now, now+int64(sessionTTL/time.Second), sess.ID); err != nil {
			return nil, err
		}
		s.setSessionCookie(w, sc.Value)
	}
	return &sess, nil
}

// RequireSession lets a request through only with a valid session on a
// paired device (see currentSession). Other modules wrap their routes in it
// and read the session with SessionFrom.
func (s *Service) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.currentSession(w, r)
		if err != nil {
			s.respondErr(w, r, err)
			return
		}
		if sess == nil {
			writeError(w, http.StatusUnauthorized, api.Unauthorized, "sign in first")
			return
		}
		// Signed-in activity slides the device cookie too; only after the
		// session checks out, so nothing unauthenticated extends a device.
		if _, err := s.currentDevice(w, r, true); err != nil {
			s.respondErr(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, *sess)))
	})
}

func (s *Service) handleListDevices(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r.Context())
	ctx := r.Context()
	now := s.now().Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.user_agent, d.created_at, d.paired_at, d.last_seen_at, s.last_used_at
		FROM devices d LEFT JOIN sessions s ON s.device_id = d.id AND s.expires_at > ?
		WHERE d.paired_at IS NOT NULL AND d.expires_at > ?
		ORDER BY d.id = ? DESC, d.last_seen_at DESC`, now, now, sess.DeviceID)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	defer rows.Close()
	out := api.DeviceList{Devices: []api.Device{}}
	for rows.Next() {
		var d api.Device
		var created, lastSeen int64
		var paired, sessUsed sql.NullInt64
		if err := rows.Scan(&d.Id, &d.UserAgent, &created, &paired, &lastSeen, &sessUsed); err != nil {
			s.respondErr(w, r, err)
			return
		}
		d.CreatedAt, d.LastSeenAt = unixTime(created), unixTime(lastSeen)
		d.PairedAt, d.SessionLastUsedAt = unixPtr(paired), unixPtr(sessUsed)
		d.SignedIn = sessUsed.Valid
		d.Current = d.Id == sess.DeviceID
		out.Devices = append(out.Devices, d)
	}
	if err := rows.Err(); err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleSignOutDevice(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, api.NotFound, "no such device")
		return
	}
	ctx := r.Context()
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM devices WHERE id = ? AND paired_at IS NOT NULL`, id).Scan(&n); err != nil {
		s.respondErr(w, r, err)
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, api.NotFound, "no such device")
		return
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE device_id = ?`, id); err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.record(ctx, s.db, "signout_device", true, id, ClientIP(r), "")
	if sess, _ := SessionFrom(ctx); sess.DeviceID == id {
		clearSessionCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleSignOut(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	ctx := r.Context()
	sess, _ := SessionFrom(ctx)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sess.ID); err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.record(ctx, s.db, "signout", true, sess.DeviceID, ClientIP(r), "")
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleSignOutAll(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	ctx := r.Context()
	sess, _ := SessionFrom(ctx)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.record(ctx, s.db, "signout_all", true, sess.DeviceID, ClientIP(r), "")
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleMethods(w http.ResponseWriter, r *http.Request) {
	m, err := s.methods(r.Context())
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Service) methods(ctx context.Context) (api.Methods, error) {
	out := api.Methods{Passkeys: []api.Passkey{}}
	var pw, tp sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT password_set_at, totp_set_at FROM owner WHERE id = 1`).Scan(&pw, &tp); err != nil {
		return out, err
	}
	out.PasswordSetAt, out.TotpSetAt = unixPtr(pw), unixPtr(tp)
	rows, err := s.db.QueryContext(ctx, `SELECT id, created_at, last_used_at, device_id FROM passkeys ORDER BY id`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var p api.Passkey
		var created int64
		var used, dev sql.NullInt64
		if err := rows.Scan(&p.Id, &created, &used, &dev); err != nil {
			return out, err
		}
		p.CreatedAt, p.LastUsedAt = unixTime(created), unixPtr(used)
		if dev.Valid {
			p.DeviceId = &dev.Int64
		}
		out.Passkeys = append(out.Passkeys, p)
	}
	return out, rows.Err()
}
