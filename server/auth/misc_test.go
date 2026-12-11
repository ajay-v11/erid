package auth

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
)

func TestCSRF(t *testing.T) {
	e := newEnv(t)
	send := func(method, origin, ctype string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://erid.test/api/auth/device", strings.NewReader("{}"))
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec
	}
	for _, tc := range []struct {
		name, method, origin, ctype string
		status                      int
	}{
		{"missing origin", "POST", "", "application/json", http.StatusForbidden},
		{"other origin", "POST", "https://evil.example", "application/json", http.StatusForbidden},
		{"http instead of https", "POST", "http://erid.test", "application/json", http.StatusForbidden},
		{"null origin", "POST", "null", "application/json", http.StatusForbidden},
		{"trailing slash", "POST", "https://erid.test/", "application/json", http.StatusForbidden},
		{"form post", "POST", testOrigin, "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"text/plain", "POST", testOrigin, "text/plain", http.StatusUnsupportedMediaType},
		{"no content type", "POST", testOrigin, "", http.StatusUnsupportedMediaType},
		{"DELETE wrong origin", "DELETE", "https://evil.example", "application/json", http.StatusForbidden},
		{"json with charset", "POST", testOrigin, "application/json; charset=utf-8", http.StatusOK},
		{"GET needs no origin", "GET", "", "", http.StatusUnauthorized}, // reaches the handler: no device
	} {
		if got := send(tc.method, tc.origin, tc.ctype).Code; got != tc.status {
			t.Errorf("%s: status %d, want %d", tc.name, got, tc.status)
		}
	}
	rec := send("POST", "", "application/json")
	if !strings.Contains(rec.Body.String(), string(api.ForbiddenOrigin)) {
		t.Errorf("body = %s", rec.Body.String())
	}
}

func TestClientIP(t *testing.T) {
	for _, tc := range []struct {
		remote string
		xff    []string
		want   string
	}{
		{"203.0.113.9:4000", nil, "203.0.113.9"},
		{"203.0.113.9:4000", []string{"198.51.100.1"}, "203.0.113.9"}, // not from Caddy: ignored
		{"127.0.0.1:4000", []string{"198.51.100.1"}, "198.51.100.1"},
		{"127.0.0.1:4000", []string{"6.6.6.6, 198.51.100.1"}, "198.51.100.1"}, // last hop wins
		{"127.0.0.1:4000", []string{"6.6.6.6", "198.51.100.2"}, "198.51.100.2"},
		{"[::1]:4000", []string{"2001:db8::1"}, "2001:db8::1"},
		{"127.0.0.1:4000", []string{"garbage"}, "127.0.0.1"},
		{"127.0.0.1:4000", nil, "127.0.0.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.remote
		for _, v := range tc.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := ClientIP(r); got != tc.want {
			t.Errorf("ClientIP(%s, %v) = %s, want %s", tc.remote, tc.xff, got, tc.want)
		}
	}
}

func TestArgon2Defaults(t *testing.T) {
	h := newHasher(defaultArgon)
	ctx := context.Background()
	enc, _ := h.hash(ctx, "correct horse battery")
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=65536,t=3,p=1$") {
		t.Fatalf("hash = %s", enc)
	}
	if ok, err := h.verify(ctx, "correct horse battery", enc); !ok || err != nil {
		t.Fatalf("verify right = %v, %v", ok, err)
	}
	if ok, _ := h.verify(ctx, "correct horse batterY", enc); ok {
		t.Fatal("verify wrong = true")
	}
	if enc2, _ := h.hash(ctx, "correct horse battery"); enc2 == enc {
		t.Fatal("salt isn't random")
	}
	if cap(h.sem) != 2 {
		t.Fatalf("hash concurrency = %d, want 2", cap(h.sem))
	}
}

func TestTOTPSkew(t *testing.T) {
	key, err := newTOTPKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 10, 9, 0, 10, 0, time.UTC)
	at := func(d time.Duration) string {
		c, _ := totp.GenerateCodeCustom(key.Secret(), now.Add(d), totpOpts)
		return c
	}
	base := now.Unix() / 30
	for _, tc := range []struct {
		d    time.Duration
		step int64
	}{{0, base}, {-30 * time.Second, base - 1}, {30 * time.Second, base + 1}, {-60 * time.Second, 0}, {60 * time.Second, 0}} {
		if got := totpStep(key.Secret(), at(tc.d), now); got != tc.step {
			t.Errorf("offset %v: step %d, want %d", tc.d, got, tc.step)
		}
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if totpStep(key.Secret(), bad, now) != 0 {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestPlainBox(t *testing.T) {
	var b SecretBox = PlainBox{}
	plain := randomTestSecret()
	s, _ := b.Seal([]byte(plain))
	p, err := b.Open(s)
	if err != nil || string(p) != plain {
		t.Fatalf("open = %q, %v", p, err)
	}
	if _, err := b.Open([]byte("v1:xxxx")); err == nil {
		t.Fatal("opened a non-plain value")
	}
}

func TestCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c := newCode()
		if _, ok := normalizeCode(c); !ok {
			t.Fatalf("newCode() = %q isn't valid", c)
		}
		seen[c] = true
	}
	if len(seen) < 195 {
		t.Fatalf("only %d distinct codes in 200", len(seen))
	}
	for in, want := range map[string]string{"k7q-4m2": "K7Q4M2", " K7Q 4M2 ": "K7Q4M2", "K7Q4M2": "K7Q4M2"} {
		if got, ok := normalizeCode(in); !ok || got != want {
			t.Errorf("normalizeCode(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"K7Q-4M", "K0Q-4M2", "KIQ-4M2", "", "K7Q-4M2X"} {
		if _, ok := normalizeCode(bad); ok {
			t.Errorf("normalizeCode(%q) accepted", bad)
		}
	}
}

func TestPrune(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	phone := e.newClient("phone")
	phone.pair()
	phone.setup(nil)
	waiting := e.newClient("waiting")
	want(t, waiting.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
	_, _, _ = e.svc.CreateSetupCode(ctx) // refused (already set up), nothing to prune

	if err := e.svc.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM devices`); n != 2 {
		t.Fatalf("pruned live devices: %d left", n)
	}
	e.clock.advance(25 * time.Hour) // waiting device's code long gone
	if err := e.svc.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM devices WHERE paired_at IS NULL`); n != 0 {
		t.Fatal("stale unpaired device kept")
	}
	if n := e.count(`SELECT count(*) FROM setup_codes`); n != 0 {
		t.Fatal("used setup code kept")
	}
	e.clock.advance(91 * 24 * time.Hour)
	if err := e.svc.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM sessions`); n != 0 {
		t.Fatal("expired session kept")
	}
	if n := e.count(`SELECT count(*) FROM auth_attempts`); n == 0 {
		t.Fatal("recent attempts pruned")
	}
	e.clock.advance(181 * 24 * time.Hour)
	if err := e.svc.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM auth_attempts`); n != 0 {
		t.Fatal("old attempts kept")
	}
	if n := e.count(`SELECT count(*) FROM devices`); n != 1 {
		t.Fatal("paired device pruned before 400 days")
	}
	e.clock.advance(130 * 24 * time.Hour) // 400+ days since last use
	if err := e.svc.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM devices`); n != 0 {
		t.Fatal("expired device kept")
	}
}

func TestMigrationsIdempotent(t *testing.T) {
	db, err := core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for range 2 {
		if err := core.Migrate(context.Background(), db, Migrations()); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	_ = db.QueryRow(`SELECT count(*) FROM owner`).Scan(&n)
	if n != 1 {
		t.Fatalf("owner rows = %d", n)
	}
}

func TestNewRejectsBadOrigin(t *testing.T) {
	for _, o := range []string{"", "erid.test", "ftp://erid.test", "https://erid.test/app"} {
		if _, err := New(nil, Options{Origin: o}); err == nil {
			t.Errorf("origin %q accepted", o)
		}
	}
}

// randomTestSecret returns a fresh base32 string shaped like a TOTP secret.
func randomTestSecret() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
}
