package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

func pausedErr(until, now int64) *errHTTP {
	e := httpErr(http.StatusTooManyRequests, api.Paused, "password sign-in is paused")
	left := int(until - now)
	e.body.RetryAfterSeconds = &left
	return e
}

// respondHashErr answers a failed wait for a hash slot: 429 busy when the
// queue is full, nothing at all when the client went away.
func (s *Service) respondHashErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	s.respondErr(w, r, err)
}

// handlePassword signs in with password + authenticator code. Order:
// paired device (else refused before anything is hashed or counted), set
// up, not paused, a hash slot (bounded queue), not paused again, then both
// checks, then one transaction that re-checks that the ways in and the
// device haven't changed meanwhile and updates the counter.
func (s *Service) handlePassword(w http.ResponseWriter, r *http.Request) {
	var req api.PasswordSignInRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ip := ClientIP(r)

	var hash sql.NullString
	var sealed []byte
	var gen int64
	readOwner := func() (paused int64, err error) {
		err = s.db.QueryRowContext(ctx, `SELECT password_hash, totp_secret, cred_gen, paused_until FROM owner WHERE id = 1`).
			Scan(&hash, &sealed, &gen, &paused)
		return paused, err
	}
	// checkPause refuses while paused; it runs before queueing for a hash
	// slot and again once one is held, since the wait can be long.
	checkPause := func() bool {
		paused, err := readOwner()
		if err != nil {
			s.respondErr(w, r, err)
			return false
		}
		if !hash.Valid || sealed == nil {
			writeError(w, http.StatusConflict, api.SetupNeeded, "sign-in isn't set up yet")
			return false
		}
		if now := s.now().Unix(); paused > now {
			s.record(ctx, s.db, "signin_password", false, d.id, ip, "paused")
			s.respondErr(w, r, pausedErr(paused, now))
			return false
		}
		return true
	}
	if !checkPause() {
		return
	}
	release, err := s.hasher.acquire(ctx)
	if err != nil {
		s.respondHashErr(w, r, err)
		return
	}
	if !checkPause() {
		release()
		return
	}
	pwOK, err := s.hasher.verifyHeld(req.Password, hash.String)
	release()
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	secret, err := s.box.Open(sealed)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	now := s.now()
	step := totpStep(string(secret), req.Code, now)
	if s.afterHash != nil {
		s.afterHash()
	}

	var setCookie func(http.ResponseWriter)
	var fail *errHTTP
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var lastStep, fails, pausedUntil, genNow int64
		if err := tx.QueryRowContext(ctx, `SELECT totp_last_step, fail_count, paused_until, cred_gen FROM owner WHERE id = 1`).
			Scan(&lastStep, &fails, &pausedUntil, &genNow); err != nil {
			return err
		}
		if genNow != gen { // reset or changed while hashing: what we checked is stale
			has, err := hasCredentials(ctx, tx)
			if err != nil {
				return err
			}
			if !has {
				fail = httpErr(http.StatusConflict, api.SetupNeeded, "sign-in isn't set up yet")
			} else {
				fail = httpErr(http.StatusUnauthorized, api.Wrong, "the password or the code didn't match")
			}
			return nil
		}
		if err := s.requirePaired(ctx, tx, d.id); err != nil {
			return err
		}
		if pausedUntil > now.Unix() { // another request tipped it over meanwhile
			fail = pausedErr(pausedUntil, now.Unix())
			return nil
		}
		if pwOK && step > lastStep {
			if _, err := tx.ExecContext(ctx, `UPDATE owner SET fail_count = 0, totp_last_step = ? WHERE id = 1`, step); err != nil {
				return err
			}
			var err error
			setCookie, err = s.issueSession(ctx, tx, d.id, "password")
			return err
		}
		fails++
		if fails >= maxFailures {
			until := now.Add(pauseFor).Unix()
			if _, err := tx.ExecContext(ctx, `UPDATE owner SET fail_count = 0, paused_until = ? WHERE id = 1`, until); err != nil {
				return err
			}
			fail = pausedErr(until, now.Unix())
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE owner SET fail_count = ? WHERE id = 1`, fails); err != nil {
			return err
		}
		left := int(maxFailures - fails)
		fail = httpErr(http.StatusUnauthorized, api.Wrong, "the password or the code didn't match")
		fail.body.TriesLeft = &left
		return nil
	})
	if err == nil && fail != nil {
		err = fail
	}
	if err != nil {
		s.record(ctx, s.db, "signin_password", false, d.id, ip, errReason(err))
		s.respondErr(w, r, err)
		return
	}
	s.record(ctx, s.db, "signin_password", true, d.id, ip, "")
	setCookie(w)
	writeJSON(w, http.StatusOK, api.SignedIn{DeviceId: d.id})
}

// ---- admin: lost phone ----

// ResetSignin clears every way in (passkeys, password, authenticator), ends
// every session and unpairs every device except keep, which must be paired
// and unexpired. Setup then runs again on keep. In-flight sign-ins fail:
// the credential generation moves on.
func (s *Service) ResetSignin(ctx context.Context, keep int64) error {
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM devices WHERE id = ? AND paired_at IS NOT NULL AND expires_at > ?`,
			keep, s.now().Unix()).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotPaired
		}
		for _, q := range []string{
			`DELETE FROM passkeys`,
			`UPDATE owner SET password_hash = NULL, password_set_at = NULL, totp_secret = NULL, totp_set_at = NULL,
				totp_last_step = 0, fail_count = 0, paused_until = 0, setup_failures = 0, cred_gen = cred_gen + 1 WHERE id = 1`,
			`DELETE FROM sessions`,
			`DELETE FROM setup_codes`,
		} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM devices WHERE id != ?`, keep); err != nil {
			return err
		}
		s.record(ctx, tx, "reset_signin", true, keep, "cli", "kept one device")
		return nil
	})
	if err == nil {
		s.ceremony.clearAll() // this process's only; see RemoveDevice
	}
	return err
}

// ---- clean-up ----

// Prune deletes expired sessions, devices, codes and old log rows.
func (s *Service) Prune(ctx context.Context) error {
	now := s.now()
	n := now.Unix()
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM sessions WHERE expires_at <= ?`, []any{n}},
			{`DELETE FROM devices WHERE expires_at <= ?`, []any{n}},
			{`DELETE FROM devices WHERE paired_at IS NULL AND (pair_expires_at IS NULL OR pair_expires_at <= ?)`,
				[]any{now.Add(-staleUnpaired).Unix()}},
			{`UPDATE devices SET pair_code = NULL WHERE paired_at IS NULL AND pair_expires_at <= ?`, []any{n}},
			{`DELETE FROM setup_codes WHERE expires_at <= ? OR used_at IS NOT NULL`, []any{n}},
			{`DELETE FROM auth_attempts WHERE at <= ?`, []any{now.Add(-attemptsKeep).Unix()}},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
				return err
			}
		}
		return nil
	})
}

// RunPruner calls Prune every interval until ctx ends.
func (s *Service) RunPruner(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.Prune(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("auth: prune", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
