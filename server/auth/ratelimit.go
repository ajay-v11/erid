package auth

import (
	"net"
	"sync"
	"time"
)

// Pairing requests per client: a burst of 5, refilling 5 per 10 minutes.
const (
	pairBurst  = 5
	pairRefill = 10 * time.Minute // time to refill the whole burst
	logEvery   = time.Minute      // refusals are logged at most this often per client
)

// ipKey is the rate-limit identity of a client address: the IPv4 address,
// or the /64 of an IPv6 one (a single home or phone usually holds a /64).
func ipKey(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ip
	}
	if v4 := p.To4(); v4 != nil {
		return v4.String()
	}
	return p.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

// ipLimiter is an in-memory token bucket per client key, plus a throttle
// for logging refusals. State is lost on restart, which is fine: it only
// has to slow strangers down between restarts.
type ipLimiter struct {
	mu        sync.Mutex
	burst     float64
	perToken  time.Duration
	m         map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	tokens float64
	at     time.Time // when tokens was last brought up to date
	logged time.Time // last refusal written to auth_attempts
}

func newIPLimiter(burst int, refill time.Duration) *ipLimiter {
	return &ipLimiter{burst: float64(burst), perToken: refill / time.Duration(burst), m: map[string]*bucket{}}
}

// allow takes one token for key. When the bucket is empty it returns false
// and how long until the next token.
func (l *ipLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	b := l.m[key]
	if b == nil {
		b = &bucket{tokens: l.burst, at: now}
		l.m[key] = b
	}
	if el := now.Sub(b.at); el > 0 {
		b.tokens = min(l.burst, b.tokens+float64(el)/float64(l.perToken))
	}
	b.at = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) * float64(l.perToken))
	return false, wait.Round(time.Second) + time.Second
}

// shouldLog reports whether a refusal for key should be written to the
// log now, at most once per logEvery.
func (l *ipLimiter) shouldLog(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.m[key]
	if b == nil {
		b = &bucket{tokens: l.burst, at: now}
		l.m[key] = b
	}
	if !b.logged.IsZero() && now.Sub(b.logged) < logEvery {
		return false
	}
	b.logged = now
	return true
}

// sweep drops buckets that have refilled completely and have nothing left
// to throttle, so the map doesn't grow with every address ever seen.
func (l *ipLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	full := l.perToken * time.Duration(l.burst)
	for k, b := range l.m {
		if now.Sub(b.at) >= full && now.Sub(b.logged) >= logEvery {
			delete(l.m, k)
		}
	}
}
