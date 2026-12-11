package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

func TestPairingCreateAndApprove(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")

	wantErr(t, c.do(http.MethodGet, "/api/auth/device", nil), http.StatusUnauthorized, api.NoDevice)

	r := c.do(http.MethodPost, "/api/auth/device", nil)
	want(t, r, http.StatusOK)
	var st api.DeviceState
	r.decode(t, &st)
	if st.Status != api.Pending || st.Pairing == nil {
		t.Fatalf("state = %+v, want pending with a code", st)
	}
	if !regexp.MustCompile(`^[2-9A-HJKMNP-TV-Z]{3}-[2-9A-HJKMNP-TV-Z]{3}$`).MatchString(st.Pairing.Code) {
		t.Fatalf("code %q isn't like K7Q-4M2", st.Pairing.Code)
	}
	if got := st.Pairing.ExpiresAt.Sub(e.clock.now()); got != 10*time.Minute {
		t.Fatalf("code valid for %v, want 10m", got)
	}

	ck := c.cookies[deviceCookie]
	if ck == nil || !ck.HttpOnly || !ck.Secure || ck.Path != "/" || ck.SameSite != http.SameSiteLaxMode ||
		ck.MaxAge != 400*24*3600 || len(ck.Value) < 43 {
		t.Fatalf("device cookie = %+v", ck)
	}
	if n := e.count(`SELECT count(*) FROM devices WHERE token_hash = ?`, []byte(ck.Value)); n != 0 {
		t.Fatal("device token stored in plain")
	}

	// A second POST on the same device returns the same code, no new device.
	r = c.do(http.MethodPost, "/api/auth/device", nil)
	var again api.DeviceState
	r.decode(t, &again)
	if again.Id != st.Id || again.Pairing.Code != st.Pairing.Code {
		t.Fatalf("second POST = %+v, want same device and code", again)
	}

	info, err := e.svc.PendingDevice(context.Background(), st.Pairing.Code)
	if err != nil {
		t.Fatal(err)
	}
	if info.UserAgent != c.ua || info.IP != "203.0.113.7" {
		t.Fatalf("pending device = %+v", info)
	}
	// Lowercase and no dash work too.
	code := st.Pairing.Code[:3] + st.Pairing.Code[4:]
	if err := e.svc.ApproveDevice(context.Background(), st.Id, code); err != nil {
		t.Fatal(err)
	}
	st = c.state()
	if st.Status != api.Paired || st.Pairing != nil || st.SetupNeeded == nil || !*st.SetupNeeded || st.SignedIn {
		t.Fatalf("after approval = %+v", st)
	}
	if err := e.svc.ApproveDevice(context.Background(), st.Id, code); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("second approval err = %v, want ErrCodeInvalid", err)
	}
	if n := e.count(`SELECT count(*) FROM auth_attempts WHERE event IN ('pairing_request','pairing_approved') AND ok`); n != 2 {
		t.Fatalf("logged %d pairing events, want 2", n)
	}
}

func TestPairingCodeExpires(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("laptop")
	r := c.do(http.MethodPost, "/api/auth/device", nil)
	var st api.DeviceState
	r.decode(t, &st)

	e.clock.advance(10*time.Minute + time.Second)
	if got := c.state(); got.Status != api.Expired || got.Pairing != nil {
		t.Fatalf("state = %+v, want expired", got)
	}
	if err := e.svc.ApproveDevice(context.Background(), st.Id, st.Pairing.Code); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("approve expired: %v", err)
	}
	// POST again: same device, fresh code.
	r = c.do(http.MethodPost, "/api/auth/device", nil)
	var fresh api.DeviceState
	r.decode(t, &fresh)
	if fresh.Id != st.Id || fresh.Status != api.Pending || fresh.Pairing == nil {
		t.Fatalf("fresh = %+v", fresh)
	}
}

func TestPairingCap(t *testing.T) {
	e := newEnv(t)
	for i := range 10 {
		want(t, e.newClient(fmt.Sprint(i)).do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
	}
	late := e.newClient("eleventh")
	wantErr(t, late.do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.TooManyPending)
	if _, ok := late.cookies[deviceCookie]; ok {
		t.Fatal("refused device still got a cookie")
	}
	e.clock.advance(11 * time.Minute)
	want(t, late.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
}

func TestUnpairedDeviceIsRefused(t *testing.T) {
	e := newEnv(t)
	owner := e.newClient("phone")
	owner.pair()
	owner.setup(nil)

	stranger := e.newClient("stranger")
	// No device at all.
	wantErr(t, stranger.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: "123456"}),
		http.StatusUnauthorized, api.NoDevice)
	// A device that is waiting for approval.
	want(t, stranger.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
	for range 7 {
		wantErr(t, stranger.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: "x", Code: "123456"}),
			http.StatusForbidden, api.NotPaired)
	}
	wantErr(t, stranger.do(http.MethodPost, "/api/auth/passkey/begin", nil), http.StatusForbidden, api.NotPaired)
	wantErr(t, stranger.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: "AAA-AAA"}), http.StatusForbidden, api.NotPaired)
	// Nothing was counted: no pause, no failures, no password attempts logged.
	if n := e.count(`SELECT fail_count + paused_until FROM owner`); n != 0 {
		t.Fatalf("unpaired attempts were counted (%d)", n)
	}
	if n := e.count(`SELECT count(*) FROM auth_attempts WHERE event = 'signin_password'`); n != 0 {
		t.Fatalf("unpaired attempts reached the password check (%d)", n)
	}
	// The status endpoint tells an unpaired device nothing about setup.
	if st := stranger.state(); st.SetupNeeded != nil || st.PasswordPause != nil {
		t.Fatalf("unpaired state leaks: %+v", st)
	}
}
