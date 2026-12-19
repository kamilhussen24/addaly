package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cookieName = "addaly_admin"

type Admin struct {
	password       []byte
	secret         []byte
	turnstileReady bool
	hub            *Hub
	stats          *Stats
	settings       *SettingsStore
	sys            *SysInfo
	started        time.Time
	maxConns       int64

	mu       sync.Mutex
	attempts map[string]*attempt
}

type attempt struct {
	n     int
	first time.Time
}

func NewAdmin(password string, secret []byte, hub *Hub, stats *Stats, settings *SettingsStore, sys *SysInfo, maxConns int64) *Admin {
	return &Admin{password: []byte(password), secret: secret, hub: hub, stats: stats, settings: settings, sys: sys, started: time.Now(), maxConns: maxConns, attempts: map[string]*attempt{}}
}

func (a *Admin) Enabled() bool { return len(a.password) > 0 }

func (a *Admin) sign(exp int64) string {
	payload := strconv.FormatInt(exp, 10)
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Admin) validToken(tok string) bool {
	i := strings.IndexByte(tok, '.')
	if i < 0 {
		return false
	}
	exp, err := strconv.ParseInt(tok[:i], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(a.sign(exp)), []byte(tok))
}

func (a *Admin) authed(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	return err == nil && a.validToken(c.Value)
}

// sameOrigin blocks cross site writes. Browsers send Origin on every POST and PUT.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *Admin) tooMany(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	at := a.attempts[ip]
	if at == nil || time.Since(at.first) > 10*time.Minute {
		return false
	}
	return at.n >= 6
}

func (a *Admin) fail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	at := a.attempts[ip]
	if at == nil || time.Since(at.first) > 10*time.Minute {
		at = &attempt{first: time.Now()}
		a.attempts[ip] = at
	}
	at.n++
	if len(a.attempts) > 5000 {
		a.attempts = map[string]*attempt{}
	}
}

func (a *Admin) Register(mux *http.ServeMux) {
	guard := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !a.Enabled() {
				http.NotFound(w, r)
				return
			}
			if r.Method != http.MethodGet && !sameOrigin(r) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if !a.authed(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
				return
			}
			next(w, r)
		}
	}

	mux.HandleFunc("POST /api/admin/login", func(w http.ResponseWriter, r *http.Request) {
		if !a.Enabled() {
			http.NotFound(w, r)
			return
		}
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		ip := clientIP(r)
		if a.tooMany(ip) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Too many attempts. Try again later."})
			return
		}
		var body struct {
			Password string `json:"password"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2048)
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Bad request"})
			return
		}
		h1, h2 := sha256.Sum256([]byte(body.Password)), sha256.Sum256(a.password)
		if subtle.ConstantTimeCompare(h1[:], h2[:]) != 1 {
			a.fail(ip)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Wrong password"})
			return
		}
		exp := time.Now().Add(7 * 24 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.sign(exp.Unix()), Path: "/", Expires: exp, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("POST /api/admin/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/admin/me", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("GET /api/admin/stats", guard(func(w http.ResponseWriter, r *http.Request) {
		s := a.stats.Snapshot()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		writeJSON(w, http.StatusOK, map[string]any{
			"online":   a.hub.Online(),
			"chats":    s.Chats,
			"peak":     s.Peak,
			"blocked":  s.Blocked,
			"reports":  s.Reports,
			"hourly":   s.Hourly,
			"cpu":      a.sys.CPU(),
			"mem":      a.sys.Mem(),
			"appMemMB": float64(ms.Sys) / 1048576,
			"maxConns": a.maxConns,
			"uptime":   int64(time.Since(a.started).Seconds()),
			"version":  version,
		})
	}))

	mux.HandleFunc("GET /api/admin/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.settingsView(a.settings.Get()))
	}))

	mux.HandleFunc("PUT /api/admin/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		var s Settings
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if json.NewDecoder(r.Body).Decode(&s) != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Bad request"})
			return
		}
		out, err := a.settings.Set(s)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not save"})
			return
		}
		writeJSON(w, http.StatusOK, a.settingsView(out))
	}))
}

// settingsView adds whether the Cloudflare keys exist on the server, so the panel can say so.
func (a *Admin) settingsView(s Settings) any {
	return struct {
		Settings
		TurnstileReady bool `json:"turnstileReady"`
	}{s, a.turnstileReady}
}
