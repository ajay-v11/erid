package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
)

func TestModelsCLI(t *testing.T) {
	db, err := core.OpenDB(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := core.Migrate(t.Context(), db, models.Migrations()); err != nil {
		t.Fatal(err)
	}
	box, err := core.NewBox([]byte(rand.Text() + rand.Text())[:32])
	if err != nil {
		t.Fatal(err)
	}
	svc, err := models.New(db, models.Options{Box: box, Timezone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	key := "test-" + rand.Text()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			http.Error(w, `{"error":"bad key"}`, 401)
			return
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"flash"}]}`)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":1000000,\"completion_tokens\":0}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	var all bytes.Buffer
	run := func(stdin string, args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		err := runModels(context.Background(), svc, args, strings.NewReader(stdin), &out)
		all.Write(out.Bytes())
		return out.String(), err
	}
	must := func(stdin string, args ...string) string {
		t.Helper()
		out, err := run(stdin, args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out
	}

	if _, err := run("", "add-provider", "ds", "openai", srv.URL+"/v1"); err == nil {
		t.Fatal("a provider needs a key on stdin")
	}
	must(key+"\n", "add-provider", "ds", "openai", srv.URL+"/v1")
	// Running it again updates instead of failing, so the seed can rerun.
	if out := must(key+"\n", "add-provider", "ds", "openai", srv.URL+"/v1"); !strings.Contains(out, "Updated") {
		t.Fatalf("second add: %s", out)
	}
	if _, err := run(key, "add-provider", "ds", "anthropic", srv.URL+"/v1"); err == nil {
		t.Fatal("the kind can't change")
	}
	if out := must("", "test", "ds"); !strings.Contains(out, "1 models listed") {
		t.Fatalf("test: %s", out)
	}

	must("", "add-model", "ds", "flash", "--currency", "INR", "--input", "14", "--cached", "0.25", "--output", "55",
		"--context", "1048576", "--request", `{"reasoning_effort":"none"}`)
	must("", "add-model", "ds", "pro", "--input", "1", "--output", "2")
	if out := must("", "add-model", "ds", "flash", "--name", "Flash"); !strings.Contains(out, "Updated") || !strings.Contains(out, "₹14") {
		t.Fatalf("update keeps prices: %s", out)
	}
	if _, err := run("", "add-model", "ds", "flash", "--request", "nope"); err == nil {
		t.Fatal("bad --request JSON")
	}
	if out := must("", "catalogue"); !strings.Contains(out, "Flash") || !strings.Contains(out, `"reasoning_effort":"none"`) {
		t.Fatalf("catalogue: %s", out)
	}

	if _, err := run("", "set-fallback", "main", "ds", "pro"); err == nil {
		t.Fatal("a fallback needs a model first")
	}
	must("", "set-default", "main", "ds", "flash")
	must("", "set-fallback", "main", "ds", "pro")
	if _, err := run("", "set-default", "nobody", "ds", "flash"); err == nil {
		t.Fatal("unknown profile")
	}
	if out := must("", "defaults"); !strings.Contains(out, "main          ds/flash  ds/pro") {
		t.Fatalf("defaults: %s", out)
	}

	must("", "set-budget", "500")
	must("", "set-rate", "90")
	if _, err := run("", "set-rate", "0"); err == nil {
		t.Fatal("rate must be positive")
	}
	if out := must("", "test", "ds", "flash"); !strings.Contains(out, "chat ok") {
		t.Fatalf("chat test: %s", out)
	}
	out := must("", "usage")
	// The chat test: 1M uncached input tokens at ₹14.
	if !strings.Contains(out, "₹14.00 of ₹500.00 (3%)") || !strings.Contains(out, "USD→INR     ₹90.00") {
		t.Fatalf("usage: %s", out)
	}

	must("wrong-key\n", "set-key", "ds")
	if _, err := run("", "test", "ds"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a wrong key fails the test: %v", err)
	}

	// A provider in use by a profile can't be removed; one that isn't can.
	if _, err := run("", "remove-provider", "ds"); err == nil {
		t.Fatal("removed a provider that main uses")
	}
	must(key+"\n", "add-provider", "spare", "openai", srv.URL+"/v1")
	must("", "add-model", "spare", "flash", "--input", "1", "--output", "2")
	if out := must("", "remove-provider", "spare"); !strings.Contains(out, "Removed provider spare") {
		t.Fatalf("remove: %s", out)
	}
	if out := must("", "providers"); strings.Contains(out, "spare") {
		t.Fatalf("spare still listed: %s", out)
	}
	if strings.Contains(all.String(), key) {
		t.Fatal("an API key was printed")
	}
}
