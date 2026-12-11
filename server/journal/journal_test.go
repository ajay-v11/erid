package journal_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/ajay-v11/erid/server/api"
	"github.com/ajay-v11/erid/server/auth"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/journal"
)

const (
	origin = "https://erid.test"
	prefix = "/api/journal"
	day    = "2026-12-11"
	today  = prefix + "/days/" + day
)

type harness struct {
	t       *testing.T
	dir     string
	db      *sql.DB
	journal *journal.Service
	handler http.Handler
	now     time.Time
	cookies map[string]*http.Cookie
}

func newHarness(t *testing.T, signedIn bool) *harness {
	t.Helper()
	t.Setenv("ERID_TZ", "Asia/Kolkata")
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		t: t, dir: t.TempDir(), cookies: make(map[string]*http.Cookie),
		now: time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC), // 23:30 in India
	}
	h.db, err = core.OpenDB(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.db.Close() })
	ctx := context.Background()
	if err := core.Migrate(ctx, h.db, auth.Migrations(), journal.Migrations()); err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(h.db, auth.Options{Origin: origin, Now: func() time.Time { return h.now }})
	if err != nil {
		t.Fatal(err)
	}
	j, err := journal.New(h.db, journal.Options{DataDir: h.dir, Timezone: cfg.Timezone, Now: func() time.Time { return h.now }})
	if err != nil {
		t.Fatal(err)
	}
	h.journal = j
	mux := http.NewServeMux()
	a.Routes(mux)
	j.Routes(mux, a)
	h.handler = auth.CSRF(origin)(mux)
	if !signedIn {
		return h
	}
	device := decode[api.DeviceState](t, h.do("POST", "/api/auth/device", `{}`, 200))
	if err := a.ApproveDevice(ctx, device.Id, device.Pairing.Code); err != nil {
		t.Fatal(err)
	}
	code, _, err := a.CreateSetupCode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	h.do("POST", "/api/auth/setup/redeem", fmt.Sprintf(`{"code":%q}`, code), 200)
	h.do("POST", "/api/auth/setup/password", `{"password":"`+journalTestPassword+`"}`, 200)
	enrollment := decode[api.TotpEnrollment](t, h.do("POST", "/api/auth/setup/totp", `{}`, 200))
	code, err = totp.GenerateCodeCustom(enrollment.Secret, h.now, totp.ValidateOpts{
		Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.do("POST", "/api/auth/setup/confirm", fmt.Sprintf(`{"code":%q}`, code), 200)
	return h
}

func (h *harness) request(method, path, from, contentType string, body io.Reader, status int) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, origin+path, body)
	if from != "" {
		req.Header.Set("Origin", from)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, c := range h.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		h.cookies[c.Name] = c
	}
	if rec.Code != status {
		h.t.Fatalf("%s %s: status %d, want %d: %.500s", method, path, rec.Code, status, rec.Body.String())
	}
	return rec
}

func (h *harness) do(method, path, body string, status int) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.request(method, path, origin, "application/json", strings.NewReader(body), status)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestEntryCRUD(t *testing.T) {
	h := newHarness(t, true)
	if got := decode[api.JournalDay](t, h.do("GET", today, "", 200)); got.Entry != nil || got.Mood != nil || got.Moments == nil {
		t.Fatalf("empty day: %+v", got)
	}
	path := today + "/entry"
	first := h.do("PUT", path, `{"text":"# First\n\nThe river."}`, 200)
	stamp := decode[map[string]int64](t, first)["updated_at"]
	h.now = h.now.Add(time.Minute)
	retry := h.do("PUT", path, `{"text":"# First\n\nThe river."}`, 200)
	if first.Body.String() != retry.Body.String() || stamp == 0 {
		t.Fatalf("identical save changed timestamp: %s / %s", first.Body, retry.Body)
	}
	h.do("PUT", path, `{"text":"Edited"}`, 200)
	got := decode[api.JournalDay](t, h.do("GET", today, "", 200)).Entry
	if got == nil || got.Text != "Edited" || got.CreatedAt != stamp || got.UpdatedAt != h.now.Unix() {
		t.Fatalf("saved entry: %+v", got)
	}
	h.do("PUT", path, `{"text":""}`, 200)
	h.do("PUT", path, `{"text":""}`, 200)
	if got := decode[api.JournalDay](t, h.do("GET", today, "", 200)); got.Entry != nil {
		t.Fatal("empty text did not delete the entry")
	}
}

func TestMoodRangeAndDelete(t *testing.T) {
	h := newHarness(t, true)
	path := today + "/mood"
	for _, data := range []string{`{"value":-1}`, `{"value":5}`, `{"value":2.5}`, `{"value":null}`, `{}`} {
		if got := decode[api.Error](t, h.do("PUT", path, data, 400)); got.Error != api.BadRequest {
			t.Fatalf("invalid mood error: %+v", got)
		}
	}
	h.do("PUT", path, `{"value":0}`, 200)
	h.do("PUT", path, `{"value":4,"word":"Proud and calm"}`, 200)
	mood := decode[api.JournalDay](t, h.do("GET", today, "", 200)).Mood
	if mood == nil || mood.Value != 4 || mood.Word != "Proud and calm" {
		t.Fatalf("saved mood: %+v", mood)
	}
	h.do("DELETE", path, `{}`, 204)
	h.do("DELETE", path, `{}`, 204)
	if decode[api.JournalDay](t, h.do("GET", today, "", 200)).Mood != nil {
		t.Fatal("mood still exists")
	}
}

func TestWhitespaceEntryDeletes(t *testing.T) {
	h := newHarness(t, true)
	h.do("PUT", today+"/entry", `{"text":"a draft"}`, 200)
	h.do("PUT", today+"/entry", `{"text":" \t\n\u0085\u2003"}`, 200)
	if got := decode[api.JournalDay](t, h.do("GET", today, "", 200)); got.Entry != nil {
		t.Fatalf("whitespace save left an entry: %+v", got.Entry)
	}
}

func TestEntryHasOwnBodyLimit(t *testing.T) {
	h := newHarness(t, true)
	text := strings.Repeat("అ", 22000) // Above the 64 KiB limit in UTF-8.
	h.do("PUT", today+"/entry", fmt.Sprintf(`{"text":%q}`, text), 200)
	if got := decode[api.JournalDay](t, h.do("GET", today, "", 200)).Entry; got == nil || got.Text != text {
		t.Fatal("large Telugu entry did not round-trip")
	}
	for _, r := range []*httptest.ResponseRecorder{
		h.do("PUT", today+"/mood", fmt.Sprintf(`{"value":2,"word":%q}`, text), 413),
		h.do("PUT", today+"/entry", `{"text":"`+strings.Repeat("a", 1<<20)+`"}`, 413),
	} {
		if got := decode[api.Error](t, r); got.Error != api.PayloadTooLarge {
			t.Fatalf("body limit error: %+v", got)
		}
	}
}

func momentPath(id int64) string { return fmt.Sprintf("%s/moments/%d", prefix, id) }

func TestMomentCRUDAndLocalDay(t *testing.T) {
	h := newHarness(t, true)
	h.do("POST", today+"/moments", `{}`, 400)
	h.do("POST", today+"/moments", `{"text":" `+strings.Repeat("a", 140)+`"}`, 400)
	h.do("POST", today+"/moments", fmt.Sprintf(`{"text":"next day","at":%d}`, h.now.Add(30*time.Minute).Unix()), 400)
	m := decode[api.JournalMoment](t, h.do("POST", today+"/moments", `{"text":"Chai"}`, 201))
	if m.Day != day || m.At != h.now.Unix() {
		t.Fatalf("23:30 IST assigned incorrectly: %+v", m)
	}
	next := prefix + "/days/2026-12-12"
	h.now = h.now.Add(30 * time.Minute)
	midnight := decode[api.JournalMoment](t, h.do("POST", next+"/moments", `{"text":"Midnight"}`, 201))
	if midnight.At != h.now.Unix() {
		t.Fatalf("00:00 IST assigned incorrectly: %+v", midnight)
	}
	backdated := decode[api.JournalMoment](t, h.do("POST", today+"/moments", `{"text":"Earlier"}`, 201))
	if backdated.At != time.Date(2026, 12, 11, 6, 30, 0, 0, time.UTC).Unix() {
		t.Fatalf("backdated moment did not default to local noon: %+v", backdated)
	}
	path := momentPath(m.Id)
	edited := decode[api.JournalMoment](t, h.do("PATCH", path, `{"text":"Chai on the balcony"}`, 200))
	if edited.Text != "Chai on the balcony" || edited.At != m.At || edited.UpdatedAt != h.now.Unix() {
		t.Fatalf("edited moment: %+v", edited)
	}
	got := decode[api.JournalDay](t, h.do("GET", today, "", 200))
	if got.Timezone != "Asia/Kolkata" || len(got.Moments) != 2 || got.Moments[0].Id != backdated.Id {
		t.Fatalf("day moments: %+v", got)
	}
	h.do("DELETE", path, `{}`, 204)
	h.do("PATCH", path, `{"text":"missing"}`, 404)
	h.do("DELETE", momentPath(backdated.Id), `{}`, 204)
	if len(decode[api.JournalDay](t, h.do("GET", today, "", 200)).Moments) != 0 {
		t.Fatal("deleted moments still exist")
	}
}

func TestPhotoUploadAndCascade(t *testing.T) {
	h := newHarness(t, true)
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var pngData, jpegData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, img, nil); err != nil {
		t.Fatal(err)
	}
	data := pngData.Bytes()
	id := h.upload(data, 201)
	path := prefix + "/photos/" + id
	checkStored := func(id, mime string, data []byte) {
		t.Helper()
		var storedMime, hash string
		var size, w, height int
		if err := h.db.QueryRow(`SELECT mime, bytes, width, height, sha256 FROM photos WHERE id = ?`, id).
			Scan(&storedMime, &size, &w, &height, &hash); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if storedMime != mime || size != len(data) || w != 3 || height != 2 || hash != hex.EncodeToString(sum[:]) {
			t.Fatalf("wrong photo metadata: %s, %d, %dx%d, %s", storedMime, size, w, height, hash)
		}
	}
	checkStored(id, "image/png", data)
	rec := h.do("GET", path, "", 200)
	if !bytes.Equal(rec.Body.Bytes(), data) || rec.Header().Get("Content-Type") != "image/png" ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "private") {
		t.Fatalf("photo response headers: %+v", rec.Header())
	}
	m := decode[api.JournalMoment](t, h.do("POST", today+"/moments", fmt.Sprintf(`{"photo_id":%q}`, id), 201))
	h.do("POST", today+"/moments", fmt.Sprintf(`{"photo_id":%q}`, id), 409)
	h.do("PATCH", momentPath(m.Id), `{"photo_id":null}`, 400) // a photo-only moment cannot be empty
	h.do("PATCH", momentPath(m.Id), `{"text":"Chai"}`, 200)
	replacement := h.upload(jpegData.Bytes(), 201)
	checkStored(replacement, "image/jpeg", jpegData.Bytes())
	h.do("PATCH", momentPath(m.Id), fmt.Sprintf(`{"photo_id":%q}`, replacement), 200)
	h.photoGone(id)
	h.do("DELETE", momentPath(m.Id), `{}`, 204)
	h.photoGone(replacement)
	detached := h.upload(data, 201)
	m = decode[api.JournalMoment](t, h.do("POST", today+"/moments", fmt.Sprintf(`{"text":"Chai","photo_id":%q}`, detached), 201))
	h.do("PATCH", momentPath(m.Id), `{"photo_id":null}`, 200)
	h.photoGone(detached)
}

func (h *harness) photoGone(id string) {
	h.t.Helper()
	h.do("GET", prefix+"/photos/"+id, "", 404)
	if _, err := os.Stat(filepath.Join(h.dir, "photos", id)); !os.IsNotExist(err) {
		h.t.Fatalf("photo file still present: %v", err)
	}
}

func multipartBody(t *testing.T, photo []byte) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	part, err := m.CreateFormFile("photo", "../../untrusted.svg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(photo); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, m.FormDataContentType()
}

func (h *harness) upload(photo []byte, status int) string {
	h.t.Helper()
	body, ct := multipartBody(h.t, photo)
	r := h.request("POST", prefix+"/photos", origin, ct, body, status)
	if status == 201 {
		return decode[map[string]string](h.t, r)["id"]
	}
	return ""
}

func TestPhotoValidationAndOrigin(t *testing.T) {
	h := newHarness(t, true)
	body, ct := multipartBody(t, []byte("<svg/>"))
	h.request("POST", prefix+"/photos", "https://elsewhere.test", ct, body, 403)
	h.request("POST", prefix+"/photos", "", ct, body, 403)
	h.do("POST", prefix+"/photos", `{}`, 415)
	h.upload([]byte("<svg/>"), 415)
	h.upload(make([]byte, (15<<20)+1), 413)
	files, err := os.ReadDir(filepath.Join(h.dir, "photos"))
	if err != nil || len(files) != 0 {
		t.Fatalf("invalid uploads left files: %v, %v", files, err)
	}
}

type deadlineRecorder struct {
	http.ResponseWriter
	read, write time.Time
}

func (w *deadlineRecorder) SetReadDeadline(deadline time.Time) error {
	w.read = deadline
	return nil
}

func (w *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	w.write = deadline
	return nil
}

func TestTransferDeadlines(t *testing.T) {
	h := newHarness(t, true)
	handler := h.handler
	var deadlines *deadlineRecorder
	h.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadlines = &deadlineRecorder{ResponseWriter: w}
		handler.ServeHTTP(deadlines, r)
	})
	check := func(start, got time.Time, duration time.Duration) {
		t.Helper()
		if got.Before(start.Add(duration)) || got.After(time.Now().Add(duration)) {
			t.Errorf("deadline %v not set %v after handler start", got, duration)
		}
	}
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	h.upload(photo.Bytes(), 201)
	check(start, deadlines.read, 5*time.Minute)
	check(start, deadlines.write, 6*time.Minute)
	start = time.Now()
	h.do("GET", prefix+"/export.zip", "", 200)
	check(start, deadlines.write, 10*time.Minute)
}

func TestWebPUpload(t *testing.T) {
	h := newHarness(t, true)
	// A 3×2 blue canvas, encoded as WebP (lossy and lossless).
	for _, fixture := range []struct{ encoding, mime, data string }{
		{"WebP lossy", "image/webp", "UklGRjgAAABXRUJQVlA4ICwAAACQAQCdASoDAAIAAgA0JaACdLoAA5gA/vmTb/+QH/+QH/+QH/8gP+IXeyAwAA=="},
		{"WebP lossless", "image/webp", "UklGRhwAAABXRUJQVlA4TA8AAAAvAkAAAAcQ0f/+ByKi/wEA"},
	} {
		t.Run(fixture.encoding, func(t *testing.T) {
			data, err := base64.StdEncoding.DecodeString(fixture.data)
			if err != nil {
				t.Fatal(err)
			}
			id := h.upload(data, 201)
			var width, height int
			if err := h.db.QueryRow(`SELECT width, height FROM photos WHERE id = ?`, id).Scan(&width, &height); err != nil {
				t.Fatal(err)
			}
			r := h.do("GET", prefix+"/photos/"+id, "", 200)
			if width != 3 || height != 2 || r.Header().Get("Content-Type") != fixture.mime || !bytes.Equal(data, r.Body.Bytes()) {
				t.Fatalf("wrong photo response: %dx%d %s", width, height, r.Header().Get("Content-Type"))
			}
		})
	}
}

func TestHEICAndHEIFRejected(t *testing.T) {
	h := newHarness(t, true)
	// A previously accepted 3×2 HEIC image.
	heic, err := base64.StdEncoding.DecodeString("AAAAGGZ0eXBoZWl4AAAAAG1pZjFoZWl4AAABZ21ldGEAAAAAAAAAIWhkbHIAAAAAAAAAAHBpY3QAAAAAAAAAAAAAAAAAAAAAImlsb2MAAAAAREAAAQABAAAAAAGHAAEAAAAAAAAAMwAAACNpaW5mAAAAAAABAAAAFWluZmUCAAAAAAEAAGh2YzEAAAAADnBpdG0AAAAAAAEAAADnaXBycAAAAMhpcGNvAAAAdGh2Y0MBBAgAAACZuAAAAAAe8AD8/fz8AAAPA2AAAQAXQAEMAf//BAgAAAMAmbgAAAMAAB66AkBhAAEAKUIBAQQIAAADAJm4AAADAAAeoCCBBFKW6q6a5uAhoMCAAAAMgAAAAwCEYgABAAZEAcFzwYkAAAAUaXNwZQAAAAAAAABAAAAAQAAAAChjbGFwAAAAAwAAAAEAAAACAAAAAf///8MAAAAC////wgAAAAIAAAAQcGl4aQAAAAADDAwMAAAAF2lwbWEAAAAAAAAAAQABBIECBIMAAAA7bWRhdAAAAC8oAa8TIWZywPUnbc//95tyIP3qJR/wL2DX9DrdvRHrZgVT/7qZqMw4toCIpGqk2A==")
	if err != nil {
		t.Fatal(err)
	}
	heif := bytes.Clone(heic)
	copy(heif[8:12], "mif1")
	for name, data := range map[string][]byte{"HEIC": heic, "HEIF": heif} {
		t.Run(name, func(t *testing.T) {
			body, ct := multipartBody(t, data)
			rec := h.request("POST", prefix+"/photos", origin, ct, body, 415)
			if got := decode[api.Error](t, rec); got.Error != api.UnsupportedType || got.Message == "" {
				t.Fatalf("unsupported photo error: %+v", got)
			}
		})
	}
}

func TestPruneUnattachedPhotos(t *testing.T) {
	h := newHarness(t, true)
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	old := h.upload(data.Bytes(), 201)
	attached := h.upload(data.Bytes(), 201)
	h.do("POST", today+"/moments", fmt.Sprintf(`{"photo_id":%q}`, attached), 201)
	h.now = h.now.Add(time.Second)
	boundary := h.upload(data.Bytes(), 201)
	h.now = h.now.Add(24 * time.Hour)
	for range 2 {
		if err := h.journal.PrunePhotos(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	var exists bool
	if err := h.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM photos WHERE id = ?)`, old).Scan(&exists); err != nil || exists {
		t.Fatalf("expired photo still in DB: %t, %v", exists, err)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "photos", old)); !os.IsNotExist(err) {
		t.Fatalf("expired file was not removed: %v", err)
	}
	for _, id := range []string{boundary, attached} {
		var mime string
		if err := h.db.QueryRow(`SELECT mime FROM photos WHERE id = ?`, id).Scan(&mime); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(h.dir, "photos", id)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDaySummaryRange(t *testing.T) {
	h := newHarness(t, true)
	h.do("PUT", today+"/entry", `{"text":"Hello\n world"}`, 200)
	h.do("PUT", today+"/mood", `{"value":3}`, 200)
	h.do("POST", today+"/moments", `{"text":"First"}`, 201)
	h.do("POST", today+"/moments", `{"text":"Second"}`, 201)
	h.do("POST", prefix+"/days/2026-12-09/moments", `{"text":"Earlier"}`, 201)
	h.do("PUT", prefix+"/days/2026-12-08/mood", `{"value":0}`, 200)
	h.do("PUT", prefix+"/days/2026-12-07/mood", `{"value":2}`, 200)
	out := decode[[]api.JournalDaySummary](t, h.do("GET", prefix+"/days?from=2026-12-08&to="+day, "", 200))
	if len(out) != 3 || out[0].Day != day || !out[0].HasEntry || out[0].Snippet != "Hello world" ||
		out[0].Mood == nil || out[0].Mood.Value != 3 || out[0].MomentCount != 2 ||
		out[1].HasEntry || out[1].Snippet != "Earlier" || out[1].MomentCount != 1 ||
		out[2].Mood == nil || out[2].Mood.Value != 0 || out[2].MomentCount != 0 {
		t.Fatalf("summaries: %+v", out)
	}
}

func TestSearchTracksEditsAndDeletes(t *testing.T) {
	h := newHarness(t, true)
	search := func(q string) []api.JournalSearchHit {
		return decode[[]api.JournalSearchHit](t, h.do("GET", prefix+"/search?q="+url.QueryEscape(q), "", 200))
	}
	h.do("PUT", today+"/entry", `{"text":"A lantern <b>by the river</b>"}`, 200)
	m := decode[api.JournalMoment](t, h.do("POST", today+"/moments", `{"text":"A lantern on the balcony"}`, 201))
	h.do("POST", prefix+"/days/2026-12-10/moments", `{"text":"A lantern"}`, 201)
	out := search("lantern")
	if len(out) != 2 {
		t.Fatalf("wanted one hit per day: %+v", out)
	}
	for _, hit := range out {
		found := false
		for _, part := range hit.Snippet {
			found = found || part.Highlighted && part.Text == "lantern"
		}
		if !found {
			t.Fatalf("missing highlight: %+v", hit)
		}
	}
	if out := search(`"lantern" OR river`); len(out) != 0 {
		t.Fatalf("query was interpreted as an FTS expression: %+v", out)
	}
	h.do("PUT", today+"/entry", `{"text":"A candle"}`, 200)
	h.do("PATCH", momentPath(m.Id), `{"text":"Banana"}`, 200)
	if hits := search("lantern"); len(hits) != 1 || hits[0].Day == day || len(search("banana")) != 1 || len(search("candle")) != 1 {
		t.Fatal("updated text was not indexed")
	}
	h.do("PUT", today+"/entry", `{"text":""}`, 200)
	h.do("DELETE", momentPath(m.Id), `{}`, 204)
	if len(search("banana")) != 0 || len(search("candle")) != 0 {
		t.Fatal("deleted text is still indexed")
	}
}

func TestSearchLiteralPrefixes(t *testing.T) {
	h := newHarness(t, true)
	h.do("PUT", today+"/entry", `{"text":"walking by the river"}`, 200)
	h.do("PUT", prefix+"/days/2026-12-10/entry", `{"text":"The river"}`, 200)
	for query, count := range map[string]int{"riv": 2, "walk": 1, "riv walk": 1} {
		out := decode[[]api.JournalSearchHit](t, h.do("GET", prefix+"/search?q="+url.QueryEscape(query), "", 200))
		if len(out) != count || (count == 1 && out[0].Day != day) {
			t.Errorf("search %q: %+v", query, out)
		}
	}
	for _, query := range []string{`"`, "*", "NEAR(", "-x", "(", "AND", "a:b", "^x", "🌱", " \t\n\u2003"} {
		rec := h.do("GET", prefix+"/search?q="+url.QueryEscape(query), "", 200)
		if out := decode[[]api.JournalSearchHit](t, rec); out == nil || len(out) != 0 {
			t.Errorf("search %q: wanted an empty list, got %s", query, rec.Body)
		}
	}
}

func TestExportZIP(t *testing.T) {
	h := newHarness(t, true)
	h.do("PUT", today+"/entry", `{"text":"A good day."}`, 200)
	h.do("PUT", today+"/mood", `{"value":3,"word":"Calm"}`, 200)
	h.do("PUT", prefix+"/days/2026-12-10/mood", `{"value":0}`, 200)
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	id := h.upload(photo.Bytes(), 201)
	h.upload(photo.Bytes(), 201) // unattached photo should not be exported
	h.do("POST", today+"/moments", fmt.Sprintf(`{"text":"Chai","photo_id":%q}`, id), 201)
	rec := h.do("GET", prefix+"/export.zip", "", 200)
	if rec.Header().Get("Content-Type") != "application/zip" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("wrong export headers: %+v", rec.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(data)
	}
	imageName := "photos/" + id + ".png"
	for _, want := range []string{"A good day.", "Good (3/4)", "Calm", "23:30", "Chai", "(" + imageName + ")"} {
		if !strings.Contains(files[day+".md"], want) {
			t.Errorf("export missing %q: %s", want, files[day+".md"])
		}
	}
	if len(files) != 3 || files[imageName] != photo.String() || !strings.Contains(files["2026-12-10.md"], "Heavy") {
		t.Fatal("wrong files in ZIP")
	}
}

func TestValidation(t *testing.T) {
	h := newHarness(t, true)
	for _, invalid := range []string{"2026-2-01", "2026-02-29", "2026-04-31", "0000-01-01", "2026-12-11T00:00:00"} {
		h.do("GET", prefix+"/days/"+invalid, "", 400)
	}
	h.do("GET", prefix+"/days/2028-02-29", "", 200)
	h.do("GET", prefix+"/days?from=2026-12-11&to=2026-12-10", "", 400)
	h.do("PATCH", prefix+"/moments/0", `{}`, 400)
	h.do("GET", prefix+"/photos/not-an-id", "", 400)
	h.do("PUT", today+"/entry", `{}`, 400)
	h.do("PUT", today+"/entry", `{"text":null}`, 400)
	h.request("PUT", today+"/entry", "", "application/json", strings.NewReader(`{"text":"blocked"}`), 403)
}

func TestEveryRouteRequiresSession(t *testing.T) {
	h := newHarness(t, false)
	for _, route := range [][2]string{
		{"GET", today}, {"PUT", today + "/entry"}, {"PUT", today + "/mood"}, {"DELETE", today + "/mood"},
		{"POST", today + "/moments"}, {"PATCH", momentPath(1)}, {"DELETE", momentPath(1)},
		{"POST", prefix + "/photos"}, {"GET", prefix + "/photos/" + strings.Repeat("a", 32)},
		{"GET", prefix + "/days?from=" + day + "&to=" + day}, {"GET", prefix + "/search?q=chai"},
		{"GET", prefix + "/export.zip"},
	} {
		t.Run(route[0]+" "+route[1], func(t *testing.T) {
			ct := "application/json"
			if route[0] == "POST" && route[1] == prefix+"/photos" {
				ct = "multipart/form-data; boundary=test"
			}
			r := h.request(route[0], route[1], origin, ct, nil, 401)
			if got := decode[api.Error](t, r); got.Error != api.Unauthorized {
				t.Fatalf("wrong auth error: %+v", got)
			}
		})
	}
}

// journalTestPassword is generated per run so no credential-like literal sits in the repo.
var journalTestPassword = func() string { b := make([]byte, 12); _, _ = rand.Read(b); return fmt.Sprintf("test-pw-%x", b) }()
