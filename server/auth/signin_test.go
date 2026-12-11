package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

func setUpOwner(t *testing.T) (*env, *client, string) {
	e := newEnv(t)
	phone := e.newClient("phone")
	phone.pair()
	secret := phone.setup(nil)
	laptop := e.newClient("laptop")
	laptop.pair()
	e.clock.advance(30 * time.Second) // the setup code's step is used up
	return e, laptop, secret
}

func TestPasswordSignIn(t *testing.T) {
	e, c, secret := setUpOwner(t)
	code := e.totp(secret)
	r := c.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: code})
	want(t, r, http.StatusOK)
	ck := c.cookies[sessionCookie]
	if ck == nil || !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteStrictMode || ck.Path != "/" || ck.MaxAge != 90*24*3600 {
		t.Fatalf("session cookie = %+v", ck)
	}
	want(t, c.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)

	// The same code again (replay), even with the right password, fails.
	other := e.newClient("tablet")
	other.pair()
	er := wantErr(t, other.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: code}),
		http.StatusUnauthorized, api.Wrong)
	if er.TriesLeft == nil || *er.TriesLeft != 4 {
		t.Fatalf("triesLeft = %v, want 4", er.TriesLeft)
	}
	// A code from an earlier step than the last accepted one also fails.
	e.clock.advance(30 * time.Second)
	fresh := e.totp(secret)
	// Wrong password with a good code: same generic error.
	er2 := wantErr(t, other.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: "not-it-at-all", Code: fresh}),
		http.StatusUnauthorized, api.Wrong)
	if er2.Message != er.Message || *er2.TriesLeft != 3 {
		t.Fatalf("failures differ: %+v vs %+v", er, er2)
	}
	// Right password, fresh code: in, and the counter resets.
	want(t, other.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: fresh}), http.StatusOK)
	if n := e.count(`SELECT fail_count FROM owner`); n != 0 {
		t.Fatalf("fail_count = %d after success", n)
	}
	// Malformed codes are just wrong.
	wantErr(t, other.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: "12ab56"}),
		http.StatusUnauthorized, api.Wrong)
}

func TestPasswordLockout(t *testing.T) {
	e, c, secret := setUpOwner(t)
	bad := api.PasswordSignInRequest{Password: "wrong-password", Code: "000000"}
	for i := 4; i >= 1; i-- {
		er := wantErr(t, c.do(http.MethodPost, "/api/auth/password", bad), http.StatusUnauthorized, api.Wrong)
		if *er.TriesLeft != i {
			t.Fatalf("triesLeft = %d, want %d", *er.TriesLeft, i)
		}
	}
	er := wantErr(t, c.do(http.MethodPost, "/api/auth/password", bad), http.StatusTooManyRequests, api.Paused)
	if er.RetryAfterSeconds == nil || *er.RetryAfterSeconds != 900 {
		t.Fatalf("retryAfterSeconds = %v, want 900", er.RetryAfterSeconds)
	}
	// Paused: even the right password and code are refused, and the page can show the time left.
	e.clock.advance(8 * time.Second)
	good := func() api.PasswordSignInRequest {
		return api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}
	}
	er = wantErr(t, c.do(http.MethodPost, "/api/auth/password", good()), http.StatusTooManyRequests, api.Paused)
	if *er.RetryAfterSeconds != 892 {
		t.Fatalf("retryAfterSeconds = %d, want 892", *er.RetryAfterSeconds)
	}
	if st := c.state(); st.PasswordPause == nil || st.PasswordPause.RetryAfterSeconds != 892 {
		t.Fatalf("device state pause = %+v", st.PasswordPause)
	}
	// The pause is global (one counter), not per device.
	other := e.newClient("tablet")
	other.pair()
	wantErr(t, other.do(http.MethodPost, "/api/auth/password", good()), http.StatusTooManyRequests, api.Paused)

	e.clock.advance(15 * time.Minute)
	want(t, c.do(http.MethodPost, "/api/auth/password", good()), http.StatusOK)
	if st := c.state(); st.PasswordPause != nil {
		t.Fatalf("still paused: %+v", st.PasswordPause)
	}
}

func TestPasswordSignInBeforeSetup(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	c.pair()
	wantErr(t, c.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: "whatever-it-is", Code: "123456"}),
		http.StatusConflict, api.SetupNeeded)
	wantErr(t, c.do(http.MethodPost, "/api/auth/passkey/begin", nil), http.StatusConflict, api.SetupNeeded)
}
