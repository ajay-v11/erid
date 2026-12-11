package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

// The whole WebAuthn path with a software authenticator: create a passkey
// during setup, then sign in with it on another device.
func TestPasskeyRegistrationAndSignIn(t *testing.T) {
	e := newEnv(t)
	phone := e.newClient("phone")
	phoneState := phone.pair()
	key := newSoftAuthenticator(t)

	// Check the creation options before running the full setup.
	code, _, err := e.svc.CreateSetupCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want(t, phone.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusOK)
	r := phone.do(http.MethodPost, "/api/auth/setup/passkey/begin", nil)
	want(t, r, http.StatusOK)
	var opts api.WebAuthnOptions
	r.decode(t, &opts)
	pk := opts.PublicKey
	sel, _ := pk["authenticatorSelection"].(map[string]any)
	rp, _ := pk["rp"].(map[string]any)
	if rp["id"] != "erid.test" || sel["residentKey"] != "required" || sel["userVerification"] != "required" {
		t.Fatalf("creation options: rp=%v selection=%v", rp, sel)
	}
	if att, ok := pk["attestation"]; ok && att != "none" {
		t.Fatalf("attestation = %v, want none", att)
	}
	want(t, phone.do(http.MethodPost, "/api/auth/setup/passkey/finish", key.register(t, opts)), http.StatusOK)
	// The same response can't be replayed: the challenge is single use.
	wantErr(t, phone.do(http.MethodPost, "/api/auth/setup/passkey/finish", key.register(t, opts)), http.StatusBadRequest, api.PasskeyFailed)
	if n := e.count(`SELECT count(*) FROM passkeys`); n != 0 {
		t.Fatal("passkey saved before setup confirm")
	}
	want(t, phone.do(http.MethodPost, "/api/auth/setup/password", api.SetPasswordRequest{Password: testPassword}), http.StatusOK)
	r = phone.do(http.MethodPost, "/api/auth/setup/totp", nil)
	var en api.TotpEnrollment
	r.decode(t, &en)
	want(t, phone.do(http.MethodPost, "/api/auth/setup/confirm", api.CodeRequest{Code: e.totp(en.Secret)}), http.StatusOK)

	r = phone.do(http.MethodGet, "/api/auth/methods", nil)
	var m api.Methods
	r.decode(t, &m)
	if len(m.Passkeys) != 1 || m.Passkeys[0].DeviceId == nil || *m.Passkeys[0].DeviceId != phoneState.Id {
		t.Fatalf("methods = %+v", m)
	}

	// Sign in on the laptop with the passkey (sign count stays 0, like synced passkeys).
	laptop := e.newClient("laptop")
	laptop.pair()
	r = laptop.do(http.MethodPost, "/api/auth/passkey/begin", nil)
	want(t, r, http.StatusOK)
	var req api.WebAuthnOptions
	r.decode(t, &req)
	if req.PublicKey["userVerification"] != "required" {
		t.Fatalf("request options = %v", req.PublicKey)
	}
	if _, ok := req.PublicKey["allowCredentials"]; ok {
		t.Fatal("discoverable login shouldn't list credentials")
	}
	assertion := key.assert(t, req)
	want(t, laptop.do(http.MethodPost, "/api/auth/passkey/finish", assertion), http.StatusOK)
	want(t, laptop.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)
	// Replaying the same assertion fails: the challenge was used up.
	wantErr(t, laptop.do(http.MethodPost, "/api/auth/passkey/finish", assertion), http.StatusUnauthorized, api.PasskeyFailed)
	// Sign count 0 again is tolerated.
	want(t, laptop.passkeySignIn(key), http.StatusOK)

	// A non-zero counter that goes backwards is refused.
	key.signCount = 5
	want(t, laptop.passkeySignIn(key), http.StatusOK)
	key.signCount = 3
	wantErr(t, laptop.passkeySignIn(key), http.StatusUnauthorized, api.PasskeyFailed)
	key.signCount = 6

	// Challenges expire after 5 minutes.
	r = laptop.do(http.MethodPost, "/api/auth/passkey/begin", nil)
	r.decode(t, &req)
	e.clock.advance(5*time.Minute + time.Second)
	wantErr(t, laptop.do(http.MethodPost, "/api/auth/passkey/finish", key.assert(t, req)), http.StatusUnauthorized, api.PasskeyFailed)

	// Challenges are bound to the device that asked for them.
	tablet := e.newClient("tablet")
	tablet.pair()
	r = laptop.do(http.MethodPost, "/api/auth/passkey/begin", nil)
	r.decode(t, &req)
	wantErr(t, tablet.do(http.MethodPost, "/api/auth/passkey/finish", key.assert(t, req)), http.StatusUnauthorized, api.PasskeyFailed)

	// An unknown passkey is refused.
	stranger := newSoftAuthenticator(t)
	stranger.userHandle = key.userHandle
	wantErr(t, tablet.passkeySignIn(stranger), http.StatusUnauthorized, api.PasskeyFailed)
	if tablet.cookies[sessionCookie] != nil {
		t.Fatal("tablet got a session")
	}

	// Add a second passkey later, signed in on the laptop.
	second := newSoftAuthenticator(t)
	r = laptop.do(http.MethodPost, "/api/auth/passkeys/begin", nil)
	want(t, r, http.StatusOK)
	var addOpts api.WebAuthnOptions
	r.decode(t, &addOpts)
	if ex, _ := addOpts.PublicKey["excludeCredentials"].([]any); len(ex) != 1 {
		t.Fatalf("excludeCredentials = %v, want the existing passkey", addOpts.PublicKey["excludeCredentials"])
	}
	r = laptop.do(http.MethodPost, "/api/auth/passkeys/finish", second.register(t, addOpts))
	want(t, r, http.StatusOK)
	r.decode(t, &m)
	if len(m.Passkeys) != 2 {
		t.Fatalf("passkeys = %d, want 2", len(m.Passkeys))
	}
	want(t, tablet.passkeySignIn(second), http.StatusOK)
}
