package backup

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	maxAttempts   = 3
	uploadTimeout = 10 * time.Minute
	pingTimeout   = 20 * time.Second
)

// sealed is one encrypted object staged on disk, ready to stream.
type sealed struct {
	path   string
	size   int64
	sha256 string // hex, of the encrypted bytes
}

// seal writes src (gzipped first if gz) encrypted with age to recipients
// into a new file in dir.
func seal(dir string, src io.Reader, gz bool, recipients []age.Recipient) (sealed, error) {
	f, err := os.CreateTemp(dir, "obj-")
	if err != nil {
		return sealed{}, err
	}
	out := sealed{path: f.Name()}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(out.path)
		}
	}()
	h := sha256.New()
	cw := &countWriter{w: io.MultiWriter(f, h)}
	aw, err := age.Encrypt(cw, recipients...)
	if err != nil {
		return sealed{}, fmt.Errorf("age: %w", err)
	}
	var w io.Writer = aw
	var zw *gzip.Writer
	if gz {
		zw = gzip.NewWriter(aw)
		w = zw
	}
	if _, err := io.Copy(w, src); err != nil {
		return sealed{}, err
	}
	if zw != nil {
		if err := zw.Close(); err != nil {
			return sealed{}, err
		}
	}
	if err := aw.Close(); err != nil {
		return sealed{}, err
	}
	if err := f.Close(); err != nil {
		return sealed{}, err
	}
	out.size = cw.n
	out.sha256 = hex.EncodeToString(h.Sum(nil))
	ok = true
	return out, nil
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// destination is somewhere objects are PUT to.
type destination interface {
	name() string
	request(ctx context.Context, key string, body io.Reader, obj sealed) (*http.Request, error)
}

// oracleDest is a write-only pre-authenticated request on an Oracle
// Object Storage bucket: a plain PUT to the PAR URL plus the object name.
type oracleDest struct{ base string }

func (oracleDest) name() string { return "oracle" }

func (d oracleDest) request(ctx context.Context, key string, body io.Reader, obj sealed) (*http.Request, error) {
	base := d.base
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, base+uriEncode(key, false), body)
	if err != nil {
		return nil, errors.New("invalid ORACLE_PAR_URL")
	}
	req.ContentLength = obj.size
	req.Header.Set("Content-Type", "application/octet-stream")
	return req, nil
}

// r2Dest is a Cloudflare R2 bucket through its S3 API, SigV4-signed.
type r2Dest struct {
	endpoint, bucket, accessKey, secretKey string
	now                                    func() time.Time
}

func (r2Dest) name() string { return "r2" }

func (d r2Dest) request(ctx context.Context, key string, body io.Reader, obj sealed) (*http.Request, error) {
	u := strings.TrimSuffix(d.endpoint, "/") + "/" + uriEncode(d.bucket, true) + "/" + uriEncode(key, false)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u, body)
	if err != nil {
		return nil, errors.New("invalid R2 endpoint")
	}
	req.ContentLength = obj.size
	req.Header.Set("Content-Type", "application/octet-stream")
	signV4(req, obj.sha256, d.accessKey, d.secretKey, "auto", "s3", d.now())
	return req, nil
}

// permanent marks an error retrying won't fix (e.g. 403: wrong keys).
type permanent struct{ error }

// upload PUTs obj as key, streaming from disk, with up to maxAttempts
// tries and exponential backoff between them.
func (s *Service) upload(ctx context.Context, d destination, key string, obj sealed) error {
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 {
			wait := s.backoff << (attempt - 2)
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s: put %s: %w", d.name(), key, ctx.Err())
			case <-time.After(wait):
			}
		}
		err = s.putOnce(ctx, d, key, obj)
		if err == nil {
			return nil
		}
		var p permanent
		if errors.As(err, &p) || ctx.Err() != nil {
			break
		}
	}
	return fmt.Errorf("%s: put %s: %w", d.name(), key, err)
}

func (s *Service) putOnce(ctx context.Context, d destination, key string, obj sealed) error {
	f, err := os.Open(obj.path)
	if err != nil {
		return permanent{err}
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	req, err := d.request(ctx, key, f, obj)
	if err != nil {
		return permanent{err}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return stripURL(err)
	}
	defer resp.Body.Close()
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	err = fmt.Errorf("status %d: %s", resp.StatusCode, strings.Join(strings.Fields(string(snippet)), " "))
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 408 && resp.StatusCode != 429 {
		return permanent{err}
	}
	return err
}

// stripURL drops the URL (which holds secrets) from an http.Client error.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

// ping GETs the healthcheck URL, or its /fail endpoint.
func (s *Service) ping(ctx context.Context, base string, ok bool) error {
	u := base
	if !ok {
		u = strings.TrimSuffix(base, "/") + "/fail"
	}
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return errors.New("invalid HEALTHCHECK_URL")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", stripURL(err))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
}
