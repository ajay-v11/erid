package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

type device struct {
	id          int64
	userAgent   string
	ip          string
	createdAt   int64
	lastSeenAt  int64
	pairCode    sql.NullString
	pairExpires sql.NullInt64
	pairedAt    sql.NullInt64
}

func (d *device) paired() bool { return d.pairedAt.Valid }

const deviceCols = `id, user_agent, ip, created_at, last_seen_at, pair_code, pair_expires_at, paired_at`

func scanDevice(row interface{ Scan(...any) error }) (*device, error) {
	var d device
	err := row.Scan(&d.id, &d.userAgent, &d.ip, &d.createdAt, &d.lastSeenAt, &d.pairCode, &d.pairExpires, &d.pairedAt)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) setDeviceCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: deviceCookie, Value: token, Path: "/",
		MaxAge: int(deviceTTL / time.Second), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// currentDevice returns the device behind the request's device cookie, or
// nil if there is none (or it expired). With touch it slides the device's
// expiry, writing at most once an hour, and refreshes the cookie when it
// does. Only same-origin POSTs and signed-in requests touch: a cross-site
// GET (the cookie is SameSite=Lax) must not keep a device alive.
func (s *Service) currentDevice(w http.ResponseWriter, r *http.Request, touch bool) (*device, error) {
	c, err := r.Cookie(deviceCookie)
	if err != nil || c.Value == "" {
		return nil, nil
	}
	ctx := r.Context()
	now := s.now().Unix()
	d, err := scanDevice(s.db.QueryRowContext(ctx,
		`SELECT `+deviceCols+` FROM devices WHERE token_hash = ? AND expires_at > ?`, hashToken(c.Value), now))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if touch && now-d.lastSeenAt >= int64(deviceTouchEvery/time.Second) {
		if _, err := s.db.ExecContext(ctx, `UPDATE devices SET last_seen_at = ?, expires_at = ? WHERE id = ?`,
			now, now+int64(deviceTTL/time.Second), d.id); err != nil {
			return nil, err
		}
		d.lastSeenAt = now
		if w != nil {
			s.setDeviceCookie(w, c.Value)
		}
	}
	return d, nil
}

// pairedDevice is currentDevice that also writes the error for a missing
// or unpaired device. These checks come before any hashing or counting.
// Only POST handlers (behind CSRF) call it, so it touches the device.
func (s *Service) pairedDevice(w http.ResponseWriter, r *http.Request) (*device, bool) {
	d, err := s.currentDevice(w, r, true)
	if err != nil {
		s.respondErr(w, r, err)
		return nil, false
	}
	if d == nil {
		s.respondErr(w, r, errNoDevice)
		return nil, false
	}
	if !d.paired() {
		s.respondErr(w, r, errNotPaired)
		return nil, false
	}
	return d, true
}

// deviceState builds the DeviceState response.
func (s *Service) deviceState(r *http.Request, d *device) (api.DeviceState, error) {
	ctx := r.Context()
	now := s.now()
	st := api.DeviceState{Id: d.id}
	switch {
	case d.paired():
		st.Status = api.Paired
	case d.pairCode.Valid && d.pairExpires.Int64 > now.Unix():
		st.Status = api.Pending
		st.Pairing = &api.PairingCode{Code: FormatCode(d.pairCode.String), ExpiresAt: unixTime(d.pairExpires.Int64)}
	default:
		st.Status = api.Expired
	}
	if !d.paired() {
		return st, nil
	}
	has, err := hasCredentials(ctx, s.db)
	if err != nil {
		return st, err
	}
	needed := !has
	st.SetupNeeded = &needed
	var paused int64
	if err := s.db.QueryRowContext(ctx, `SELECT paused_until FROM owner WHERE id = 1`).Scan(&paused); err != nil {
		return st, err
	}
	if paused > now.Unix() {
		st.PasswordPause = &api.PasswordPause{Until: unixTime(paused), RetryAfterSeconds: int(paused - now.Unix())}
	}
	sess, err := s.currentSession(nil, r)
	if err != nil {
		return st, err
	}
	st.SignedIn = sess != nil && sess.DeviceID == d.id
	return st, nil
}

// handleGetDevice is read-only: no cookie refresh, no expiry slide.
func (s *Service) handleGetDevice(w http.ResponseWriter, r *http.Request) {
	d, err := s.currentDevice(w, r, false)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.writeDeviceState(w, r, d)
}

func (s *Service) writeDeviceState(w http.ResponseWriter, r *http.Request, d *device) {
	if d == nil {
		s.respondErr(w, r, errNoDevice)
		return
	}
	st, err := s.deviceState(r, d)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleCreateDevice is the one endpoint anyone can write to, so it is
// rate limited per client (before any database work) and capped: at most
// maxPendingCodes waiting codes in all, maxPendingPerIP per client.
func (s *Service) handleCreateDevice(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	ctx := r.Context()
	ip := ClientIP(r)
	key := ipKey(ip)
	if ok, wait := s.pairing.allow(key, s.now()); !ok {
		e := httpErr(http.StatusTooManyRequests, api.RateLimited, "too many pairing requests; try again later")
		secs := int(wait / time.Second)
		e.body.RetryAfterSeconds = &secs
		s.refusePairing(w, r, 0, ip, key, e)
		return
	}
	d, err := s.currentDevice(w, r, true)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	now := s.now().Unix()
	if d != nil && (d.paired() || (d.pairCode.Valid && d.pairExpires.Int64 > now)) {
		s.writeDeviceState(w, r, d)
		return
	}
	ua := r.UserAgent()
	if len(ua) > 512 {
		ua = ua[:512]
	}
	var token string
	var id int64
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var pending, mine int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE pair_ip_key = ?)
			FROM devices WHERE paired_at IS NULL AND pair_expires_at > ?`, key, now).Scan(&pending, &mine); err != nil {
			return err
		}
		if pending >= maxPendingCodes {
			return httpErr(http.StatusTooManyRequests, api.TooManyPending, "too many devices waiting; try again in a few minutes")
		}
		if mine >= maxPendingPerIP {
			return httpErr(http.StatusTooManyRequests, api.TooManyPending, "too many devices waiting from this network; try again in a few minutes")
		}
		code, err := s.freeCode(ctx, tx)
		if err != nil {
			return err
		}
		exp := now + int64(pairCodeTTL/time.Second)
		if d != nil { // expired code: issue a new one
			id = d.id
			_, err = tx.ExecContext(ctx, `UPDATE devices SET pair_code = ?, pair_expires_at = ?, ip = ?, pair_ip_key = ? WHERE id = ?`,
				code, exp, ip, key, d.id)
			return err
		}
		token = base64.RawURLEncoding.EncodeToString(randomBytes(32))
		res, err := tx.ExecContext(ctx, `INSERT INTO devices
			(token_hash, user_agent, ip, created_at, last_seen_at, expires_at, pair_code, pair_expires_at, pair_ip_key)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			hashToken(token), ua, ip, now, now, now+int64(deviceTTL/time.Second), code, exp, key)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		var devID int64
		if d != nil {
			devID = d.id
		}
		s.refusePairing(w, r, devID, ip, key, err)
		return
	}
	s.record(ctx, s.db, "pairing_request", true, id, ip, ua)
	if token != "" {
		s.setDeviceCookie(w, token)
	}
	d, err = scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices WHERE id = ?`, id))
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.writeDeviceState(w, r, d)
}

// refusePairing answers a refused pairing request and logs it with the
// real reason, at most once a minute per client so a flood can't fill
// auth_attempts.
func (s *Service) refusePairing(w http.ResponseWriter, r *http.Request, deviceID int64, ip, key string, err error) {
	if s.pairing.shouldLog(key, s.now()) {
		s.record(r.Context(), s.db, "pairing_request", false, deviceID, ip, "refused: "+errReason(err))
	}
	s.respondErr(w, r, err)
}

// freeCode picks a pairing code no live device holds.
func (s *Service) freeCode(ctx context.Context, tx *sql.Tx) (string, error) {
	for range 20 {
		c := newCode()
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM devices WHERE pair_code = ?`, c).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return c, nil
		}
	}
	return "", errors.New("auth: no free pairing code")
}

// ---- admin operations (the `erid auth` CLI) ----

// DeviceInfo describes a device for the CLI.
type DeviceInfo struct {
	ID         int64
	UserAgent  string
	IP         string
	CreatedAt  time.Time
	LastSeenAt time.Time
	PairedAt   *time.Time
	PairExpiry *time.Time // pending devices
	SignedIn   bool
}

// PendingDevice returns the device waiting with this pairing code.
func (s *Service) PendingDevice(ctx context.Context, code string) (DeviceInfo, error) {
	c, ok := normalizeCode(code)
	if !ok {
		return DeviceInfo{}, ErrCodeInvalid
	}
	d, err := scanDevice(s.db.QueryRowContext(ctx, `SELECT `+deviceCols+` FROM devices
		WHERE pair_code = ? AND pair_expires_at > ? AND paired_at IS NULL`, c, s.now().Unix()))
	if errors.Is(err, sql.ErrNoRows) {
		return DeviceInfo{}, ErrCodeInvalid
	}
	if err != nil {
		return DeviceInfo{}, err
	}
	return DeviceInfo{
		ID: d.id, UserAgent: d.userAgent, IP: d.ip,
		CreatedAt: unixTime(d.createdAt), LastSeenAt: unixTime(d.lastSeenAt), PairExpiry: unixPtr(d.pairExpires),
	}, nil
}

// ApproveDevice pairs device id, the one PendingDevice showed, only if it
// is still waiting with this code.
func (s *Service) ApproveDevice(ctx context.Context, id int64, code string) error {
	c, ok := normalizeCode(code)
	if !ok {
		return ErrCodeInvalid
	}
	now := s.now().Unix()
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE devices SET paired_at = ?, pair_code = NULL, pair_expires_at = NULL, pair_ip_key = NULL
			WHERE id = ? AND pair_code = ? AND pair_expires_at > ? AND paired_at IS NULL AND expires_at > ?`, now, id, c, now, now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrCodeInvalid
		}
		s.record(ctx, tx, "pairing_approved", true, id, "cli", "")
		return nil
	})
}

// Devices lists every device, paired or waiting.
func (s *Service) Devices(ctx context.Context) ([]DeviceInfo, error) {
	now := s.now().Unix()
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.user_agent, d.ip, d.created_at, d.last_seen_at, d.pair_code, d.pair_expires_at, d.paired_at,
		EXISTS (SELECT 1 FROM sessions s WHERE s.device_id = d.id AND s.expires_at > ?)
		FROM devices d WHERE d.expires_at > ? ORDER BY d.id`, now, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceInfo
	for rows.Next() {
		var d device
		var signedIn bool
		if err := rows.Scan(&d.id, &d.userAgent, &d.ip, &d.createdAt, &d.lastSeenAt, &d.pairCode, &d.pairExpires, &d.pairedAt, &signedIn); err != nil {
			return nil, err
		}
		info := DeviceInfo{ID: d.id, UserAgent: d.userAgent, IP: d.ip, CreatedAt: unixTime(d.createdAt),
			LastSeenAt: unixTime(d.lastSeenAt), PairedAt: unixPtr(d.pairedAt), SignedIn: signedIn}
		if !d.paired() && d.pairExpires.Valid && d.pairExpires.Int64 > now {
			info.PairExpiry = unixPtr(d.pairExpires)
		}
		out = append(out, info)
	}
	return out, rows.Err()
}

// RemoveDevice unpairs and forgets a device; its session goes with it.
func (s *Service) RemoveDevice(ctx context.Context, id int64) error {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM devices WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		s.record(ctx, tx, "device_removed", true, id, "cli", "")
		return nil
	})
	if err == nil {
		// Only reaches challenges held by this process; a running server
		// still refuses them, since the device row is gone and ids are
		// never reused.
		s.ceremony.clearDevice(id)
	}
	return err
}
