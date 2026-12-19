package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

var version = "dev"

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(env(key, "")); err == nil && v > 0 {
		return v
	}
	return def
}

func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com; " +
		"connect-src 'self' wss: https://challenges.cloudflare.com; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self'; " +
		"base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		next.ServeHTTP(w, r)
	})
}

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	host := env("HOST", "127.0.0.1")
	port := env("PORT", "8731")
	dataDir := env("DATA_DIR", "./data")
	tzName := env("TIMEZONE", "Asia/Dhaka")
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
	}

	secret := []byte(env("SESSION_SECRET", ""))
	if len(secret) < 16 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	keys := newKeyer(salt)

	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		log.Fatalf("cannot create data dir: %v", err)
	}

	settings := NewSettingsStore(dataDir)
	stats := NewStats(dataDir, loc)
	siteURL := env("SITE_URL", "http://localhost:8731")
	tsHosts := []string{}
	if u, err := url.Parse(siteURL); err == nil && u.Hostname() != "" {
		tsHosts = append(tsHosts, u.Hostname())
	}
	tsHosts = append(tsHosts, strings.Split(env("TURNSTILE_HOSTNAMES", ""), ",")...)
	ts := NewTurnstile(env("TURNSTILE_SITE_KEY", ""), env("TURNSTILE_SECRET", ""), tsHosts...)
	maxOnline := int64(envInt("MAX_ONLINE", 40000))

	var origins []string
	for _, o := range strings.Split(env("ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	if u := env("TURNSTILE_VERIFY_URL", ""); u != "" { // only for tests with a fake checker
		ts.endpoint = u
	}
	pass := NewPass(secret, strings.HasPrefix(siteURL, "https://"))
	hub := NewHub(settings, stats, ts, keys, maxOnline, envInt("MAX_CONN_PER_IP", 6), origins)

	sys := &SysInfo{}
	stop := make(chan struct{})
	hub.pass = pass
	go sys.Run(stop)

	static, err := NewStatic(siteURL)
	if err != nil {
		log.Fatalf("static files: %v", err)
	}

	admin := NewAdmin(env("ADMIN_PASSWORD", ""), secret, hub, stats, settings, sys, maxOnline)

	admin.turnstileReady = ts.Enabled()
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "ok %s", version)
	})
	mux.HandleFunc("GET /api/online", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3")
		fmt.Fprintf(w, `{"n":%d}`, hub.Online())
	})
	mux.HandleFunc("POST /api/verify", func(w http.ResponseWriter, r *http.Request) {
		if !hub.checkOn() || !sameOrigin(r) {
			http.NotFound(w, r)
			return
		}
		if !pass.Allow(clientIP(r)) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Too many tries"})
			return
		}
		var body struct {
			Tok string `json:"tok"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if json.NewDecoder(r.Body).Decode(&body) != nil || !ts.Verify(r.Context(), body.Tok) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Check failed"})
			return
		}
		v := pass.Make()
		pass.SetCookie(w, v)
		writeJSON(w, http.StatusOK, map[string]string{"pass": v})
	})
	mux.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"passed": pass.FromRequest(r), "contactEmail": env("CONTACT_EMAIL", ""), "turnstileSiteKey": func() string {
			if hub.checkOn() {
				return ts.SiteKey
			}
			return ""
		}()})
	})
	admin.Register(mux)
	mux.Handle("/", static)

	srv := &http.Server{
		Addr:              net.JoinHostPort(host, port),
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)

	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-done
		log.Println("shutting down")
		cancel()
		close(stop)
		_ = stats.Save()
		sctx, c2 := context.WithTimeout(context.Background(), 5*time.Second)
		defer c2()
		_ = srv.Shutdown(sctx)
	}()

	log.Printf("addaly %s listening on %s, admin=%v, turnstile=%v", version, srv.Addr, admin.Enabled(), ts.Enabled())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
