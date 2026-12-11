package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"

	"github.com/ajay-v11/erid/server/api"
)

// ---- Argon2id ----

type argonParams struct {
	memoryKiB uint32
	time      uint32
	threads   uint8
	saltLen   int
	keyLen    uint32
}

// defaultArgon: m=64 MiB, t=3, p=1.
var defaultArgon = argonParams{memoryKiB: 64 * 1024, time: 3, threads: 1, saltLen: 16, keyLen: 32}

const (
	minPasswordLen = 10
	maxPasswordLen = 256
)

// hasher runs Argon2id with at most two hashes at once: each takes 64 MiB
// and the VM has 1 GB. At most maxHashWaiters requests wait for a slot;
// beyond that, and when a waiting request is cancelled, acquire refuses.
type hasher struct {
	p       argonParams
	sem     chan struct{}
	mu      sync.Mutex
	waiting int
	max     int
}

const (
	hashSlots      = 2
	maxHashWaiters = 8
)

// errHashBusy is returned when the hash queue is full.
var errHashBusy = httpErr(http.StatusTooManyRequests, api.Busy, "busy; try again in a moment")

func newHasher(p argonParams) *hasher {
	return &hasher{p: p, sem: make(chan struct{}, hashSlots), max: maxHashWaiters}
}

// acquire waits for a hash slot. It fails at once with errHashBusy when
// the queue is full, and with ctx's error if ctx ends while waiting. Call
// release when done hashing.
func (h *hasher) acquire(ctx context.Context) (release func(), err error) {
	select {
	case h.sem <- struct{}{}: // a free slot: no queueing
		return h.release, nil
	default:
	}
	h.mu.Lock()
	if h.waiting >= h.max {
		h.mu.Unlock()
		return nil, errHashBusy
	}
	h.waiting++
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.waiting--
		h.mu.Unlock()
	}()
	select {
	case h.sem <- struct{}{}:
		return h.release, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (h *hasher) release() { <-h.sem }

// hash takes a slot and returns a PHC string.
func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return h.hashHeld(password), nil
}

// hashHeld returns a PHC string, $argon2id$v=19$m=65536,t=3,p=1$salt$key.
// The caller holds a slot.
func (h *hasher) hashHeld(password string) string {
	salt := randomBytes(h.p.saltLen)
	key := argon2.IDKey([]byte(password), salt, h.p.time, h.p.memoryKiB, h.p.threads, h.p.keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.p.memoryKiB, h.p.time, h.p.threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// verify takes a slot and checks password against a PHC string.
func (h *hasher) verify(ctx context.Context, password, encoded string) (bool, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return h.verifyHeld(password, encoded)
}

// verifyHeld checks password against a PHC string in constant time, using
// the parameters stored in the string. The caller holds a slot.
func (h *hasher) verifyHeld(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("argon2: bad hash format")
	}
	var v int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false, errors.New("argon2: bad version")
	}
	var p argonParams
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memoryKiB, &p.time, &p.threads); err != nil {
		return false, errors.New("argon2: bad params")
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("argon2: bad salt")
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("argon2: bad key")
	}
	got := argon2.IDKey([]byte(password), salt, p.time, p.memoryKiB, p.threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// ---- TOTP ----

const totpPeriod = 30

var totpOpts = totp.ValidateOpts{Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

// newTOTPKey makes a fresh 160-bit secret for the authenticator app.
func newTOTPKey() (*otp.Key, error) {
	return totp.Generate(totp.GenerateOpts{
		Issuer:      "Erid",
		AccountName: "owner",
		Period:      totpPeriod,
		SecretSize:  20,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
}

// totpStep checks code against secret at now, allowing one step either
// side. It returns the matched time step, or 0 when nothing matches. The
// caller must refuse steps at or below the last accepted one.
func totpStep(secret, code string, now time.Time) int64 {
	if len(code) != 6 {
		return 0
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return 0
		}
	}
	var matched int64
	for _, d := range []int64{-1, 0, 1} { // check all three, no early exit
		t := now.Add(time.Duration(d*totpPeriod) * time.Second)
		want, err := totp.GenerateCodeCustom(secret, t, totpOpts)
		if err != nil {
			return 0
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			matched = t.Unix() / totpPeriod
		}
	}
	return matched
}
