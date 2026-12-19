package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFilter(t *testing.T) {
	f := NewFilter(Settings{
		Words:     []string{"scam", "casino"},
		Links:     []string{"t.me", "*.xyz"},
		MaskWords: true,
	})
	cases := []struct {
		in   string
		want Action
		text string
	}{
		{"hello there", Allow, "hello there"},
		{"this is a scam ok", Mask, "this is a **** ok"},
		{"SCAM!", Mask, "****!"},
		{"scammer", Allow, "scammer"}, // whole word only
		{"join t.me/abc now", Block, ""},
		{"visit https://t.me/x", Block, ""},
		{"go to www.sub.t.me", Block, ""},
		{"free.xyz is cool", Block, ""},
		{"see google.com", Allow, "see google.com"},
		{"hello.how are you", Allow, "hello.how are you"},
		{"ok i.e. this", Allow, "ok i.e. this"},
		{"আমি casino খেলি", Mask, "আমি ****** খেলি"},
	}
	for _, c := range cases {
		r := f.Check(c.in)
		if r.Action != c.want {
			t.Errorf("%q: action %v want %v", c.in, r.Action, c.want)
			continue
		}
		if c.want != Block && r.Text != c.text {
			t.Errorf("%q: text %q want %q", c.in, r.Text, c.text)
		}
	}
	all := NewFilter(Settings{BlockAllLinks: true})
	if all.Check("see google.com").Action != Block {
		t.Error("block all links failed")
	}
	if all.Check("plain text").Action != Allow {
		t.Error("plain text blocked")
	}
	noMask := NewFilter(Settings{Words: []string{"scam"}, MaskWords: false})
	if noMask.Check("a scam").Action != Block {
		t.Error("word block failed")
	}
}

func TestCleanText(t *testing.T) {
	if cleanText("  hi\r\n\n\n\nthere\x00 ") != "hi\n\nthere" {
		t.Errorf("got %q", cleanText("  hi\r\n\n\n\nthere\x00 "))
	}
	long := make([]rune, 3000)
	for i := range long {
		long[i] = 'a'
	}
	if n := len([]rune(cleanText(string(long)))); n != maxMessageRunes {
		t.Errorf("len %d", n)
	}
}

func TestPhonesAndEmails(t *testing.T) {
	f := NewFilter(Settings{BlockPhones: true, BlockEmails: true})
	block := []string{
		"call me 01712345678",
		"01712-345-678",
		"+880 1712 345678",
		"0 1 7 1 2 3 4 5 6 7 8",
		"০১৭১২৩৪৫৬৭৮",
		"my number is 017.1234.5678 ok",
		"mail me at john.doe@gmail.com",
		"john @ gmail . com",
		"john(at)gmail(dot)com",
		"x[at]yahoo.com",
	}
	for _, m := range block {
		if f.Check(m).Action != Block {
			t.Errorf("should block: %q", m)
		}
	}
	allow := []string{
		"hello how are you",
		"i am 25 years old",
		"2024",
		"I have 3 cats and 12 fish",
		"it costs 1500 taka",
		"meet at 5 pm",
		"call me maybe",
		"12345678",
	}
	for _, m := range allow {
		if f.Check(m).Action != Allow {
			t.Errorf("should allow: %q", m)
		}
	}
	off := NewFilter(Settings{})
	if off.Check("01712345678 a@b.com").Action != Allow {
		t.Error("switches off should allow")
	}
	if d := defaultSettings(); !d.BlockPhones || !d.BlockEmails {
		t.Error("defaults should be on")
	}
}

func TestOldSettingsFileGetsNewDefaults(t *testing.T) {
	dir := t.TempDir()
	old := `{"words":["x"],"links":["t.me"],"blockAllLinks":false,"maskWords":true,"autoBan":true,"region":"all"}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	st := NewSettingsStore(dir)
	if g := st.Get(); !g.BlockPhones || !g.BlockEmails {
		t.Errorf("old file should default to on: %+v", g)
	}
	if st.Filter().Check("call 01712345678").Action != Block {
		t.Error("phone should be blocked")
	}
}

func TestSEOPages(t *testing.T) {
	s, err := NewStatic("https://chat.example.com/")
	if err != nil {
		t.Skip("no embedded web build")
	}
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec.Code, rec.Body.String()
	}
	code, body := get("/")
	if code != 200 || !strings.Contains(body, `rel="canonical" href="https://chat.example.com/"`) || !strings.Contains(body, "og:image") || !strings.Contains(body, "application/ld+json") {
		t.Errorf("home seo missing: %d", code)
	}
	if code, body = get("/chat"); code != 200 || !strings.Contains(body, "noindex") {
		t.Error("chat should be noindex")
	}
	if code, body = get("/admin/blocklist"); code != 200 || !strings.Contains(body, "noindex") {
		t.Error("admin should be noindex")
	}
	if code, body = get("/nope"); code != 404 || !strings.Contains(body, "noindex") {
		t.Errorf("unknown route should be 404 noindex, got %d", code)
	}
	if code, body = get("/sitemap.xml"); code != 200 || !strings.Contains(body, "https://chat.example.com/rules") || strings.Contains(body, "/chat<") {
		t.Error("sitemap wrong")
	}
	if code, body = get("/robots.txt"); code != 200 || !strings.Contains(body, "Sitemap: https://chat.example.com/sitemap.xml") {
		t.Error("robots wrong")
	}
	if strings.Contains(body, "<!--seo-->") {
		t.Error("marker left")
	}
}

func TestTurnstileChecks(t *testing.T) {
	var reply string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("response") == "used" {
			_, _ = w.Write([]byte(`{"success":false}`))
			return
		}
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	ts := NewTurnstile("site", "secret", "example.com")
	ts.endpoint = srv.URL
	ctx := context.Background()
	reply = `{"success":true,"action":"chat","hostname":"example.com"}`
	if !ts.Verify(ctx, "tok") {
		t.Error("good token should pass")
	}
	if ts.Verify(ctx, "used") {
		t.Error("replayed token should fail")
	}
	reply = `{"success":true,"action":"login","hostname":"example.com"}`
	if ts.Verify(ctx, "tok") {
		t.Error("wrong action should fail")
	}
	reply = `{"success":true,"action":"","hostname":"example.com"}`
	if ts.Verify(ctx, "tok") {
		t.Error("missing action should fail")
	}
	reply = `{"success":true,"action":"chat","hostname":"evil.example"}`
	if ts.Verify(ctx, "tok") {
		t.Error("wrong hostname should fail")
	}
	if ts.Verify(ctx, "") || ts.Verify(ctx, strings.Repeat("a", 3000)) {
		t.Error("empty or oversized token should fail")
	}
	if !NewTurnstile("", "").Verify(ctx, "") {
		t.Error("disabled check should allow")
	}
}

func TestPassCookie(t *testing.T) {
	p := NewPass([]byte("0123456789abcdef0123456789abcdef"), true)
	v := p.Make()
	if !p.Valid(v) {
		t.Fatal("fresh pass should be valid")
	}
	other := NewPass([]byte("another-secret-another-secret-xx"), true)
	if other.Valid(v) {
		t.Fatal("pass from another secret must fail")
	}
	if p.Valid(v[:len(v)-2]+"zz") || p.Valid("") || p.Valid("1.2") || p.Valid(strings.Repeat("9", 200)) {
		t.Fatal("tampered or junk pass must fail")
	}
	old := strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)
	m := hmac.New(sha256.New, p.key)
	m.Write([]byte(old))
	if p.Valid(old + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))) {
		t.Fatal("expired pass must fail")
	}
	var nilPass *Pass
	if nilPass.Valid(v) || nilPass.FromRequest(httptest.NewRequest("GET", "/", nil)) {
		t.Fatal("nil pass must never pass")
	}
	w := httptest.NewRecorder()
	p.SetCookie(w, v)
	r := httptest.NewRequest("GET", "/", nil)
	for _, c := range w.Result().Cookies() {
		if !c.HttpOnly || !c.Secure || c.MaxAge != 7*24*3600 {
			t.Fatalf("cookie flags wrong: %+v", c)
		}
		r.AddCookie(c)
	}
	if !p.FromRequest(r) {
		t.Fatal("cookie should be accepted")
	}
	for i := 0; i < 20; i++ {
		if !p.Allow("1.1.1.1") {
			t.Fatal("first 20 tries should pass")
		}
	}
	if p.Allow("1.1.1.1") || !p.Allow("2.2.2.2") {
		t.Fatal("limit is per address")
	}
}

func TestHumanCheckSwitch(t *testing.T) {
	dir := t.TempDir()
	st := NewSettingsStore(dir)
	if st.Get().HumanCheck {
		t.Fatal("the human check is off by default")
	}
	h := NewHub(st, NewStats(dir, time.UTC), NewTurnstile("key", "secret"), newKeyer([]byte("s")), 10, 10, nil)
	if h.checkOn() {
		t.Fatal("keys alone must not turn the check on")
	}
	cur := st.Get()
	cur.HumanCheck = true
	if _, err := st.Set(cur); err != nil {
		t.Fatal(err)
	}
	if !h.checkOn() {
		t.Fatal("check should be on after the switch")
	}
	none := NewHub(st, NewStats(dir, time.UTC), NewTurnstile("", ""), newKeyer([]byte("s")), 10, 10, nil)
	if none.checkOn() {
		t.Fatal("without keys the switch cannot turn it on")
	}
}
