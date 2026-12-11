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
	if c.BackupRecipientsFile != "/etc/erid/backup.agepub" || c.BackupSecretsFile != "/etc/erid/backup.env" {
		t.Fatalf("backup files %q %q", c.BackupRecipientsFile, c.BackupSecretsFile)
	}
}

func TestLoadConfigRejectsEmpty(t *testing.T) {
	t.Setenv("ERID_ORIGIN", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("want an error for an empty ERID_ORIGIN")
	}
}

func TestLoadConfigJournalTimezone(t *testing.T) {
	for _, tz := range []string{"America/New_York", "not/a/timezone", "", "Local"} {
		t.Run(tz, func(t *testing.T) {
			t.Setenv("ERID_TZ", tz)
			cfg, err := LoadConfig()
			if tz == "America/New_York" {
				if err != nil || cfg.Timezone.String() != tz {
					t.Fatalf("wanted configured timezone %q, got %v (%v)", tz, cfg.Timezone, err)
				}
			} else if err == nil {
				t.Fatalf("accepted invalid or implicit timezone %q", tz)
			}
		})
	}
}
