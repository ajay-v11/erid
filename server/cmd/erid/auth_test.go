package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ajay-v11/erid/server/auth"
	"github.com/ajay-v11/erid/server/core"
)

func TestAuthCLI(t *testing.T) {
	ctx := context.Background()
	db, err := core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := core.Migrate(ctx, db, auth.Migrations()); err != nil {
		t.Fatal(err)
	}
	svc, err := auth.New(db, auth.Options{Origin: "https://erid.test"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.Routes(mux)

	// A browser asks to pair.
	req := httptest.NewRequest("POST", "https://erid.test/api/auth/device", strings.NewReader("{}"))
	req.Header.Set("Origin", "https://erid.test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TestBrowser/1.0")
	rec := httptest.NewRecorder()
	auth.CSRF("https://erid.test")(mux).ServeHTTP(rec, req)
	body := rec.Body.String()
	i := strings.Index(body, `"code":"`)
	if i < 0 {
		t.Fatalf("no code in %s", body)
	}
	code := body[i+8 : i+15]

	run := func(input string, args ...string) (string, error) {
		var out bytes.Buffer
		err := runAuth(ctx, svc, args, strings.NewReader(input), &out)
		return out.String(), err
	}

	out, err := run("n\n", "add-device", code)
	if err != nil || !strings.Contains(out, "TestBrowser/1.0") || !strings.Contains(out, "Not added.") {
		t.Fatalf("decline: %q, %v", out, err)
	}
	out, err = run("", "add-device", code) // EOF means no
	if err != nil || !strings.Contains(out, "Not added.") {
		t.Fatalf("eof: %q, %v", out, err)
	}
	out, err = run("y\n", "add-device", code)
	if err != nil || !strings.Contains(out, "Added as device 1.") {
		t.Fatalf("approve: %q, %v", out, err)
	}
	if _, err := run("y\n", "add-device", code); err == nil {
		t.Fatal("approved twice")
	}
	out, err = run("", "devices")
	if err != nil || !strings.Contains(out, "paired") || !strings.Contains(out, "TestBrowser/1.0") {
		t.Fatalf("devices: %q, %v", out, err)
	}
	out, err = run("", "setup")
	if err != nil || !strings.Contains(out, "Setup code: ") {
		t.Fatalf("setup: %q, %v", out, err)
	}
	if _, err := run("y\n", "reset-signin"); err == nil {
		t.Fatal("reset-signin without --keep accepted")
	}
	out, err = run("n\n", "reset-signin", "--keep", "1")
	if err != nil || !strings.Contains(out, "Nothing changed.") {
		t.Fatalf("reset decline: %q, %v", out, err)
	}
	out, err = run("y\n", "reset-signin", "--keep", "1")
	if err != nil || !strings.Contains(out, "Sign-in reset.") {
		t.Fatalf("reset: %q, %v", out, err)
	}
	out, err = run("", "remove-device", "1")
	if err != nil || !strings.Contains(out, "Removed device 1.") {
		t.Fatalf("remove: %q, %v", out, err)
	}
	if _, err := run("", "remove-device", "1"); err == nil {
		t.Fatal("removed twice")
	}
	if _, err := run("", "bogus"); err == nil {
		t.Fatal("unknown subcommand accepted")
	}
}
