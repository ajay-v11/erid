package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/auth"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/journal"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/plans"
)

func TestModuleCSRFWiring(t *testing.T) {
	const origin = "https://erid.test"
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := core.Migrate(t.Context(), db, auth.Migrations(), journal.Migrations(), plans.Migrations()); err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(db, auth.Options{Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	j, err := journal.New(db, journal.Options{DataDir: dir, Timezone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	p, err := plans.New(db, plans.Options{Timezone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandler(a, j, p, nil, nil)
	const (
		photos    = "/api/journal/photos"
		entry     = "/api/journal/days/2026-12-11/entry"
		tasks     = "/api/plans/tasks"
		multipart = "multipart/form-data; boundary=photo"
		jsonType  = "application/json"
	)
	for _, tc := range []struct {
		name, method, path, contentType string
		origins                         []string
		status                          int
		code                            api.ErrorCode
	}{
		{"upload without origin", "POST", photos, multipart, nil, 403, api.ForbiddenOrigin},
		{"upload from elsewhere", "POST", photos, multipart, []string{"https://other.test"}, 403, api.ForbiddenOrigin},
		{"upload with two origins", "POST", photos, multipart, []string{origin, origin}, 403, api.ForbiddenOrigin},
		{"multipart upload reaches session check", "POST", photos, multipart, []string{origin}, 401, api.Unauthorized},
		{"upload requires multipart", "POST", photos, jsonType, []string{origin}, 415, api.UnsupportedMediaType},
		{"multipart blocked for another method", "PUT", photos, multipart, []string{origin}, 415, api.UnsupportedMediaType},
		{"multipart blocked for another path", "POST", photos + "/other", multipart, []string{origin}, 415, api.UnsupportedMediaType},
		{"multipart blocked for encoded path", "POST", "/api/journal/%70hotos", multipart, []string{origin}, 415, api.UnsupportedMediaType},
		{"entry origin checked first", "PUT", entry, jsonType, nil, 403, api.ForbiddenOrigin},
		{"entry requires JSON", "PUT", entry, multipart, []string{origin}, 415, api.UnsupportedMediaType},
		{"entry reaches session check", "PUT", entry, jsonType, []string{origin}, 401, api.Unauthorized},
		{"Rocky stream requires origin", "POST", "/api/rocky/chats/1/messages", jsonType, nil, 403, api.ForbiddenOrigin},
		{"Rocky status requires session", "GET", "/api/rocky/status", "", nil, 401, api.Unauthorized},
		{"Rocky stream requires session", "POST", "/api/rocky/chats/1/messages", jsonType, []string{origin}, 401, api.Unauthorized},
		{"unknown read", "GET", "/api/journal/missing", "", nil, 404, api.NotFound},
		{"unknown write", "POST", "/api/journal/missing", jsonType, []string{origin}, 404, api.NotFound},
		{"planning write origin checked first", "POST", tasks, jsonType, nil, 403, api.ForbiddenOrigin},
		{"planning write requires JSON", "POST", tasks, multipart, []string{origin}, 415, api.UnsupportedMediaType},
		{"planning write reaches session check", "POST", tasks, jsonType, []string{origin}, 401, api.Unauthorized},
		{"planning read requires session", "GET", "/api/plans/today", "", nil, 401, api.Unauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, origin+tc.path, nil)
			for _, from := range tc.origins {
				req.Header.Add("Origin", from)
			}
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			var got api.Error
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("want JSON error, got %s (%v)", rec.Body, err)
			}
			if rec.Code != tc.status || got.Error != tc.code || got.Message == "" || rec.Header().Get("Content-Type") != jsonType {
				t.Fatalf("got %d %+v, want %d %s", rec.Code, got, tc.status, tc.code)
			}
		})
	}
}

func TestModelsWiring(t *testing.T) {
	const origin = "https://erid.test"
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := core.Migrate(t.Context(), db, auth.Migrations(), journal.Migrations(), plans.Migrations(), models.Migrations()); err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(db, auth.Options{Origin: origin})
	if err != nil {
		t.Fatal(err)
	}
	j, err := journal.New(db, journal.Options{DataDir: dir, Timezone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	p, err := plans.New(db, plans.Options{Timezone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	cfg := core.Config{MasterKeyFile: filepath.Join(dir, "master.key"), Timezone: time.UTC}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if openModels(cfg, db, log) != nil {
		t.Fatal("models on without a master key")
	}
	if err := core.WriteMasterKey(cfg.MasterKeyFile); err != nil {
		t.Fatal(err)
	}
	m := openModels(cfg, db, log)
	if m == nil {
		t.Fatal("models off with a master key")
	}
	for _, tc := range []struct {
		name    string
		svc     *models.Service
		method  string
		origins []string
		status  int
		code    api.ErrorCode
	}{
		{"off", nil, "GET", nil, 404, ""},
		{"read needs a session", m, "GET", nil, 401, api.Unauthorized},
		{"write needs the origin", m, "POST", nil, 403, api.ForbiddenOrigin},
		{"write needs a session", m, "POST", []string{origin}, 401, api.Unauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, origin+"/api/models/providers", strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			for _, o := range tc.origins {
				req.Header.Add("Origin", o)
			}
			rec := httptest.NewRecorder()
			newHandler(a, j, p, tc.svc, nil).ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, tc.status)
			}
			if tc.code != "" {
				var got api.Error
				if json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Error != tc.code {
					t.Fatalf("got %s, want %s", rec.Body, tc.code)
				}
			}
		})
	}
}
