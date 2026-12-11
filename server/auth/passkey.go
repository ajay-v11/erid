package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/ajay-v11/erid/server/api"
)

// ---- challenges: single use, in memory, 5 minutes, bound to a device ----
//
// Keyed by device id, which is never reused (AUTOINCREMENT). A challenge
// also carries what its finish must find unchanged: the session that asked
// (adding a passkey) and the credential generation (sign-in).

type ceremonyKind string

const (
	ceremonySignIn   ceremonyKind = "signin"
	ceremonySetup    ceremonyKind = "setup"
	ceremonyRegister ceremonyKind = "register"
)

type challengeKey struct {
	device int64
	kind   ceremonyKind
}

type challenge struct {
	data    webauthn.SessionData
	session int64 // ceremonyRegister: the session that began it
	gen     int64 // ceremonySignIn: owner.cred_gen at begin
	expires time.Time
}

type challenges struct {
	mu sync.Mutex
	m  map[challengeKey]challenge
}

func newChallenges() *challenges { return &challenges{m: map[challengeKey]challenge{}} }

// put stores a challenge, replacing any earlier one for the same device and
// ceremony, and drops expired ones.
func (c *challenges) put(k challengeKey, ch challenge, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, v := range c.m {
		if !now.Before(v.expires) {
			delete(c.m, key)
		}
	}
	ch.expires = now.Add(challengeTTL)
	c.m[k] = ch
}

// take removes and returns the challenge; expired ones don't count.
func (c *challenges) take(k challengeKey, now time.Time) (challenge, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[k]
	delete(c.m, k)
	if !ok || !now.Before(v.expires) {
		return challenge{}, false
	}
	return v, true
}

// clearDevice drops every challenge of one device (it was removed).
func (c *challenges) clearDevice(id int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.m {
		if key.device == id {
			delete(c.m, key)
		}
	}
}

// clearAll drops every challenge (sign-in was reset).
func (c *challenges) clearAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.m)
}

// ---- the owner as a WebAuthn user ----

type owner struct {
	id    []byte
	creds []webauthn.Credential
}

func (o *owner) WebAuthnID() []byte                         { return o.id }
func (o *owner) WebAuthnName() string                       { return "owner" }
func (o *owner) WebAuthnDisplayName() string                { return "Erid" }
func (o *owner) WebAuthnCredentials() []webauthn.Credential { return o.creds }

func (s *Service) loadOwner(ctx context.Context, q interface {
	querier
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (*owner, error) {
	o := &owner{}
	if err := q.QueryRowContext(ctx, `SELECT webauthn_id FROM owner WHERE id = 1`).Scan(&o.id); err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT credential FROM passkeys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, err
		}
		o.creds = append(o.creds, c)
	}
	return o, rows.Err()
}

func optionsJSON(v any) (api.WebAuthnOptions, error) {
	var out api.WebAuthnOptions
	b, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

func passkeyFailed(msg string) *errHTTP {
	return httpErr(http.StatusUnauthorized, api.PasskeyFailed, msg)
}

// ---- sign in ----

func (s *Service) handlePasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM passkeys`).Scan(&n); err != nil {
		s.respondErr(w, r, err)
		return
	}
	if n == 0 {
		has, err := hasCredentials(ctx, s.db)
		if err != nil {
			s.respondErr(w, r, err)
			return
		}
		if !has {
			writeError(w, http.StatusConflict, api.SetupNeeded, "sign-in isn't set up yet")
			return
		}
	}
	gen, err := credGen(ctx, s.db)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	assertion, sd, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.ceremony.put(challengeKey{d.id, ceremonySignIn}, challenge{data: *sd, gen: gen}, s.now())
	out, err := optionsJSON(assertion)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handlePasskeyFinish(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	d, ok := s.pairedDevice(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ip := ClientIP(r)
	ch, ok := s.ceremony.take(challengeKey{d.id, ceremonySignIn}, s.now())
	if !ok {
		s.record(ctx, s.db, "signin_passkey", false, d.id, ip, "no or expired challenge")
		s.respondErr(w, r, passkeyFailed("start again"))
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		s.record(ctx, s.db, "signin_passkey", false, d.id, ip, "unparseable response")
		s.respondErr(w, r, passkeyFailed("that passkey response couldn't be read"))
		return
	}
	var setCookie func(http.ResponseWriter)
	err = s.tx(ctx, func(tx *sql.Tx) error {
		// Sign-in was reset or changed since begin, or the device was
		// removed or unpaired: no session.
		if gen, err := credGen(ctx, tx); err != nil {
			return err
		} else if gen != ch.gen {
			return passkeyFailed("start again")
		}
		if err := s.requirePaired(ctx, tx, d.id); err != nil {
			return err
		}
		o, err := s.loadOwner(ctx, tx)
		if err != nil {
			return err
		}
		handler := func(rawID, userHandle []byte) (webauthn.User, error) {
			if !bytes.Equal(userHandle, o.id) {
				return nil, errors.New("unknown user")
			}
			return o, nil
		}
		_, cred, err := s.wa.ValidatePasskeyLogin(handler, ch.data, parsed)
		if err != nil {
			s.log.Info("auth: passkey sign-in refused", "device", d.id, "reason", err.Error())
			return passkeyFailed("that passkey didn't work")
		}
		// A sign count of 0 (synced passkeys) is fine; a counter that goes
		// backwards from a non-zero value means a cloned key.
		if cred.Authenticator.CloneWarning {
			s.log.Warn("auth: passkey sign count went backwards", "device", d.id)
			return passkeyFailed("that passkey didn't work")
		}
		raw, err := json.Marshal(cred)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE passkeys SET credential = ?, last_used_at = ? WHERE credential_id = ?`,
			string(raw), s.now().Unix(), cred.ID); err != nil {
			return err
		}
		setCookie, err = s.issueSession(ctx, tx, d.id, "passkey")
		return err
	})
	if err != nil {
		s.record(ctx, s.db, "signin_passkey", false, d.id, ip, errReason(err))
		s.respondErr(w, r, err)
		return
	}
	s.record(ctx, s.db, "signin_passkey", true, d.id, ip, "")
	setCookie(w)
	writeJSON(w, http.StatusOK, api.SignedIn{DeviceId: d.id})
}

// ---- add a passkey later (signed in) ----

func (s *Service) handleAddPasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	ctx := r.Context()
	sess, _ := SessionFrom(ctx)
	o, err := s.loadOwner(ctx, s.db)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	var exclude []protocol.CredentialDescriptor
	for _, c := range o.creds {
		exclude = append(exclude, c.Descriptor())
	}
	creation, sd, err := s.wa.BeginRegistration(o, webauthn.WithExclusions(exclude))
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.ceremony.put(challengeKey{sess.DeviceID, ceremonyRegister}, challenge{data: *sd, session: sess.ID}, s.now())
	out, err := optionsJSON(creation)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleAddPasskeyFinish(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	sess, _ := SessionFrom(ctx)
	ch, ok := s.ceremony.take(challengeKey{sess.DeviceID, ceremonyRegister}, s.now())
	if !ok || ch.session != sess.ID {
		writeError(w, http.StatusBadRequest, api.PasskeyFailed, "start again")
		return
	}
	cred, err := s.createCredential(ctx, ch.data, body)
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		// The session that began this must still be valid, on a device that
		// is still paired: signing out, removing the device or a reset in
		// between ends the ceremony.
		if err := s.requireSessionLive(ctx, tx, ch.session, sess.DeviceID); err != nil {
			return err
		}
		if err := s.insertPasskey(ctx, tx, cred, sess.DeviceID); err != nil {
			return err
		}
		s.record(ctx, tx, "passkey_added", true, sess.DeviceID, ClientIP(r), "")
		return nil
	})
	if err != nil {
		s.respondErr(w, r, err)
		return
	}
	s.handleMethods(w, r)
}

// requireSessionLive checks, inside tx, that session id is still valid on
// deviceID and that the device is still paired and unexpired.
func (s *Service) requireSessionLive(ctx context.Context, q querier, id, deviceID int64) error {
	now := s.now().Unix()
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM sessions s JOIN devices d ON d.id = s.device_id
		WHERE s.id = ? AND s.device_id = ? AND s.expires_at > ?
		  AND d.paired_at IS NOT NULL AND d.expires_at > ?`, id, deviceID, now, now).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return httpErr(http.StatusUnauthorized, api.Unauthorized, "sign in first")
	}
	return nil
}

// createCredential verifies a registration response against sd.
func (s *Service) createCredential(ctx context.Context, sd webauthn.SessionData, body []byte) (*webauthn.Credential, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body)
	if err != nil {
		return nil, httpErr(http.StatusBadRequest, api.PasskeyFailed, "that passkey response couldn't be read")
	}
	o, err := s.loadOwner(ctx, s.db)
	if err != nil {
		return nil, err
	}
	cred, err := s.wa.CreateCredential(o, sd, parsed)
	if err != nil {
		s.log.Info("auth: passkey registration refused", "reason", err.Error())
		return nil, httpErr(http.StatusBadRequest, api.PasskeyFailed, "that passkey couldn't be created")
	}
	return cred, nil
}

func (s *Service) insertPasskey(ctx context.Context, tx *sql.Tx, cred *webauthn.Credential, deviceID int64) error {
	raw, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO passkeys (credential_id, credential, device_id, created_at) VALUES (?, ?, ?, ?)`,
		cred.ID, string(raw), deviceID, s.now().Unix()); err != nil {
		return err
	}
	return bumpCredGen(ctx, tx)
}
