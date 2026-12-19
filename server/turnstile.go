package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// turnstileAction is the action name the page sets when it renders the widget.
const turnstileAction = "chat"

const siteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

type Turnstile struct {
	SiteKey   string
	secret    string
	hostnames map[string]bool // hostnames a token may come from
	endpoint  string
	client    *http.Client
}

// NewTurnstile builds the checker. hostnames is the list of site hostnames a
// valid token may come from, for example example.com.
func NewTurnstile(siteKey, secret string, hostnames ...string) *Turnstile {
	t := &Turnstile{SiteKey: siteKey, secret: secret, hostnames: map[string]bool{}, endpoint: siteverifyURL, client: &http.Client{Timeout: 6 * time.Second}}
	for _, h := range hostnames {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			t.hostnames[h] = true
		}
	}
	return t
}

func (t *Turnstile) Enabled() bool { return t != nil && t.secret != "" && t.SiteKey != "" }

// Verify checks a token with Cloudflare. It requires success, the expected
// action and a hostname from the allow list. The visitor IP is not sent.
func (t *Turnstile) Verify(ctx context.Context, token string) bool {
	if !t.Enabled() {
		return true
	}
	if token == "" || len(token) > 2048 {
		return false
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var out struct {
		Success  bool   `json:"success"`
		Action   string `json:"action"`
		Hostname string `json:"hostname"`
	}
	if json.NewDecoder(resp.Body).Decode(&out) != nil || !out.Success {
		return false
	}
	if out.Action != turnstileAction {
		return false
	}
	if len(t.hostnames) > 0 && !t.hostnames[strings.ToLower(out.Hostname)] {
		return false
	}
	return true
}
