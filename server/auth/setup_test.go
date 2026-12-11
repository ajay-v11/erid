package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

func TestSetupFullFlow(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	c.pair()
	ctx := context.Background()

	code, exp, err := e.svc.CreateSetupCode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 7 || code[3] != '-' || exp.Sub(e.clock.now()) != 10*time.Minute {
		t.Fatalf("code %q expires %v", code, exp)
	}
	if n := e.count(`SELECT count(*) FROM setup_codes WHERE code_hash = ?`, []byte(strings.ReplaceAll(code, "-", ""))); n != 0 {
		t.Fatal("setup code stored in plain")
	}

	// Steps before redeeming are refused.
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: testPassword}), http.StatusForbidden, api.NoSetup)

	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: "ZZZ-ZZZ"}), http.StatusBadRequest, api.InvalidCode)
	r := c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: strings.ToLower(code)})
	want(t, r, http.StatusOK)
	var st api.SetupState
	r.decode(t, &st)
	if st.Passkey || st.Password || st.Totp || st.ExpiresAt.Sub(e.clock.now()) != 15*time.Minute {
		t.Fatalf("setup state = %+v", st)
	}
	// One use: a second redeem (here from another paired device) fails.
	other := e.newClient("laptop")
	other.pair()
	wantErr(t, other.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusBadRequest, api.InvalidCode)
	// And the setup is bound to the redeeming device.
	wantErr(t, other.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: testPassword}), http.StatusForbidden, api.NoSetup)

	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: "short"}), http.StatusBadRequest, api.WeakPassword)
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: "123456"}), http.StatusConflict, api.StepMissing)
	want(t, c.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: testPassword}), http.StatusOK)

	r = c.do(http.MethodPost, "/api/auth/setup/totp", nil)
	want(t, r, http.StatusOK)
	var en api.TotpEnrollment
	r.decode(t, &en)
	if !strings.HasPrefix(en.Uri, "otpauth://totp/Erid:owner?") || !strings.Contains(en.Uri, "secret="+en.Secret) || len(en.Secret) != 32 {
		t.Fatalf("enrollment = %+v", en)
	}
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: "000000"}), http.StatusUnauthorized, api.Wrong)
	// Nothing is saved until confirm succeeds.
	if has, _ := hasCredentials(ctx, e.db); has {
		t.Fatal("credentials saved before confirm")
	}
	r = c.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: e.totp(en.Secret)})
	want(t, r, http.StatusOK)
	if c.cookies[sessionCookie] == nil {
		t.Fatal("no session after setup")
	}
	if st := c.state(); !st.SignedIn || *st.SetupNeeded {
		t.Fatalf("after setup = %+v", st)
	}
	r = c.do(http.MethodGet, "/api/auth/methods", nil)
	want(t, r, http.StatusOK)
	var m api.Methods
	r.decode(t, &m)
	if m.PasswordSetAt == nil || m.TotpSetAt == nil || len(m.Passkeys) != 0 {
		t.Fatalf("methods = %+v", m)
	}
	// Staged secrets are gone; a new setup code is refused.
	if n := e.count(`SELECT count(*) FROM setup_codes WHERE staged_totp_secret IS NOT NULL OR staged_password_hash IS NOT NULL`); n != 0 {
		t.Fatal("staged secrets left behind")
	}
	if _, _, err := e.svc.CreateSetupCode(ctx); !errors.Is(err, ErrAlreadySetUp) {
		t.Fatalf("CreateSetupCode after setup: %v", err)
	}
	// The secret is stored through the SecretBox.
	var sealed []byte
	if err := e.db.QueryRow(`SELECT totp_secret FROM owner`).Scan(&sealed); err != nil || !strings.HasPrefix(string(sealed), "plain:") {
		t.Fatalf("totp_secret = %q, %v", sealed, err)
	}
	// No secret ever reaches the log or auth_attempts.
	logs := e.logs.String()
	var details string
	_ = e.db.QueryRow(`SELECT group_concat(detail || ip, '|') FROM auth_attempts`).Scan(&details)
	for _, secret := range []string{testPassword, en.Secret, code, strings.ReplaceAll(code, "-", "")} {
		if strings.Contains(logs, secret) || strings.Contains(details, secret) {
			t.Fatalf("secret %q leaked into logs", secret)
		}
	}
}

func TestSetupCodeExpiry(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	c.pair()
	code, _, _ := e.svc.CreateSetupCode(context.Background())
	e.clock.advance(10*time.Minute + time.Second)
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusBadRequest, api.InvalidCode)

	// A redeemed setup closes after its 15-minute window.
	code, _, _ = e.svc.CreateSetupCode(context.Background())
	want(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusOK)
	e.clock.advance(15*time.Minute + time.Second)
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/totp", nil), http.StatusForbidden, api.NoSetup)

	// A newer code replaces an older unredeemed one.
	old, _, _ := e.svc.CreateSetupCode(context.Background())
	_, _, _ = e.svc.CreateSetupCode(context.Background())
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: old}), http.StatusBadRequest, api.InvalidCode)
}

// Two devices each redeem a code; once one finishes, the other's setup is
// refused at every step, because each step re-checks inside its transaction.
func TestSetupNoCredentialsCheckIsAtomic(t *testing.T) {
	e := newEnv(t)
	a, b := e.newClient("a"), e.newClient("b")
	a.pair()
	b.pair()
	ctx := context.Background()
	codeA, _, _ := e.svc.CreateSetupCode(ctx)
	want(t, a.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: codeA}), http.StatusOK)
	codeB, _, _ := e.svc.CreateSetupCode(ctx)
	want(t, b.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: codeB}), http.StatusOK)
	want(t, b.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: "b-password-123"}), http.StatusOK)
	r := b.do(http.MethodPost, "/api/auth/setup/totp", nil)
	var enB api.TotpEnrollment
	r.decode(t, &enB)

	// A completes first.
	want(t, a.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: testPassword}), http.StatusOK)
	r = a.do(http.MethodPost, "/api/auth/setup/totp", nil)
	var enA api.TotpEnrollment
	r.decode(t, &enA)
	want(t, a.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: e.totp(enA.Secret)}), http.StatusOK)

	// B can't finish or redo any step.
	wantErr(t, b.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: e.totp(enB.Secret)}), http.StatusConflict, api.AlreadySetUp)
	wantErr(t, b.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: "b-password-123"}), http.StatusConflict, api.AlreadySetUp)
	wantErr(t, b.do(http.MethodPost, "/api/auth/setup/passkey/begin", nil), http.StatusConflict, api.AlreadySetUp)
	wantErr(t, b.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: codeB}), http.StatusConflict, api.AlreadySetUp)
	if b.cookies[sessionCookie] != nil {
		t.Fatal("B got a session")
	}
	// A's password is the one that counts.
	var hash string
	_ = e.db.QueryRow(`SELECT password_hash FROM owner`).Scan(&hash)
	if ok, _ := e.svc.hasher.verify(context.Background(), testPassword, hash); !ok {
		t.Fatal("owner password isn't A's")
	}
}

func TestResetSigninKeepsOneDevice(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a, b, c := e.newClient("a"), e.newClient("b"), e.newClient("c")
	kept := a.pair()
	b.pair()
	c.pair()
	key := newSoftAuthenticator(t)
	secret := a.setup(key)
	e.clock.advance(30 * time.Second)
	want(t, b.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}), http.StatusOK)

	if err := e.svc.ResetSignin(ctx, 9999); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("reset with unknown device: %v", err)
	}
	if err := e.svc.ResetSignin(ctx, kept.Id); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM passkeys`) + e.count(`SELECT count(*) FROM sessions`) +
		e.count(`SELECT count(*) FROM owner WHERE password_hash IS NOT NULL OR totp_secret IS NOT NULL`); n != 0 {
		t.Fatal("ways in or sessions survived the reset")
	}
	if n := e.count(`SELECT count(*) FROM devices`); n != 1 {
		t.Fatalf("%d devices left, want 1", n)
	}
	wantErr(t, b.do(http.MethodGet, "/api/auth/device", nil), http.StatusUnauthorized, api.NoDevice)
	wantErr(t, a.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	if st := a.state(); st.Status != api.Paired || !*st.SetupNeeded {
		t.Fatalf("kept device = %+v", st)
	}
	// Setup runs again on the kept device.
	a.setup(nil)
}
