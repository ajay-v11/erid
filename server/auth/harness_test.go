package auth

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/pquerna/otp/totp"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/core"
)

const testOrigin = "https://erid.test"

// ---- clock ----

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// ---- environment ----

type env struct {
	t       *testing.T
	db      *sql.DB
	svc     *Service
	clock   *fakeClock
	handler http.Handler
	logs    *bytes.Buffer
	clients int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := core.Migrate(context.Background(), db, Migrations()); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	logs := &bytes.Buffer{}
	svc, err := New(db, Options{Origin: testOrigin, Now: clock.now, Log: slog.New(slog.NewTextHandler(logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	// Cheap Argon2 parameters keep the suite fast; TestArgon2Defaults covers the real ones.
	svc.hasher = newHasher(argonParams{memoryKiB: 64, time: 1, threads: 1, saltLen: 16, keyLen: 32})
	mux := http.NewServeMux()
	svc.Routes(mux)
	return &env{t: t, db: db, svc: svc, clock: clock, handler: CSRF(testOrigin)(mux), logs: logs}
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// ---- a browser: keeps cookies, sends same-origin JSON ----

type client struct {
	e       *env
	ua      string
	remote  string
	cookies map[string]*http.Cookie
}

func (e *env) newClient(name string) *client {
	// Each client has its own address (the first is 203.0.113.7), so the
	// per-client pairing limits don't trip across unrelated tests.
	ip := fmt.Sprintf("203.0.113.%d", 7+e.clients)
	e.clients++
	return &client{e: e, ua: "Mozilla/5.0 (" + name + ")", remote: ip + ":51000", cookies: map[string]*http.Cookie{}}
}

type resp struct {
	*httptest.ResponseRecorder
}

func (r resp) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", r.Body.String(), err)
	}
}

func (r resp) apiErr(t *testing.T) api.Error {
	t.Helper()
	var e api.Error
	r.decode(t, &e)
	return e
}

func (c *client) do(method, path string, body any) resp {
	c.e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
		if method != http.MethodGet {
			rd = strings.NewReader("{}")
		}
	case []byte:
		rd = bytes.NewReader(b)
	default:
		j, err := json.Marshal(b)
		if err != nil {
			c.e.t.Fatal(err)
		}
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, "https://erid.test"+path, rd)
	req.RemoteAddr = c.remote
	req.Header.Set("User-Agent", c.ua)
	if method != http.MethodGet {
		req.Header.Set("Origin", testOrigin)
		req.Header.Set("Content-Type", "application/json")
	}
	for _, ck := range c.cookies {
		req.AddCookie(&http.Cookie{Name: ck.Name, Value: ck.Value})
	}
	rec := httptest.NewRecorder()
	c.e.handler.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.MaxAge < 0 {
			delete(c.cookies, ck.Name)
		} else {
			c.cookies[ck.Name] = ck
		}
	}
	return resp{rec}
}

func want(t *testing.T, r resp, status int) {
	t.Helper()
	if r.Code != status {
		t.Fatalf("status = %d, want %d; body %s", r.Code, status, r.Body.String())
	}
}

func wantErr(t *testing.T, r resp, status int, code api.ErrorCode) api.Error {
	t.Helper()
	want(t, r, status)
	e := r.apiErr(t)
	if e.Error != code {
		t.Fatalf("error = %q, want %q (%s)", e.Error, code, e.Message)
	}
	return e
}

func (c *client) state() api.DeviceState {
	c.e.t.Helper()
	r := c.do(http.MethodGet, "/api/auth/device", nil)
	want(c.e.t, r, http.StatusOK)
	var st api.DeviceState
	r.decode(c.e.t, &st)
	return st
}

// pair creates the device and approves it as the CLI would.
func (c *client) pair() api.DeviceState {
	c.e.t.Helper()
	r := c.do(http.MethodPost, "/api/auth/device", nil)
	want(c.e.t, r, http.StatusOK)
	var st api.DeviceState
	r.decode(c.e.t, &st)
	if st.Pairing == nil {
		c.e.t.Fatalf("no pairing code: %+v", st)
	}
	if err := c.e.svc.ApproveDevice(context.Background(), st.Id, st.Pairing.Code); err != nil {
		c.e.t.Fatal(err)
	}
	return c.state()
}

// testPassword is generated per run so no credential-like literal sits in the repo.
var testPassword = func() string { b := make([]byte, 12); _, _ = rand.Read(b); return fmt.Sprintf("test-pw-%x", b) }()

// setup runs first-time setup on c (password + authenticator, and a passkey
// if auth is given) and returns the TOTP secret.
func (c *client) setup(a *softAuthenticator) string {
	t := c.e.t
	t.Helper()
	code, _, err := c.e.svc.CreateSetupCode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusOK)
	if a != nil {
		r := c.do(http.MethodPost, "/api/auth/setup/passkey/begin", nil)
		want(t, r, http.StatusOK)
		var opts api.WebAuthnOptions
		r.decode(t, &opts)
		want(t, c.do(http.MethodPost, "/api/auth/setup/passkey/finish", a.register(t, opts)), http.StatusOK)
	}
	want(t, c.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: testPassword}), http.StatusOK)
	r := c.do(http.MethodPost, "/api/auth/setup/totp", nil)
	want(t, r, http.StatusOK)
	var en api.TotpEnrollment
	r.decode(t, &en)
	want(t, c.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: c.e.totp(en.Secret)}), http.StatusOK)
	return en.Secret
}

func (e *env) totp(secret string) string {
	e.t.Helper()
	code, err := totp.GenerateCodeCustom(secret, e.clock.now(), totpOpts)
	if err != nil {
		e.t.Fatal(err)
	}
	return code
}

// ---- a software authenticator: ECDSA P-256, "none" attestation ----

type softAuthenticator struct {
	key        *ecdsa.PrivateKey
	credID     []byte
	userHandle []byte
	signCount  uint32
}

func newSoftAuthenticator(t *testing.T) *softAuthenticator {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &softAuthenticator{key: k, credID: randomBytes(32)}
}

var b64 = base64.RawURLEncoding

func optString(t *testing.T, m map[string]any, path ...string) string {
	t.Helper()
	var cur any = m
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("options: %v is not an object at %q", cur, p)
		}
		cur = mm[p]
	}
	s, ok := cur.(string)
	if !ok {
		t.Fatalf("options: %v at %v is not a string", cur, path)
	}
	return s
}

func clientData(t *testing.T, typ, challenge string) []byte {
	b, err := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": testOrigin, "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func authData(flags byte, count uint32, attested []byte) []byte {
	h := sha256.Sum256([]byte("erid.test"))
	d := append([]byte{}, h[:]...)
	d = append(d, flags)
	d = binary.BigEndian.AppendUint32(d, count)
	return append(d, attested...)
}

const (
	flagUP = 0x01
	flagUV = 0x04
	flagAT = 0x40
)

// register answers navigator.credentials.create().
func (a *softAuthenticator) register(t *testing.T, opts api.WebAuthnOptions) []byte {
	t.Helper()
	challenge := optString(t, opts.PublicKey, "challenge")
	uid, err := b64.DecodeString(optString(t, opts.PublicKey, "user", "id"))
	if err != nil {
		t.Fatal(err)
	}
	a.userHandle = uid
	pub := a.key.PublicKey
	ecdh, err := pub.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	raw := ecdh.Bytes() // 0x04 || X || Y
	cose, err := webauthncbor.Marshal(map[int64]any{1: int64(2), 3: int64(-7), -1: int64(1), -2: raw[1:33], -3: raw[33:65]})
	if err != nil {
		t.Fatal(err)
	}
	attested := make([]byte, 16) // zero AAGUID
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(a.credID)))
	attested = append(attested, a.credID...)
	attested = append(attested, cose...)
	ad := authData(flagUP|flagUV|flagAT, 0, attested)
	attObj, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": ad})
	if err != nil {
		t.Fatal(err)
	}
	id := b64.EncodeToString(a.credID)
	body, _ := json.Marshal(map[string]any{
		"id": id, "rawId": id, "type": "public-key", "authenticatorAttachment": "platform",
		"clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"attestationObject": b64.EncodeToString(attObj),
			"clientDataJSON":    b64.EncodeToString(clientData(t, "webauthn.create", challenge)),
			"transports":        []string{"internal"},
		},
	})
	return body
}

// assert answers navigator.credentials.get() for a discoverable login.
func (a *softAuthenticator) assert(t *testing.T, opts api.WebAuthnOptions) []byte {
	t.Helper()
	challenge := optString(t, opts.PublicKey, "challenge")
	ad := authData(flagUP|flagUV, a.signCount, nil)
	cd := clientData(t, "webauthn.get", challenge)
	cdHash := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, ad...), cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	id := b64.EncodeToString(a.credID)
	body, _ := json.Marshal(map[string]any{
		"id": id, "rawId": id, "type": "public-key", "authenticatorAttachment": "platform",
		"clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"authenticatorData": b64.EncodeToString(ad),
			"clientDataJSON":    b64.EncodeToString(cd),
			"signature":         b64.EncodeToString(sig),
			"userHandle":        b64.EncodeToString(a.userHandle),
		},
	})
	return body
}

// passkeySignIn runs begin + assert + finish on c.
func (c *client) passkeySignIn(a *softAuthenticator) resp {
	t := c.e.t
	t.Helper()
	r := c.do(http.MethodPost, "/api/auth/passkey/begin", nil)
	want(t, r, http.StatusOK)
	var opts api.WebAuthnOptions
	r.decode(t, &opts)
	return c.do(http.MethodPost, "/api/auth/passkey/finish", a.assert(t, opts))
}
