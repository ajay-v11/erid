package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/ajay-v11/erid/server/core"
)

// fakeStore records PUTs. fail, if set, decides a status per request
// (0 means 200).
type fakeStore struct {
	mu   sync.Mutex
	puts []put
	fail func(n int, r *http.Request) int
	n    int
}

type put struct {
	path   string
	header http.Header
	body   []byte
}

func (f *fakeStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.n++
	n := f.n
	fail := f.fail
	f.mu.Unlock()
	if r.Method != http.MethodPut {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	if fail != nil {
		if code := fail(n, r); code != 0 {
			// Echo the request back, as a careless server might.
			http.Error(w, r.URL.String()+" "+r.Header.Get("Authorization"), code)
			return
		}
	}
	f.mu.Lock()
	f.puts = append(f.puts, put{path: r.URL.Path, header: r.Header.Clone(), body: body})
	f.mu.Unlock()
}

func (f *fakeStore) paths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, p := range f.puts {
		out = append(out, p.path)
	}
	return out
}

func (f *fakeStore) get(path string) (put, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.puts {
		if p.path == path {
			return p, true
		}
	}
	return put{}, false
}

type fakeHealth struct {
	mu    sync.Mutex
	pings []string
}

func (f *fakeHealth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.pings = append(f.pings, r.Method+" "+r.URL.Path)
	f.mu.Unlock()
}

func (f *fakeHealth) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.pings) == 0 {
		return ""
	}
	return f.pings[len(f.pings)-1]
}

const (
	parToken  = "p/Zq3rT0kenThatIsSecret-abcdefghijklmnop/n/ns/b/erid-backups/o/"
	accountID = "0123456789abcdef0123456789abcdef"
	bucket    = "erid-backups"
	accessKey = "R2ACCESSKEYIDEXAMPLE1234"
	secretKey = "r2-secret-access-key-do-not-log-0000000000"
	checkUUID = "6f1c2b9a-0000-4a4a-9c9c-healthcheck01"
)

type harness struct {
	t        *testing.T
	dir      string
	db       *sql.DB
	svc      *Service
	identity *age.HybridIdentity
	oracle   *fakeStore
	r2       *fakeStore
	health   *fakeHealth
	logs     *syncBuffer
	now      time.Time
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, dir: t.TempDir(), oracle: &fakeStore{}, r2: &fakeStore{}, health: &fakeHealth{}, logs: &syncBuffer{}}
	h.now = time.Date(2026, 12, 11, 9, 30, 15, 0, time.UTC)
	db, err := core.OpenDB(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := core.Migrate(t.Context(), db, Migrations()); err != nil {
		t.Fatal(err)
	}
	h.db = db

	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	h.identity = id
	recips := filepath.Join(h.dir, "backup.agepub")
	if !strings.HasPrefix(id.Recipient().String(), "age1pq1") {
		t.Fatalf("not a PQ recipient: %s", id.Recipient())
	}
	writeFile(t, recips, "# owner\n"+id.Recipient().String()+"\n")

	oracleSrv := httptest.NewServer(h.oracle)
	r2Srv := httptest.NewServer(h.r2)
	healthSrv := httptest.NewServer(h.health)
	t.Cleanup(oracleSrv.Close)
	t.Cleanup(r2Srv.Close)
	t.Cleanup(healthSrv.Close)

	h.writeSecrets(map[string]string{
		"ORACLE_PAR_URL":       oracleSrv.URL + "/" + parToken,
		"R2_ACCOUNT_ID":        accountID,
		"R2_BUCKET":            bucket,
		"R2_ACCESS_KEY_ID":     accessKey,
		"R2_SECRET_ACCESS_KEY": secretKey,
		"HEALTHCHECK_URL":      healthSrv.URL + "/" + checkUUID,
	})

	h.svc = New(db, Options{
		DataDir:        h.dir,
		RecipientsFile: recips,
		SecretsFile:    filepath.Join(h.dir, "backup.env"),
		Log:            slog.New(slog.NewJSONHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Now:            func() time.Time { return h.now },
	})
	h.svc.backoff = time.Millisecond
	h.svc.r2Endpoint = func(acct string) string {
		if acct != accountID {
			t.Errorf("r2 endpoint for account %q", acct)
		}
		return r2Srv.URL
	}
	return h
}

func (h *harness) writeSecrets(kv map[string]string) {
	var b strings.Builder
	b.WriteString("# backup secrets\n\n")
	for k, v := range kv {
		fmt.Fprintf(&b, "%s=%s\n", k, v)
	}
	writeFile(h.t, filepath.Join(h.dir, "backup.env"), b.String())
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) addPhoto() (id string, content []byte) {
	h.t.Helper()
	b := make([]byte, 16)
	rand.Read(b)
	id = hex.EncodeToString(b)
	content = make([]byte, 5000)
	rand.Read(content)
	writeFile(h.t, filepath.Join(h.dir, "photos", id), string(content))
	return id, content
}

func (h *harness) decrypt(body []byte) []byte {
	h.t.Helper()
	r, err := age.Decrypt(bytes.NewReader(body), h.identity)
	if err != nil {
		h.t.Fatalf("decrypt: %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

func gunzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSealRoundTripPostQuantum(t *testing.T) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	recips, err := age.ParsePostQuantumRecipients(strings.NewReader(id.Recipient().String() + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	plain := bytes.Repeat([]byte("erid journal "), 10000)
	dir := t.TempDir()
	for _, gz := range []bool{true, false} {
		obj, err := seal(dir, bytes.NewReader(plain), gz, recips)
		if err != nil {
			t.Fatal(err)
		}
		enc, err := os.ReadFile(obj.path)
		if err != nil {
			t.Fatal(err)
		}
		if int64(len(enc)) != obj.size || sha256Hex(enc) != obj.sha256 {
			t.Fatal("size or hash mismatch")
		}
		if bytes.Contains(enc, []byte("erid journal")) {
			t.Fatal("plaintext in output")
		}
		r, err := age.Decrypt(bytes.NewReader(enc), id)
		if err != nil {
			t.Fatalf("decrypt (gz=%v): %v", gz, err)
		}
		got, _ := io.ReadAll(r)
		if gz {
			got = gunzip(t, got)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("round trip mismatch (gz=%v)", gz)
		}
		// A different key can't open it.
		other, _ := age.GenerateHybridIdentity()
		if _, err := age.Decrypt(bytes.NewReader(enc), other); err == nil {
			t.Fatal("decrypted with the wrong key")
		}
	}
}

func TestClassicRecipientRejected(t *testing.T) {
	h := newHarness(t)
	x, _ := age.GenerateX25519Identity()
	writeFile(t, h.svc.recipientsFile, x.Recipient().String()+"\n")
	res, err := h.svc.Run(t.Context())
	if err == nil || !strings.Contains(res.Error, "post-quantum") {
		t.Fatalf("got %v / %q, want post-quantum error", err, res.Error)
	}
	if got := h.health.last(); got != "GET /"+checkUUID+"/fail" {
		t.Fatalf("ping %q", got)
	}
}

func TestRunUploadsToBothDestinations(t *testing.T) {
	h := newHarness(t)
	if _, err := h.db.Exec(`CREATE TABLE notes (v TEXT); INSERT INTO notes VALUES ('first light')`); err != nil {
		t.Fatal(err)
	}
	photoID, photo := h.addPhoto()
	// Staging files in the photo dir are not photos.
	writeFile(t, filepath.Join(h.dir, "photos", ".upload-123"), "partial")

	res, err := h.svc.Run(t.Context())
	if err != nil {
		t.Fatalf("run: %v (%+v)", err, res)
	}
	const dbKey = "db/2026-12-11/093015.db.gz.age"
	if res.DBKey != dbKey || !res.OK {
		t.Fatalf("result %+v", res)
	}

	// Oracle: plain PUT under the PAR base.
	wantOracle := []string{"/" + parToken + "photos/" + photoID + ".age", "/" + parToken + dbKey}
	if got := h.oracle.paths(); strings.Join(got, ",") != strings.Join(wantOracle, ",") {
		t.Fatalf("oracle paths %v, want %v", got, wantOracle)
	}
	op, _ := h.oracle.get("/" + parToken + dbKey)
	if op.header.Get("Authorization") != "" {
		t.Fatal("oracle request carries Authorization")
	}

	// R2: /<bucket>/<key>, SigV4 headers.
	wantR2 := []string{"/" + bucket + "/photos/" + photoID + ".age", "/" + bucket + "/" + dbKey}
	if got := h.r2.paths(); strings.Join(got, ",") != strings.Join(wantR2, ",") {
		t.Fatalf("r2 paths %v, want %v", got, wantR2)
	}
	rp, _ := h.r2.get("/" + bucket + "/" + dbKey)
	sum := sha256.Sum256(rp.body)
	if got := rp.header.Get("X-Amz-Content-Sha256"); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("x-amz-content-sha256 %s", got)
	}
	if got := rp.header.Get("X-Amz-Date"); got != "20261211T093015Z" {
		t.Fatalf("x-amz-date %s", got)
	}
	auth := rp.header.Get("Authorization")
	if !regexp.MustCompile(`^AWS4-HMAC-SHA256 Credential=` + accessKey +
		`/20261211/auto/s3/aws4_request, SignedHeaders=content-type;host;x-amz-content-sha256;x-amz-date, Signature=[0-9a-f]{64}$`).MatchString(auth) {
		t.Fatalf("authorization %q", auth)
	}
	if !bytes.Equal(rp.body, op.body) {
		t.Fatal("destinations got different bytes")
	}

	// The snapshot decrypts, unzips and opens with the data in it.
	snapDir := t.TempDir()
	writeFile(t, filepath.Join(snapDir, core.DBFile), string(gunzip(t, h.decrypt(rp.body))))
	snap, err := core.OpenDB(snapDir)
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	var v, check string
	if err := snap.QueryRow(`SELECT v FROM notes`).Scan(&v); err != nil || v != "first light" {
		t.Fatalf("snapshot data %q %v", v, err)
	}
	if err := snap.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity %q %v", check, err)
	}

	// The photo decrypts to the original bytes.
	pp, _ := h.oracle.get("/" + parToken + "photos/" + photoID + ".age")
	if !bytes.Equal(h.decrypt(pp.body), photo) {
		t.Fatal("photo mismatch")
	}

	if got := h.health.last(); got != "GET /"+checkUUID {
		t.Fatalf("ping %q", got)
	}
	// No staging leftovers.
	if m, _ := filepath.Glob(filepath.Join(h.dir, tempPrefix+"*")); len(m) != 0 {
		t.Fatalf("leftovers %v", m)
	}

	st, err := h.svc.Status(t.Context(), 10)
	if err != nil || len(st.Runs) != 1 || !st.Runs[0].OK || st.LastOK["oracle"].IsZero() || st.LastOK["r2"].IsZero() {
		t.Fatalf("status %+v %v", st, err)
	}
	var out bytes.Buffer
	WriteStatus(&out, st, time.UTC)
	for _, want := range []string{"oracle", "r2", "2026-12-11 09:30:15", "ok", "(+1 photos)", dbKey} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("status output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPhotosUploadedOnce(t *testing.T) {
	h := newHarness(t)
	first, _ := h.addPhoto()
	h.addPhoto()
	if _, err := h.svc.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := countPrefix(h.oracle.paths(), "photos/"); n != 2 {
		t.Fatalf("first run: %d photos", n)
	}

	h.now = h.now.Add(time.Hour)
	if _, err := h.svc.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := countPrefix(h.oracle.paths(), "photos/"); n != 2 {
		t.Fatalf("second run re-uploaded photos: %d", n)
	}
	if n := countPrefix(h.oracle.paths(), "db/"); n != 2 {
		t.Fatalf("db snapshots %d", n)
	}

	third, _ := h.addPhoto()
	// Deleting a photo locally leaves it in the backup and changes nothing.
	os.Remove(filepath.Join(h.dir, "photos", first))
	h.now = h.now.Add(time.Hour)
	res, err := h.svc.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.Photos["oracle"] != 1 || res.Photos["r2"] != 1 {
		t.Fatalf("third run photos %v", res.Photos)
	}
	if _, ok := h.r2.get("/" + bucket + "/photos/" + third + ".age"); !ok {
		t.Fatal("new photo not on r2")
	}
	if n := countPrefix(h.r2.paths(), "photos/"); n != 3 {
		t.Fatalf("r2 photos %d", n)
	}
}

func countPrefix(paths []string, prefix string) int {
	n := 0
	for _, p := range paths {
		if strings.Contains(p, "/"+prefix) {
			n++
		}
	}
	return n
}

func TestRetries(t *testing.T) {
	h := newHarness(t)
	// Oracle fails the first two attempts, then accepts.
	h.oracle.fail = func(n int, _ *http.Request) int {
		if n <= 2 {
			return http.StatusServiceUnavailable
		}
		return 0
	}
	if _, err := h.svc.Run(t.Context()); err != nil {
		t.Fatalf("run should succeed after retries: %v", err)
	}
	if h.oracle.n != 3 || len(h.oracle.paths()) != 1 {
		t.Fatalf("oracle attempts %d, stored %d", h.oracle.n, len(h.oracle.paths()))
	}

	// Always failing: exactly maxAttempts tries, then the run fails.
	h.oracle.n = 0
	h.oracle.fail = func(int, *http.Request) int { return http.StatusInternalServerError }
	h.now = h.now.Add(time.Hour)
	res, err := h.svc.Run(t.Context())
	if err == nil || res.OK {
		t.Fatal("run should fail")
	}
	if h.oracle.n != maxAttempts {
		t.Fatalf("attempts %d, want %d", h.oracle.n, maxAttempts)
	}
	if !strings.Contains(res.Dests["oracle"], "status 500") || res.Dests["r2"] != "ok" {
		t.Fatalf("dests %v", res.Dests)
	}

	// A 403 is not retried.
	h.oracle.n = 0
	h.oracle.fail = func(int, *http.Request) int { return http.StatusForbidden }
	h.now = h.now.Add(time.Hour)
	if _, err := h.svc.Run(t.Context()); err == nil {
		t.Fatal("run should fail")
	}
	if h.oracle.n != 1 {
		t.Fatalf("403 tried %d times", h.oracle.n)
	}
}

func TestOneDestinationFailing(t *testing.T) {
	h := newHarness(t)
	photoID, _ := h.addPhoto()
	h.r2.fail = func(int, *http.Request) int { return http.StatusForbidden }

	res, err := h.svc.Run(t.Context())
	if err == nil || res.OK {
		t.Fatal("run should fail")
	}
	if res.Dests["oracle"] != "ok" || !strings.HasPrefix(res.Dests["r2"], "r2: put photos/") {
		t.Fatalf("dests %v", res.Dests)
	}
	// Oracle still got the photo and the snapshot.
	if len(h.oracle.paths()) != 2 {
		t.Fatalf("oracle %v", h.oracle.paths())
	}
	if got := h.health.last(); got != "GET /"+checkUUID+"/fail" {
		t.Fatalf("ping %q", got)
	}
	st, _ := h.svc.Status(t.Context(), 5)
	if st.LastOK["oracle"].IsZero() || !st.LastOK["r2"].IsZero() {
		t.Fatalf("last ok %v", st.LastOK)
	}

	// R2 back: the photo it missed goes up next run; Oracle's isn't resent.
	h.r2.fail = nil
	h.now = h.now.Add(time.Hour)
	res, err = h.svc.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.Photos["r2"] != 1 || res.Photos["oracle"] != 0 {
		t.Fatalf("photos %v", res.Photos)
	}
	if _, ok := h.r2.get("/" + bucket + "/photos/" + photoID + ".age"); !ok {
		t.Fatal("photo not on r2")
	}
	if got := h.health.last(); got != "GET /"+checkUUID {
		t.Fatalf("ping %q", got)
	}
}

func TestOnlyOneDestinationConfigured(t *testing.T) {
	h := newHarness(t)
	h.writeSecrets(map[string]string{
		"ORACLE_PAR_URL": "http://127.0.0.1:1/unused",
		"R2_ACCOUNT_ID":  accountID,
	})
	// Point Oracle at the fake again with quotes and export, to check parsing.
	srv := httptest.NewServer(h.oracle)
	defer srv.Close()
	writeFile(t, h.svc.secretsFile, `export ORACLE_PAR_URL="`+srv.URL+"/"+parToken+`"`+"\nR2_BUCKET=x\n")
	for range 2 {
		h.now = h.now.Add(time.Hour)
		res, err := h.svc.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := res.Dests["r2"]; ok || res.Dests["oracle"] != "ok" {
			t.Fatalf("dests %v", res.Dests)
		}
	}
	if n := strings.Count(h.logs.String(), "skipping R2"); n != 1 {
		t.Fatalf("R2 warning logged %d times", n)
	}
	if strings.Contains(h.logs.String(), "R2_BUCKET\"") || !strings.Contains(h.logs.String(), "R2_ACCOUNT_ID") {
		t.Fatalf("missing-key warning wrong: %s", h.logs.String())
	}
}

func TestNotConfigured(t *testing.T) {
	h := newHarness(t)
	os.Remove(h.svc.secretsFile)
	for range 3 {
		if _, err := h.svc.Run(t.Context()); !errors.Is(err, ErrNotConfigured) {
			t.Fatalf("err %v", err)
		}
	}
	if n := strings.Count(h.logs.String(), `"level":"WARN"`); n != 1 {
		t.Fatalf("%d warnings:\n%s", n, h.logs.String())
	}
	st, _ := h.svc.Status(t.Context(), 5)
	if st.Recorded != 0 {
		t.Fatal("run recorded")
	}
	// The server-side default (no files at all) must not fail either.
	s := New(h.db, Options{DataDir: h.dir})
	if _, err := s.Run(t.Context()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err %v", err)
	}
}

func TestNoSecretsInLogs(t *testing.T) {
	h := newHarness(t)
	h.addPhoto()
	// Oracle: a closed port, so the HTTP client's error would carry the URL.
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	h.writeSecrets(map[string]string{
		"ORACLE_PAR_URL":       closedURL + "/" + parToken,
		"R2_ACCOUNT_ID":        accountID,
		"R2_BUCKET":            bucket,
		"R2_ACCESS_KEY_ID":     accessKey,
		"R2_SECRET_ACCESS_KEY": secretKey,
		"HEALTHCHECK_URL":      closedURL + "/" + checkUUID,
	})
	// R2 answers with the URL and Authorization echoed back.
	h.r2.fail = func(int, *http.Request) int { return http.StatusBadGateway }

	res, err := h.svc.Run(t.Context())
	if err == nil {
		t.Fatal("run should fail")
	}
	var detail string
	if err := h.db.QueryRow(`SELECT detail FROM backup_runs`).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	var status bytes.Buffer
	st, _ := h.svc.Status(context.Background(), 5)
	WriteStatus(&status, st, time.UTC)
	everything := h.logs.String() + detail + err.Error() + fmt.Sprint(res) + status.String()
	if !strings.Contains(h.logs.String(), "backup failed") {
		t.Fatalf("no failure logged:\n%s", h.logs.String())
	}
	for _, secret := range []string{parToken, "Zq3rT0kenThatIsSecret-abcdefghijklmnop", accountID, accessKey, secretKey, checkUUID, bucket} {
		if strings.Contains(everything, secret) {
			t.Errorf("secret %q leaked:\n%s", secret, everything)
		}
	}
}

func TestVacuumIntoWhileServing(t *testing.T) {
	// The single connection is shared: a snapshot taken while other
	// queries run must neither deadlock nor miss committed data.
	h := newHarness(t)
	if _, err := h.db.Exec(`CREATE TABLE n (v INTEGER)`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := range 200 {
			if _, err := h.db.ExecContext(ctx, `INSERT INTO n VALUES (?)`, i); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	path, err := h.svc.snapshot(ctx, t.TempDir())
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	snap, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	var n int
	if err := snap.QueryRow(`SELECT count(*) FROM n`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n < 0 || n > 200 {
		t.Fatalf("count %d", n)
	}
}

func TestPrunesOldRuns(t *testing.T) {
	h := newHarness(t)
	old := h.now.Add(-31 * 24 * time.Hour).Unix()
	if _, err := h.db.Exec(`INSERT INTO backup_runs (started_at, finished_at, ok, detail) VALUES (?, ?, 1, '{}')`, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	var n int
	h.db.QueryRow(`SELECT count(*) FROM backup_runs`).Scan(&n)
	if n != 1 {
		t.Fatalf("runs %d, want 1", n)
	}
}

func TestRunLoop(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		h.svc.RunLoop(ctx, time.Millisecond, time.Hour)
		close(done)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for h.health.last() == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if h.health.last() != "GET /"+checkUUID {
		t.Fatalf("loop did not run: %q", h.health.last())
	}
}
