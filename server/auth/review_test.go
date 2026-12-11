package auth

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

// Tests for the 2026-12-10 security review fixes.

// 1. Adding a passkey is bound to the session that began it, and the
// session must still be live when the passkey is saved.
func TestAddPasskeyBoundToSession(t *testing.T) {
	e := newEnv(t)
	phone := e.newClient("phone")
	ps := phone.pair()
	secret := phone.setup(nil)

	r := phone.do(http.MethodPost, "/api/auth/passkeys/begin", nil)
	want(t, r, http.StatusOK)
	var opts api.WebAuthnOptions
	r.decode(t, &opts)
	key := newSoftAuthenticator(t)
	body := key.register(t, opts)

	// The session that began it ends; a new one starts on the same device.
	want(t, phone.do(http.MethodPost, "/api/auth/signout", nil), http.StatusNoContent)
	e.clock.advance(30 * time.Second)
	want(t, phone.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}), http.StatusOK)
	wantErr(t, phone.do(http.MethodPost, "/api/auth/passkeys/finish", body), http.StatusBadRequest, api.PasskeyFailed)
	if n := e.count(`SELECT count(*) FROM passkeys`); n != 0 {
		t.Fatalf("%d passkeys saved from a revoked session's ceremony", n)
	}

	// The in-transaction check: a revoked session, or an unpaired device,
	// is refused.
	ctx := context.Background()
	var sessID int64
	if err := e.db.QueryRow(`SELECT id FROM sessions WHERE device_id = ?`, ps.Id).Scan(&sessID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.requireSessionLive(ctx, e.db, sessID, ps.Id); err != nil {
		t.Fatalf("live session refused: %v", err)
	}
	if _, err := e.db.Exec(`UPDATE devices SET paired_at = NULL WHERE id = ?`, ps.Id); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.requireSessionLive(ctx, e.db, sessID, ps.Id); err == nil {
		t.Fatal("session on an unpaired device accepted")
	}
	if _, err := e.db.Exec(`UPDATE devices SET paired_at = 1 WHERE id = ?`, ps.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`DELETE FROM sessions`); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.requireSessionLive(ctx, e.db, sessID, ps.Id); err == nil {
		t.Fatal("revoked session accepted")
	}
}

// 2. A password sign-in that read the credentials before a reset (or a
// removal) doesn't get a session.
func TestPasswordSignInLosesRaceWithReset(t *testing.T) {
	e, laptop, secret := setUpOwner(t)
	ls := laptop.state()
	ctx := context.Background()

	e.svc.afterHash = func() {
		if err := e.svc.ResetSignin(ctx, ls.Id); err != nil {
			t.Error(err)
		}
	}
	wantErr(t, laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}),
		http.StatusConflict, api.SetupNeeded)
	if laptop.cookies[sessionCookie] != nil || e.count(`SELECT count(*) FROM sessions`) != 0 {
		t.Fatal("sign-in survived the reset")
	}
}

func TestPasswordSignInLosesRaceWithRemoval(t *testing.T) {
	e, laptop, secret := setUpOwner(t)
	ls := laptop.state()
	e.svc.afterHash = func() {
		if err := e.svc.RemoveDevice(context.Background(), ls.Id); err != nil {
			t.Error(err)
		}
	}
	wantErr(t, laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}),
		http.StatusUnauthorized, api.NoDevice)
	if laptop.cookies[sessionCookie] != nil {
		t.Fatal("removed device got a session")
	}
}

// A passkey sign-in begun before the ways in changed must start again.
func TestPasskeySignInNeedsSameCredentialGeneration(t *testing.T) {
	e := newEnv(t)
	phone, laptop := e.newClient("phone"), e.newClient("laptop")
	phone.pair()
	laptop.pair()
	key := newSoftAuthenticator(t)
	phone.setup(key)

	r := laptop.do(http.MethodPost, "/api/auth/passkey/begin", nil)
	want(t, r, http.StatusOK)
	var opts api.WebAuthnOptions
	r.decode(t, &opts)

	// Meanwhile a second passkey is added on the phone.
	r = phone.do(http.MethodPost, "/api/auth/passkeys/begin", nil)
	var addOpts api.WebAuthnOptions
	r.decode(t, &addOpts)
	want(t, phone.do(http.MethodPost, "/api/auth/passkeys/finish", newSoftAuthenticator(t).register(t, addOpts)), http.StatusOK)

	wantErr(t, laptop.do(http.MethodPost, "/api/auth/passkey/finish", key.assert(t, opts)), http.StatusUnauthorized, api.PasskeyFailed)
	want(t, laptop.passkeySignIn(key), http.StatusOK)
}

// 3 and 8. Pairing is rate limited and capped per client; refusals are
// logged with their reason, once a minute.
func TestPairingLimitsPerClient(t *testing.T) {
	e := newEnv(t)
	fromHome := func() *client {
		c := e.newClient("stranger")
		c.remote = "198.51.100.20:4000"
		return c
	}
	var first *client
	for i := range 2 {
		c := fromHome()
		want(t, c.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
		if i == 0 {
			first = c
		}
	}
	// A third waiting device from the same address: refused, no cookie.
	third := fromHome()
	wantErr(t, third.do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.TooManyPending)
	if third.cookies[deviceCookie] != nil {
		t.Fatal("refused device got a cookie")
	}
	wantErr(t, fromHome().do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.TooManyPending)
	wantErr(t, fromHome().do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.TooManyPending)
	// The bucket (5) is empty now: refused before any database work.
	er := wantErr(t, fromHome().do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.RateLimited)
	if er.RetryAfterSeconds == nil || *er.RetryAfterSeconds <= 0 || *er.RetryAfterSeconds > 121 {
		t.Fatalf("retryAfterSeconds = %v", er.RetryAfterSeconds)
	}
	// Only the first refusal of the minute was logged, with its real reason.
	if n := e.count(`SELECT count(*) FROM auth_attempts WHERE event = 'pairing_request' AND NOT ok`); n != 1 {
		t.Fatalf("logged %d refusals, want 1", n)
	}
	if n := e.count(`SELECT count(*) FROM auth_attempts WHERE NOT ok AND detail = 'refused: too_many_pending'`); n != 1 {
		t.Fatal("refusal logged without its reason")
	}
	// Others aren't affected.
	want(t, e.newClient("elsewhere").do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)

	// A minute on, the next refusal is logged, as rate_limited.
	e.clock.advance(time.Minute)
	wantErr(t, fromHome().do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.RateLimited)
	if n := e.count(`SELECT count(*) FROM auth_attempts WHERE NOT ok AND detail = 'refused: rate_limited'`); n != 1 {
		t.Fatal("rate_limited refusal not logged")
	}

	// After the codes expire and tokens refill, re-issuing a code for an
	// expired device counts against the same limits.
	e.clock.advance(10 * time.Minute)
	want(t, first.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
	want(t, fromHome().do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
	wantErr(t, fromHome().do(http.MethodPost, "/api/auth/device", nil), http.StatusTooManyRequests, api.TooManyPending)
}

func TestPairingLimitsIPv6Prefix(t *testing.T) {
	e := newEnv(t)
	for i, addr := range []string{"[2001:db8:1:2::5]:4000", "[2001:db8:1:2:ffff::9]:4000", "[2001:db8:1:2::77]:4000"} {
		c := e.newClient("v6")
		c.remote = addr
		r := c.do(http.MethodPost, "/api/auth/device", nil)
		if i < 2 {
			want(t, r, http.StatusOK)
		} else {
			wantErr(t, r, http.StatusTooManyRequests, api.TooManyPending)
		}
	}
	other := e.newClient("v6 other")
	other.remote = "[2001:db8:1:3::5]:4000"
	want(t, other.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)

	if got := ipKey("2001:db8:1:2:aaaa::1"); got != "2001:db8:1:2::/64" {
		t.Fatalf("ipKey v6 = %q", got)
	}
	if got := ipKey("203.0.113.5"); got != "203.0.113.5" {
		t.Fatalf("ipKey v4 = %q", got)
	}
}

func TestIPLimiterRefills(t *testing.T) {
	l := newIPLimiter(pairBurst, pairRefill)
	now := time.Unix(1_000_000, 0)
	for range 5 {
		if ok, _ := l.allow("k", now); !ok {
			t.Fatal("burst refused")
		}
	}
	ok, wait := l.allow("k", now)
	if ok || wait < 2*time.Minute || wait > 2*time.Minute+time.Second {
		t.Fatalf("empty bucket: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.allow("k", now.Add(2*time.Minute)); !ok {
		t.Fatal("no token after 2 minutes")
	}
	if ok, _ := l.allow("k", now.Add(2*time.Minute)); ok {
		t.Fatal("two tokens after 2 minutes")
	}
	// Idle buckets are swept.
	l.allow("other", now.Add(30*time.Minute))
	if _, ok := l.m["k"]; ok {
		t.Fatal("idle bucket kept")
	}
}

// 4. Five wrong setup codes invalidate every outstanding one.
func TestSetupCodeGuessBudget(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	c.pair()
	ctx := context.Background()
	code, _, err := e.svc.CreateSetupCode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wrong := func() {
		t.Helper()
		wantErr(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: "AAA-AAA"}), http.StatusBadRequest, api.InvalidCode)
	}
	for range 4 {
		wrong()
	}
	if n := e.count(`SELECT setup_failures FROM owner`); n != 4 {
		t.Fatalf("setup_failures = %d, want 4", n)
	}
	wrong() // the fifth
	if n := e.count(`SELECT count(*) FROM setup_codes`); n != 0 {
		t.Fatalf("%d setup codes left after 5 wrong ones", n)
	}
	wantErr(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusBadRequest, api.InvalidCode)

	// A new code starts a new budget.
	code, _, _ = e.svc.CreateSetupCode(ctx)
	if n := e.count(`SELECT setup_failures FROM owner`); n != 0 {
		t.Fatalf("setup_failures = %d after a new code", n)
	}
	for range 4 {
		wrong()
	}
	want(t, c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: code}), http.StatusOK)

	// Concurrent wrong guesses are all counted.
	e.svc.CreateSetupCode(ctx)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.do(http.MethodPost, "/api/auth/setup/redeem", api.CodeRequest{Code: "BBB-BBB"})
		}()
	}
	wg.Wait()
	if n := e.count(`SELECT setup_failures FROM owner`); n != 4 {
		t.Fatalf("setup_failures = %d after 4 concurrent guesses", n)
	}
}

// 5. The hash queue is bounded, honours cancellation, and the pause is
// checked again once a slot is held.
func TestHasherQueue(t *testing.T) {
	h := newHasher(argonParams{memoryKiB: 64, time: 1, threads: 1, saltLen: 16, keyLen: 32})
	h.max = 1
	ctx := context.Background()
	r1, err := h.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := h.acquire(ctx)

	wctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		_, err := h.acquire(wctx)
		done <- err
	}()
	waitFor(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.waiting == 1 })
	if _, err := h.acquire(ctx); !errors.Is(err, errHashBusy) {
		t.Fatalf("full queue: %v, want errHashBusy", err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled waiter: %v", err)
	}
	r1()
	r2()
	if _, err := h.hash(ctx, "fine now"); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordBusyAndPauseRecheck(t *testing.T) {
	e, laptop, secret := setUpOwner(t)
	h := e.svc.hasher
	ctx := context.Background()
	r1, _ := h.acquire(ctx)
	r2, _ := h.acquire(ctx)

	h.max = 0
	wantErr(t, laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}),
		http.StatusTooManyRequests, api.Busy)

	// A request waiting for a slot sees a pause that started meanwhile.
	h.max = maxHashWaiters
	res := make(chan resp, 1)
	go func() {
		res <- laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)})
	}()
	waitFor(t, func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.waiting == 1 })
	if _, err := e.db.Exec(`UPDATE owner SET paused_until = ?`, e.clock.now().Add(time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	r1()
	wantErr(t, <-res, http.StatusTooManyRequests, api.Paused)
	r2()
	if laptop.cookies[sessionCookie] != nil {
		t.Fatal("signed in while paused")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting")
		}
		time.Sleep(time.Millisecond)
	}
}

// 6. Reset refuses to keep an expired device.
func TestResetRefusesExpiredDevice(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	st := c.pair()
	e.clock.advance(deviceTTL + time.Second)
	if err := e.svc.ResetSignin(context.Background(), st.Id); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("reset keeping an expired device: %v", err)
	}
}

// 7. GET /api/auth/device is read-only; POSTs and signed-in requests slide.
func TestDeviceGetDoesNotSlide(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	st := c.pair()
	lastSeen := func() int { return e.count(`SELECT last_seen_at FROM devices WHERE id = ?`, st.Id) }
	before := lastSeen()

	e.clock.advance(2 * time.Hour)
	r := c.do(http.MethodGet, "/api/auth/device", nil)
	want(t, r, http.StatusOK)
	if len(r.Result().Cookies()) != 0 || lastSeen() != before {
		t.Fatal("GET refreshed the device")
	}
	want(t, c.do(http.MethodPost, "/api/auth/device", nil), http.StatusOK)
	if lastSeen() == before {
		t.Fatal("same-origin POST didn't refresh the device")
	}

	// Signed in: a GET behind RequireSession slides it.
	c.setup(nil)
	before = lastSeen()
	e.clock.advance(2 * time.Hour)
	r = c.do(http.MethodGet, "/api/auth/devices", nil)
	want(t, r, http.StatusOK)
	if lastSeen() == before {
		t.Fatal("signed-in request didn't refresh the device")
	}
	// Without a session, RequireSession refuses before touching the device.
	stranger := e.newClient("other")
	ss := stranger.pair()
	before = e.count(`SELECT last_seen_at FROM devices WHERE id = ?`, ss.Id)
	e.clock.advance(2 * time.Hour)
	wantErr(t, stranger.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	if e.count(`SELECT last_seen_at FROM devices WHERE id = ?`, ss.Id) != before {
		t.Fatal("unauthenticated request refreshed the device")
	}
}

// 9. Device and session ids are never reused, and removing a device drops
// its challenges.
func TestIDsNotReusedAndChallengesCleared(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.newClient("a")
	as := a.pair()
	a.setup(newSoftAuthenticator(t))
	var sessID int64
	if err := e.db.QueryRow(`SELECT id FROM sessions`).Scan(&sessID); err != nil {
		t.Fatal(err)
	}
	want(t, a.do(http.MethodPost, "/api/auth/passkey/begin", nil), http.StatusOK)
	if err := e.svc.RemoveDevice(ctx, as.Id); err != nil {
		t.Fatal(err)
	}
	for k := range e.svc.ceremony.m {
		if k.device == as.Id {
			t.Fatal("removed device's challenge kept")
		}
	}
	b := e.newClient("b")
	bs := b.pair()
	if bs.Id == as.Id {
		t.Fatalf("device id %d reused", bs.Id)
	}
	want(t, b.do(http.MethodPost, "/api/auth/passkey/begin", nil), http.StatusOK) // a challenge for reset to clear
	if err := e.svc.ResetSignin(ctx, bs.Id); err != nil {
		t.Fatal(err)
	}
	if len(e.svc.ceremony.m) != 0 {
		t.Fatal("reset kept challenges")
	}
	b.setup(nil)
	var newSess int64
	if err := e.db.QueryRow(`SELECT id FROM sessions`).Scan(&newSess); err != nil {
		t.Fatal(err)
	}
	if newSess <= sessID {
		t.Fatalf("session id %d reused (old %d)", newSess, sessID)
	}
}

// 10. Approval names the device shown, not just the code.
func TestApproveNeedsTheShownDevice(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a, b := e.newClient("a"), e.newClient("b")
	r := a.do(http.MethodPost, "/api/auth/device", nil)
	var sa api.DeviceState
	r.decode(t, &sa)
	r = b.do(http.MethodPost, "/api/auth/device", nil)
	var sb api.DeviceState
	r.decode(t, &sb)

	if err := e.svc.ApproveDevice(ctx, sb.Id, sa.Pairing.Code); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("approve with another device's code: %v", err)
	}
	if err := e.svc.ApproveDevice(ctx, sa.Id, sa.Pairing.Code); err != nil {
		t.Fatal(err)
	}
	if a.state().Status != api.Paired || b.state().Status != api.Pending {
		t.Fatal("wrong device paired")
	}
}
