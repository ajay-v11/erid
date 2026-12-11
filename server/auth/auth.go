// Package auth is Erid's sign-in: device pairing, passkeys, password plus
// authenticator code, first-time setup, sessions, and the admin operations
// behind `erid auth ...`. It owns the tables in migrations/ and nothing else.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrations returns this module's migrations for core.Migrate.
func Migrations() core.Migrations {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(err)
	}
	return core.Migrations{Module: "auth", FS: sub}
}

// Lifetimes and limits, from the auth module doc.
const (
	deviceTTL       = 400 * 24 * time.Hour // the browser cookie cap
	sessionTTL      = 90 * 24 * time.Hour
	pairCodeTTL     = 10 * time.Minute
	maxPendingCodes = 10
	maxPendingPerIP = 2
	maxSetupFails   = 5                // wrong setup codes before every outstanding one is dropped
	setupCodeTTL    = 10 * time.Minute // to redeem
	setupWindow     = 15 * time.Minute // to finish, once redeemed
	challengeTTL    = 5 * time.Minute
	maxFailures     = 5
	pauseFor        = 15 * time.Minute
	staleUnpaired   = 24 * time.Hour // unpaired devices without a live code are dropped after this
	attemptsKeep    = 180 * 24 * time.Hour

	// Touching last-use on every request would write on every request.
	deviceTouchEvery  = time.Hour
	sessionTouchEvery = 5 * time.Minute
)

// Options configures the Service.
type Options struct {
	// Origin is the exact public origin (ERID_ORIGIN). The WebAuthn RP ID is
	// its host.
	Origin string
	// Now is the clock; nil means time.Now. Tests inject their own.
	Now func() time.Time
	// Box seals the TOTP secret at rest; nil means PlainBox (step 1).
	Box SecretBox
	// Log gets structured events; never secrets. nil means discard.
	Log *slog.Logger
}

// Service is the auth module.
type Service struct {
	db       *sql.DB
	origin   string
	now      func() time.Time
	box      SecretBox
	log      *slog.Logger
	wa       *webauthn.WebAuthn
	hasher   *hasher
	ceremony *challenges
	pairing  *ipLimiter

	// afterHash, if set, runs after a password sign-in's hash and before
	// its transaction. Tests use it to change things in that window.
	afterHash func()
}

// New builds the Service. The database must already be migrated.
func New(db *sql.DB, o Options) (*Service, error) {
	u, err := url.Parse(o.Origin)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("auth: origin %q must look like https://host", o.Origin)
	}
	origin := u.Scheme + "://" + u.Host
	wa, err := webauthn.New(&webauthn.Config{
		RPID:                  u.Hostname(),
		RPDisplayName:         "Erid",
		RPOrigins:             []string{origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("auth: webauthn: %w", err)
	}
	s := &Service{
		db:       db,
		origin:   origin,
		now:      o.Now,
		box:      o.Box,
		log:      o.Log,
		wa:       wa,
		hasher:   newHasher(defaultArgon),
		ceremony: newChallenges(),
		pairing:  newIPLimiter(pairBurst, pairRefill),
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.box == nil {
		s.box = PlainBox{}
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	return s, nil
}

// Origin is the exact origin the Service was configured with.
func (s *Service) Origin() string { return s.origin }

// Errors the admin operations return; the CLI prints them.
var (
	ErrNotFound     = errors.New("not found")
	ErrCodeInvalid  = errors.New("the code is wrong or has expired")
	ErrAlreadySetUp = errors.New("sign-in is already set up; to start over run `erid auth reset-signin --keep <device-id>`")
	ErrNotPaired    = errors.New("that device isn't paired")
)

// tx runs fn in a transaction (BEGIN IMMEDIATE, see core.OpenDB). fn must
// use only tx: the pool has one connection.
func (s *Service) tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// record writes one auth_attempts row and a log line. detail must never
// hold a secret, code or password.
func (s *Service) record(ctx context.Context, ex execer, event string, ok bool, deviceID int64, ip, detail string) {
	var dev any
	if deviceID > 0 {
		dev = deviceID
	}
	if _, err := ex.ExecContext(ctx,
		`INSERT INTO auth_attempts (at, event, ok, device_id, ip, detail) VALUES (?, ?, ?, ?, ?, ?)`,
		s.now().Unix(), event, ok, dev, ip, detail); err != nil {
		s.log.Error("auth: record attempt", "event", event, "err", err)
	}
	s.log.Info("auth", "event", event, "ok", ok, "device", deviceID, "ip", ip, "detail", detail)
}

// hasCredentials reports whether any way in exists. Setup is allowed only
// while it is false.
func hasCredentials(ctx context.Context, q querier) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM owner WHERE password_hash IS NOT NULL OR totp_secret IS NOT NULL) +
		(SELECT count(*) FROM passkeys)`).Scan(&n)
	return n > 0, err
}

// credGen reads the owner's credential generation. Anything that changes
// the ways in bumps it, so a sign-in that read the old ones can tell.
func credGen(ctx context.Context, q querier) (int64, error) {
	var g int64
	err := q.QueryRowContext(ctx, `SELECT cred_gen FROM owner WHERE id = 1`).Scan(&g)
	return g, err
}

func bumpCredGen(ctx context.Context, ex execer) error {
	_, err := ex.ExecContext(ctx, `UPDATE owner SET cred_gen = cred_gen + 1 WHERE id = 1`)
	return err
}

var (
	errNoDevice  = httpErr(http.StatusUnauthorized, api.NoDevice, "this device isn't known; start pairing")
	errNotPaired = httpErr(http.StatusForbidden, api.NotPaired, "this device isn't paired yet")
)

// requirePaired checks, inside the caller's transaction, that the device
// still exists, is paired and hasn't expired. Every step that issues a
// session or adds a way in runs it just before committing.
func (s *Service) requirePaired(ctx context.Context, q querier, deviceID int64) error {
	var paired sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT paired_at FROM devices WHERE id = ? AND expires_at > ?`,
		deviceID, s.now().Unix()).Scan(&paired)
	if errors.Is(err, sql.ErrNoRows) {
		return errNoDevice
	}
	if err != nil {
		return err
	}
	if !paired.Valid {
		return errNotPaired
	}
	return nil
}

// ---- random tokens and codes ----

func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return b
}

func hashToken(tok string) []byte {
	h := sha256.Sum256([]byte(tok))
	return h[:]
}

// codeAlphabet leaves out 0/O, 1/I/L and U, so codes read and type cleanly.
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"

// newCode returns 6 characters from codeAlphabet, without the dash.
func newCode() string {
	var out [6]byte
	for i := range out {
		for {
			b := randomBytes(1)[0]
			if int(b) < 256-256%len(codeAlphabet) { // no modulo bias
				out[i] = codeAlphabet[int(b)%len(codeAlphabet)]
				break
			}
		}
	}
	return string(out[:])
}

// FormatCode shows a 6-character code as K7Q-4M2.
func FormatCode(c string) string {
	if len(c) != 6 {
		return c
	}
	return c[:3] + "-" + c[3:]
}

// normalizeCode accepts "k7q-4m2", "K7Q 4M2" or "K7Q4M2".
func normalizeCode(in string) (string, bool) {
	r := strings.NewReplacer("-", "", " ", "")
	c := strings.ToUpper(r.Replace(strings.TrimSpace(in)))
	if len(c) != 6 {
		return "", false
	}
	for i := 0; i < len(c); i++ {
		if !strings.ContainsRune(codeAlphabet, rune(c[i])) {
			return "", false
		}
	}
	return c, true
}

func unixPtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}

func unixTime(v int64) time.Time { return time.Unix(v, 0).UTC() }
