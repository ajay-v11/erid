package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	NewMux().ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.HasPrefix(rec.Body.String(), "ok ") {
		t.Fatalf("body = %q, want it to start with %q", rec.Body.String(), "ok ")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("ERID_ADDR", "127.0.0.1:9999")
	c, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "127.0.0.1:9999" {
		t.Fatalf("Addr = %q", c.Addr)
	}
}

func TestLoadConfigRejectsEmpty(t *testing.T) {
	t.Setenv("ERID_ORIGIN", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("want an error for an empty ERID_ORIGIN")
	}
}
