package auth

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

func TestSessionExpirySlides(t *testing.T) {
	e := newEnv(t)
	c := e.newClient("phone")
	c.pair()
	c.setup(nil)
	want(t, c.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)

	e.clock.advance(89 * 24 * time.Hour)
	want(t, c.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK) // slides to +90d
	e.clock.advance(89 * 24 * time.Hour)
	want(t, c.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)
	e.clock.advance(90*24*time.Hour + time.Second)
	wantErr(t, c.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	// The device itself is still paired (its cookie lasts 400 days from last use).
	if st := c.state(); st.Status != api.Paired || st.SignedIn {
		t.Fatalf("state = %+v", st)
	}
}

func TestSignOutOneAndAll(t *testing.T) {
	e := newEnv(t)
	phone := e.newClient("phone")
	phone.pair()
	secret := phone.setup(nil)
	laptop := e.newClient("laptop")
	ls := laptop.pair()
	e.clock.advance(30 * time.Second)
	want(t, laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}), http.StatusOK)

	r := phone.do(http.MethodGet, "/api/auth/devices", nil)
	want(t, r, http.StatusOK)
	var list api.DeviceList
	r.decode(t, &list)
	if len(list.Devices) != 2 || !list.Devices[0].Current || !list.Devices[0].SignedIn || !list.Devices[1].SignedIn {
		t.Fatalf("devices = %+v", list)
	}

	// Sign out the laptop from the phone.
	want(t, phone.do(http.MethodPost, fmt.Sprintf("/api/auth/devices/%d/signout", ls.Id), nil), http.StatusNoContent)
	wantErr(t, laptop.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	want(t, phone.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)
	wantErr(t, phone.do(http.MethodPost, "/api/auth/devices/9999/signout", nil), http.StatusNotFound, api.NotFound)

	// Sign out this device.
	e.clock.advance(30 * time.Second)
	want(t, laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}), http.StatusOK)
	want(t, laptop.do(http.MethodPost, "/api/auth/signout", nil), http.StatusNoContent)
	if laptop.cookies[sessionCookie] != nil {
		t.Fatal("session cookie not cleared")
	}
	want(t, phone.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)

	// Everywhere, this device included.
	e.clock.advance(30 * time.Second)
	want(t, laptop.do(http.MethodPost, "/api/auth/password", api.PasswordSignInRequest{Password: testPassword, Code: e.totp(secret)}), http.StatusOK)
	want(t, phone.do(http.MethodPost, "/api/auth/signout-all", nil), http.StatusNoContent)
	wantErr(t, phone.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	wantErr(t, laptop.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	if n := e.count(`SELECT count(*) FROM sessions`); n != 0 {
		t.Fatalf("%d sessions left", n)
	}
	// Devices stay paired.
	if st := phone.state(); st.Status != api.Paired {
		t.Fatalf("phone = %+v", st)
	}
}

func TestRemovedDeviceLosesSession(t *testing.T) {
	e := newEnv(t)
	phone := e.newClient("phone")
	st := phone.pair()
	phone.setup(nil)
	want(t, phone.do(http.MethodGet, "/api/auth/devices", nil), http.StatusOK)
	if err := e.svc.RemoveDevice(context.Background(), st.Id); err != nil {
		t.Fatal(err)
	}
	wantErr(t, phone.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	wantErr(t, phone.do(http.MethodGet, "/api/auth/device", nil), http.StatusUnauthorized, api.NoDevice)
}

func TestSessionNeedsItsOwnDevice(t *testing.T) {
	e := newEnv(t)
	phone := e.newClient("phone")
	phone.pair()
	phone.setup(nil)
	// A stolen session cookie used from another paired device is refused.
	thief := e.newClient("thief")
	thief.pair()
	thief.cookies[sessionCookie] = phone.cookies[sessionCookie]
	wantErr(t, thief.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
	// And with no device cookie at all.
	delete(thief.cookies, deviceCookie)
	wantErr(t, thief.do(http.MethodGet, "/api/auth/devices", nil), http.StatusUnauthorized, api.Unauthorized)
}

func TestRequireSessionContext(t *testing.T) {
	e := newEnv(t)
	phone := e.newClient("phone")
	st := phone.pair()
	phone.setup(nil)
	var got Session
	h := e.svc.RequireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = SessionFrom(r.Context())
		w.WriteHeader(http.StatusTeapot)
	}))
	e.handler = h
	want(t, phone.do(http.MethodGet, "/anything", nil), http.StatusTeapot)
	if got.DeviceID != st.Id || got.ID == 0 {
		t.Fatalf("session in context = %+v", got)
	}
}
