package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	passCookie = "addaly_pass"
	passTTL    = 7 * 24 * time.Hour
)

// Pass is a signed "this browser already passed the human check" proof. It is kept in an
// HttpOnly cookie, and also handed to the page once so the current connection can use it.
type Pass struct {
	key    []byte
	secure bool

	mu   sync.Mutex
	hits map[string]*passHits
}

type passHits struct {
	n     int
	start time.Time
}

func NewPass(secret []byte, secure bool) *Pass {
	k := sha256.Sum256(append([]byte("addaly-pass:"), secret...))
	return &Pass{key: k[:], secure: secure, hits: map[string]*passHits{}}
}

func (p *Pass) Make() string {
	payload := strconv.FormatInt(time.Now().Add(passTTL).Unix(), 10)
	m := hmac.New(sha256.New, p.key)
	m.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (p *Pass) Valid(v string) bool {
	if p == nil || len(v) > 128 {
		return false
	}
	i := strings.IndexByte(v, '.')
	if i < 0 {
		return false
	}
	exp, err := strconv.ParseInt(v[:i], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	m := hmac.New(sha256.New, p.key)
	m.Write([]byte(v[:i]))
	return hmac.Equal([]byte(v[i+1:]), []byte(base64.RawURLEncoding.EncodeToString(m.Sum(nil))))
}

func (p *Pass) FromRequest(r *http.Request) bool {
	if p == nil {
		return false
	}
	c, err := r.Cookie(passCookie)
	return err == nil && p.Valid(c.Value)
}

func (p *Pass) SetCookie(w http.ResponseWriter, v string) {
	http.SetCookie(w, &http.Cookie{
		Name: passCookie, Value: v, Path: "/", MaxAge: int(passTTL.Seconds()),
		HttpOnly: true, Secure: p.secure, SameSite: http.SameSiteLaxMode,
	})
}

// Allow limits how often one address may ask for a pass: 20 tries a minute.
func (p *Pass) Allow(ip string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if len(p.hits) > 20000 {
		for k, h := range p.hits {
			if now.Sub(h.start) > time.Minute {
				delete(p.hits, k)
			}
		}
	}
	h := p.hits[ip]
	if h == nil || now.Sub(h.start) > time.Minute {
		p.hits[ip] = &passHits{n: 1, start: now}
		return true
	}
	h.n++
	return h.n <= 20
}
