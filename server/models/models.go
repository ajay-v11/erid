// Package models manages AI providers and their sealed API keys, the model
// catalogue, which model each profile uses (with a fallback), and a usage
// log with costs and a monthly budget. It hands the agent engine a ready
// client: Client(profile) or ClientFor(modelID, profile).
//
// It owns the tables in migrations/ and nothing else. It is optional: with
// no master key the server runs without it.
package models

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models/llm"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations returns this module's migrations for core.Migrate.
func Migrations() core.Migrations {
	fsys, _ := fs.Sub(migrations, "migrations")
	return core.Migrations{Module: "models", FS: fsys}
}

// Profiles are the jobs that each get a default model.
var Profiles = []string{"main", "private", "nightly_plan", "summaries"}

// ProfilePrivate is private Rocky: its usage rows never carry a chat ID.
const ProfilePrivate = "private"

// keyPurpose binds sealed API keys to their use (see core.Box).
const keyPurpose = "models/provider-api-key"

type Options struct {
	Box      *core.Box
	Timezone *time.Location
	Now      func() time.Time
	Log      *slog.Logger
}

type Service struct {
	db  *sql.DB
	box *core.Box
	tz  *time.Location
	now func() time.Time
	log *slog.Logger
}

// New builds the service. The database must already be migrated.
func New(db *sql.DB, o Options) (*Service, error) {
	if o.Box == nil || o.Timezone == nil {
		return nil, errors.New("models: master key and timezone are required")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Service{db: db, box: o.Box, tz: o.Timezone, now: o.Now, log: o.Log}, nil
}

var (
	// ErrNotFound: no such provider, model or profile.
	ErrNotFound = errors.New("not found")
	// ErrInUse: a provider still has models, or a model is a default.
	ErrInUse = errors.New("in use")
	// ErrExists: the name (provider) or provider+model (catalogue) is taken.
	ErrExists = errors.New("already exists")
	// ErrNoModel: the profile has no model set.
	ErrNoModel = errors.New("no model set for this profile")
)

// InvalidError is a validation failure; its message is safe to show.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &InvalidError{fmt.Sprintf(format, a...)} }

// ---- providers ----

// Provider never carries the API key, only a masked hint.
type Provider struct {
	ID        int64
	Name      string
	Kind      string
	BaseURL   string
	HasKey    bool
	KeyHint   string
	CreatedAt time.Time
	UpdatedAt time.Time
	Test      *TestResult
}

// ProviderInput: nil fields stay unchanged on update. Kind is set on
// create only (default openai).
type ProviderInput struct {
	Name    *string
	Kind    *string
	BaseURL *string
	APIKey  *string
}

const providerCols = `id, name, kind, base_url, api_key IS NOT NULL, key_hint, created_at, updated_at, tested_at, test_ok, test_error`

func scanProvider(sc interface{ Scan(...any) error }) (Provider, error) {
	var p Provider
	var created, updated int64
	var testedAt sql.NullInt64
	var testOK sql.NullBool
	var testErr sql.NullString
	err := sc.Scan(&p.ID, &p.Name, &p.Kind, &p.BaseURL, &p.HasKey, &p.KeyHint, &created, &updated, &testedAt, &testOK, &testErr)
	if err != nil {
		return p, err
	}
	p.CreatedAt, p.UpdatedAt = time.Unix(created, 0), time.Unix(updated, 0)
	if testedAt.Valid {
		p.Test = &TestResult{OK: testOK.Bool, Error: testErr.String, At: time.Unix(testedAt.Int64, 0)}
	}
	return p, nil
}

func (s *Service) Providers(ctx context.Context) ([]Provider, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+providerCols+` FROM providers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Provider{}
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) Provider(ctx context.Context, id int64) (Provider, error) {
	p, err := scanProvider(s.db.QueryRowContext(ctx, `SELECT `+providerCols+` FROM providers WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Service) CreateProvider(ctx context.Context, in ProviderInput) (Provider, error) {
	if in.Name == nil || in.BaseURL == nil || in.APIKey == nil {
		return Provider{}, invalid("name, base_url and api_key are required")
	}
	name, base, err := checkProvider(*in.Name, *in.BaseURL)
	if err != nil {
		return Provider{}, err
	}
	kind := llm.KindOpenAI
	if in.Kind != nil {
		kind = *in.Kind
	}
	if !slices.Contains(llm.Kinds, kind) {
		return Provider{}, invalid("kind must be one of %s", strings.Join(llm.Kinds, ", "))
	}
	sealed, hint, err := s.sealKey(*in.APIKey)
	if err != nil {
		return Provider{}, err
	}
	now := s.now().Unix()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO providers (name, kind, base_url, api_key, key_hint, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		name, kind, base, sealed, hint, now, now)
	if err != nil {
		return Provider{}, constraintErr(err)
	}
	id, _ := res.LastInsertId()
	return s.Provider(ctx, id)
}

func (s *Service) UpdateProvider(ctx context.Context, id int64, in ProviderInput) (Provider, error) {
	p, err := s.Provider(ctx, id)
	if err != nil {
		return p, err
	}
	if in.Kind != nil && *in.Kind != p.Kind {
		return p, invalid("kind can't change; add a new provider instead")
	}
	name, base := p.Name, p.BaseURL
	if in.Name != nil {
		name = *in.Name
	}
	if in.BaseURL != nil {
		base = *in.BaseURL
	}
	name, base, err = checkProvider(name, base)
	if err != nil {
		return p, err
	}
	now := s.now().Unix()
	// A new address or key makes the last test meaningless.
	retest := base != p.BaseURL || in.APIKey != nil
	q := `UPDATE providers SET name = ?, base_url = ?, updated_at = ?`
	args := []any{name, base, now}
	if in.APIKey != nil {
		sealed, hint, err := s.sealKey(*in.APIKey)
		if err != nil {
			return p, err
		}
		q += `, api_key = ?, key_hint = ?`
		args = append(args, sealed, hint)
	}
	if retest {
		q += `, tested_at = NULL, test_ok = NULL, test_error = NULL`
	}
	if _, err := s.db.ExecContext(ctx, q+` WHERE id = ?`, append(args, id)...); err != nil {
		return p, constraintErr(err)
	}
	return s.Provider(ctx, id)
}

func (s *Service) DeleteProvider(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, id)
	if err != nil {
		return constraintErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func checkProvider(name, base string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || !printable(name) {
		return "", "", invalid("name must be 1 to 60 printable characters")
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(base) > 300 {
		return "", "", invalid("base_url must be an absolute URL without credentials, query or fragment")
	}
	// Keys only travel over HTTPS. Plain HTTP is allowed for loopback
	// (tests and local fakes) only.
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return "", "", invalid("base_url must use https")
	}
	return name, base, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func printable(s string) bool {
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func (s *Service) sealKey(key string) ([]byte, string, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 512 || strings.IndexFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) >= 0 {
		return nil, "", invalid("api_key must be 1 to 512 visible ASCII characters")
	}
	sealed, err := s.box.Seal(keyPurpose, []byte(key))
	if err != nil {
		return nil, "", err
	}
	return sealed, keyHint(key), nil
}

// keyHint shows the last 4 characters of a long key, nothing of a short one.
func keyHint(key string) string {
	if len(key) < 16 {
		return "••••"
	}
	return "••••" + key[len(key)-4:]
}

// providerKey opens a provider's key. Never log or return it.
func (s *Service) providerKey(ctx context.Context, id int64) (string, error) {
	var sealed []byte
	err := s.db.QueryRowContext(ctx, `SELECT api_key FROM providers WHERE id = ?`, id).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if sealed == nil {
		return "", nil
	}
	key, err := s.box.Open(keyPurpose, sealed)
	if err != nil {
		return "", errors.New("the saved API key can't be decrypted with this master key; save the key again")
	}
	return string(key), nil
}

func constraintErr(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "UNIQUE constraint failed"):
		return ErrExists
	case strings.Contains(msg, "FOREIGN KEY constraint failed"):
		return ErrInUse
	}
	return err
}
