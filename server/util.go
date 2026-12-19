package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ---------- client IP ----------

func isPrivateRemote(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate()
}

// clientIP trusts proxy headers only when the direct peer is local, which is the case
// behind a Cloudflare tunnel or a local Nginx.
func clientIP(r *http.Request) string {
	if isPrivateRemote(r.RemoteAddr) {
		if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
			return v
		}
		if v := r.Header.Get("X-Forwarded-For"); v != "" {
			return strings.TrimSpace(strings.Split(v, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !isPrivateRemote(r.RemoteAddr) {
		return false
	}
	if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return strings.Contains(r.Header.Get("CF-Visitor"), `"https"`)
}

// ---------- hashed keys, kept in memory only ----------

type keyer struct{ salt []byte }

func newKeyer(salt []byte) *keyer { return &keyer{salt: salt} }

func (k *keyer) key(ip string) string {
	h := sha256.New()
	h.Write(k.salt)
	h.Write([]byte(ip))
	return hex.EncodeToString(h.Sum(nil)[:10])
}

// ---------- per IP connection limiter ----------

type ipLimiter struct {
	mu  sync.Mutex
	max int
	n   map[string]int
}

func newIPLimiter(max int) *ipLimiter { return &ipLimiter{max: max, n: map[string]int{}} }

func (l *ipLimiter) Acquire(k string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.n[k] >= l.max {
		return false
	}
	l.n[k]++
	return true
}

func (l *ipLimiter) Release(k string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.n[k] <= 1 {
		delete(l.n, k)
		return
	}
	l.n[k]--
}

// ---------- token bucket ----------

type tokenBucket struct {
	tokens, cap, rate float64
	last              time.Time
}

func newBucket(cap, rate float64) tokenBucket {
	return tokenBucket{tokens: cap, cap: cap, rate: rate, last: time.Now()}
}

func (b *tokenBucket) Allow() bool {
	now := time.Now()
	b.tokens += now.Sub(b.last).Seconds() * b.rate
	if b.tokens > b.cap {
		b.tokens = b.cap
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// ---------- text cleaning ----------

const maxMessageRunes = 1000

func cleanText(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	runes := 0
	nl := 0
	for _, r := range s {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			nl++
			if nl > 2 {
				continue
			}
		} else {
			nl = 0
			if r < 0x20 || r == 0x7f || (r >= 0x200b && r <= 0x200f) || r == 0x2028 || r == 0x2029 || r == 0xfeff {
				continue
			}
		}
		b.WriteRune(r)
		runes++
		if runes >= maxMessageRunes {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// visitorCountry returns the two letter country Cloudflare saw, or "" when it cannot be trusted.
func visitorCountry(r *http.Request) string {
	if !isPrivateRemote(r.RemoteAddr) {
		return ""
	}
	return strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry")))
}
