package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/ajay-v11/erid/server/api"
)

// ---- admin: `erid auth setup` ----

// CreateSetupCode makes a one-time setup code, valid for 10 minutes. Older
// unredeemed codes stop working. Refused once any way in exists.
func (s *Service) CreateSetupCode(ctx context.Context) (code string, expires time.Time, err error) {
	now := s.now()
	err = s.tx(ctx, func(tx *sql.Tx) error {
		has, err := hasCredentials(ctx, tx)
		if err != nil {
			return err
		}
		if has {
			return ErrAlreadySetUp
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM setup_codes WHERE redeemed_at IS NULL`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owner SET setup_failures = 0 WHERE id = 1`); err != nil {
			return err
		}
		code = newCode()
		expires = now.Add(setupCodeTTL)
		if _, err := tx.ExecContext(ctx, `INSERT INTO setup_codes (code_hash, created_at, expires_at) VALUES (?, ?, ?)`,
			hashToken(code), now.Unix(), expires.Unix()); err != nil {
			return err
		}
		s.record(ctx, tx, "setup_code_created", true, 0, "cli", "")
		return nil
	})
	return FormatCode(code), expires.UTC(), err
}

// ---- the setup flow ----

type setupRow struct {
	id         int64
	expiresAt  int64
	passkey    sql.NullString
	password   sql.NullString
	totpSecret []byte
}

func (r *setupRow) state() api.SetupState {
	return api.SetupState{
		ExpiresAt: unixTime(r.expiresAt),
		Passkey:   r.passkey.Valid,
		Password:  r.password.Valid,
		Totp:      r.totpSecret != nil,
	}
}

var (
	errNoSetup      = httpErr(http.StatusForbidden, api.NoSetup, "redeem a setup code on this device first")
	errAlreadySetUp = httpErr(http.StatusConflict, api.AlreadySetUp, "sign-in is already set up")
)

// activeSetup loads this device's redeemed, unexpired, unused setup, after
// checking atomically (inside tx) that no way in exists yet and that the
// device is still paired.
func (s *Service) activeSetup(ctx context.Context, tx *sql.Tx, deviceID int64) (*setupRow, error) {
	if err := s.requirePaired(ctx, tx, deviceID); err != nil {
		return nil, err
	}
	has, err := hasCredentials(ctx, tx)
	if err != nil {
		return nil, err
	}
	if has {
		return nil, errAlreadySetUp
	}
	var row setupRow
	err = tx.QueryRowContext(ctx, `SELECT id, expires_at, staged_passkey, staged_password_hash, staged_totp_secret
		FROM setup_codes WHERE device_id = ? AND redeemed_at IS NOT NULL AND used_at IS NULL AND expires_at > ?
		ORDER BY id DESC LIMIT 1`, deviceID, s.now().Unix()).
		Scan(&row.id, &row.expiresAt, &row.passkey, &row.password, &row.totpSecret)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoSetup
	}
	return &row, err
}

// setupStep runs fn on this device's active setup, in one transaction, and
// replies with the resulting SetupState.
func (s *Service) setupStep(w http.ResponseWriter, r *http.Request, d *device, fn func(ctx context.Context, tx *sql.Tx, row *setupRow) error) {
	ctx := r.Context()
	var out api.SetupState
	err := s.tx(ctx, func(tx *sql.Tx) error {
		row, err := s.activeSetup(ctx, tx, d.id)
		if err != nil {
			return err
		}
		if err := fn(ctx, tx, row); err != nil {
			return err
		}
		out = row.state()
		return nil
	})
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleSetupRedeem binds a setup code to this device. Wrong codes are
// counted in the database, in the same transaction as the attempt; the
// maxSetupFails-th wrong one drops every outstanding setup code, so the
// owner has to run `erid auth setup` again.
func (s *Service) handleSetupRedeem(w http.ResponseWriter, r *http.Request) {
	var req api.CodeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ip := ClientIP(r)
	now := s.now().Unix()
	invalid := httpErr(http.StatusBadRequest, api.InvalidCode, "that code is wrong, used or expired")
	var out api.SetupState
	var fail *errHTTP
	var detail string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		has, err := hasCredentials(ctx, tx)
		if err != nil {
			return err
		}
		if has {
			return errAlreadySetUp
		}
		if code, ok := normalizeCode(req.Code); ok {
			exp := now + int64(setupWindow/time.Second)
			res, err := tx.ExecContext(ctx, `UPDATE setup_codes SET device_id = ?, redeemed_at = ?, expires_at = ?
				WHERE code_hash = ? AND redeemed_at IS NULL AND expires_at > ?`, d.id, now, exp, hashToken(code), now)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				out = api.SetupState{ExpiresAt: unixTime(exp)}
				return nil
			}
		}
		// A wrong code: count it, committed with this transaction.
		fail = invalid
		var fails int
		if err := tx.QueryRowContext(ctx, `UPDATE owner SET setup_failures = setup_failures + 1 WHERE id = 1
			RETURNING setup_failures`).Scan(&fails); err != nil {
			return err
		}
		detail = "wrong code"
		if fails >= maxSetupFails {
			if _, err := tx.ExecContext(ctx, `DELETE FROM setup_codes WHERE used_at IS NULL`); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE owner SET setup_failures = 0 WHERE id = 1`); err != nil {
				return err
			}
			detail = "wrong code; too many, setup codes cleared"
		}
		return nil
	})
	if err == nil && fail != nil {
		err = fail
	}
	if err != nil {
		if detail == "" {
			detail = errReason(err)
		}
		s.record(ctx, s.db, "setup_redeem", false, d.id, ip, detail)
		s.respondErr(w, r, err)
		return
	}
	s.record(ctx, s.db, "setup_redeem", true, d.id, ip, "")
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleSetupPasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	err := s.tx(ctx, func(tx *sql.Tx) error {
		_, err := s.activeSetup(ctx, tx, d.id)
		return err
	})
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	o, err := s.loadOwner(ctx, s.db)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	creation, sd, err := s.wa.BeginRegistration(o)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.ceremony.put(challengeKey{d.id, ceremonySetup}, challenge{data: *sd}, s.now())
	out, err := optionsJSON(creation)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleSetupPasskeyFinish(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ch, ok := s.ceremony.take(challengeKey{d.id, ceremonySetup}, s.now())
	if !ok {
		writeError(w, http.StatusBadRequest, api.PasskeyFailed, "start again")
		return
	}
	cred, err := s.createCredential(r.Context(), ch.data, body)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.setupStep(w, r, d, func(ctx context.Context, tx *sql.Tx, row *setupRow) error {
		_, err := tx.ExecContext(ctx, `UPDATE setup_codes SET staged_passkey = ? WHERE id = ?`, string(raw), row.id)
		row.passkey = sql.NullString{String: string(raw), Valid: true}
		return err
	})
}

func (s *Service) handleSetupPassword(w http.ResponseWriter, r *http.Request) {
	var req api.SetPasswordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if n := utf8.RuneCountInString(req.Password); n < minPasswordLen || n > maxPasswordLen {
		writeError(w, http.StatusBadRequest, api.WeakPassword, "use 10 to 256 characters")
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	// Check there is a setup before spending 64 MiB on a hash.
	if err := s.tx(r.Context(), func(tx *sql.Tx) error {
		_, err := s.activeSetup(r.Context(), tx, d.id)
		return err
	}); err != nil {
		s.respondErr(w, r, err)
		return
	}
	hash, err := s.hasher.hash(r.Context(), req.Password)
	if err != nil {
		s.respondHashErr(w, r, err)
		return
	}
	s.setupStep(w, r, d, func(ctx context.Context, tx *sql.Tx, row *setupRow) error {
		_, err := tx.ExecContext(ctx, `UPDATE setup_codes SET staged_password_hash = ? WHERE id = ?`, hash, row.id)
		row.password = sql.NullString{String: hash, Valid: true}
		return err
	})
}

func (s *Service) handleSetupTOTP(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	key, err := newTOTPKey()
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	sealed, err := s.box.Seal([]byte(key.Secret()))
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		row, err := s.activeSetup(ctx, tx, d.id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE setup_codes SET staged_totp_secret = ? WHERE id = ?`, sealed, row.id)
		return err
	})
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.TotpEnrollment{Uri: key.URL(), Secret: key.Secret()})
}

func (s *Service) handleSetupConfirm(w http.ResponseWriter, r *http.Request) {
	var req api.CodeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ip := ClientIP(r)
	now := s.now()
	var setCookie func(http.ResponseWriter)
	err := s.tx(ctx, func(tx *sql.Tx) error {
		row, err := s.activeSetup(ctx, tx, d.id)
		if err != nil {
			return err
		}
		if !row.password.Valid || row.totpSecret == nil {
			return httpErr(http.StatusConflict, api.StepMissing, "set the password and the authenticator first")
		}
		secret, err := s.box.Open(row.totpSecret)
		if err != nil {
			return err
		}
		step := totpStep(string(secret), req.Code, now)
		if step == 0 {
			return httpErr(http.StatusUnauthorized, api.Wrong, "that code didn't match")
		}
		if row.passkey.Valid {
			var cred webauthn.Credential
			if err := json.Unmarshal([]byte(row.passkey.String), &cred); err != nil {
				return err
			}
			if err := s.insertPasskey(ctx, tx, &cred, d.id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owner SET password_hash = ?, password_set_at = ?,
			totp_secret = ?, totp_set_at = ?, totp_last_step = ?, fail_count = 0, paused_until = 0 WHERE id = 1`,
			row.password.String, now.Unix(), row.totpSecret, now.Unix(), step); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE setup_codes SET used_at = ?, staged_passkey = NULL,
			staged_password_hash = NULL, staged_totp_secret = NULL WHERE id = ?`, now.Unix(), row.id); err != nil {
			return err
		}
		// Any other redeemed setup is now dead (hasCredentials is true), but
		// clear its staged secrets too.
		if _, err := tx.ExecContext(ctx, `DELETE FROM setup_codes WHERE used_at IS NULL`); err != nil {
			return err
		}
		if err := bumpCredGen(ctx, tx); err != nil {
			return err
		}
		setCookie, err = s.issueSession(ctx, tx, d.id, "setup")
		if err != nil {
			return err
		}
		s.record(ctx, tx, "setup_done", true, d.id, ip, map[bool]string{true: "with passkey", false: "no passkey"}[row.passkey.Valid])
		return nil
	})
	if err != nil {
		var he *errHTTP
		if errors.As(err, &he) && he.body.Error == api.Wrong {
			s.record(ctx, s.db, "setup_confirm", false, d.id, ip, "wrong code")
		}
		s.respondErr(w, r, err)
		return
	}
	setCookie(w)
	writeJSON(w, http.StatusOK, api.SignedIn{DeviceId: d.id})
}
