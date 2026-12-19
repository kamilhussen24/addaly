package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func newTestHub(t *testing.T) (*Hub, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	settings := NewSettingsStore(dir)
	stats := NewStats(dir, time.UTC)
	keys := newKeyer([]byte("salt"))
	hub := NewHub(settings, stats, NewTurnstile("", ""), keys, 100, 10, nil)
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	srv := httptest.NewServer(mux)
	t.Cleanup(func() { cancel(); srv.Close() })
	return hub, srv
}

type tc struct {
	t *testing.T
	c *websocket.Conn
}

func dial(t *testing.T, srv *httptest.Server) *tc {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	x := &tc{t: t, c: c}
	t.Cleanup(func() { c.CloseNow() })
	x.expect("hello")
	return x
}

func (x *tc) send(v any) {
	b, _ := json.Marshal(v)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := x.c.Write(ctx, websocket.MessageText, b); err != nil {
		x.t.Fatal(err)
	}
}

// expect reads until a message of type typ arrives, skipping online broadcasts.
func (x *tc) expect(typ string) map[string]any {
	x.t.Helper()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, b, err := x.c.Read(ctx)
		cancel()
		if err != nil {
			x.t.Fatalf("waiting for %s: %v", typ, err)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if m["t"] == typ {
			return m
		}
		if m["t"] == "online" || m["t"] == "pong" {
			continue
		}
		x.t.Fatalf("waiting for %s, got %s", typ, b)
	}
}

func TestMatchChatTypingNextLeave(t *testing.T) {
	hub, srv := newTestHub(t)
	a, b := dial(t, srv), dial(t, srv)
	a.send(map[string]any{"t": "find"})
	a.expect("searching")
	b.send(map[string]any{"t": "find"})
	a.expect("matched")
	b.expect("matched")

	a.send(map[string]any{"t": "typing", "v": true})
	if m := b.expect("typing"); m["v"] != true {
		t.Fatal("typing flag")
	}
	a.send(map[string]any{"t": "msg", "d": "hello <b>there</b>", "i": 1})
	if m := b.expect("msg"); m["d"] != "hello <b>there</b>" {
		t.Fatalf("got %v", m)
	}

	// masked word
	a.send(map[string]any{"t": "msg", "d": "a scam here", "i": 2})
	if m := b.expect("msg"); m["d"] != "a **** here" {
		t.Fatalf("mask: %v", m)
	}
	// blocked link
	a.send(map[string]any{"t": "msg", "d": "join t.me/x", "i": 3})
	if m := a.expect("blocked"); m["i"] != float64(3) {
		t.Fatalf("blocked: %v", m)
	}

	// next: b gets left, then both look for someone new
	a.send(map[string]any{"t": "next"})
	b.expect("left")
	a.expect("searching")
	if hub.stats.Snapshot().Chats != 1 || hub.stats.Snapshot().Blocked != 2 {
		t.Fatalf("stats %+v", hub.stats.Snapshot())
	}

	// a and b must not be rematched with each other right away
	b.send(map[string]any{"t": "find"})
	b.expect("searching")
	b.expectNothingMatched(t)
	c := dial(t, srv)
	c.send(map[string]any{"t": "find"})
	c.expect("matched") // c is paired with a, the first one waiting
	a.expect("matched")

	c.send(map[string]any{"t": "leave"})
	a.expect("left")
}

func (x *tc) expectNothingMatched(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	for {
		_, b, err := x.c.Read(ctx)
		if err != nil {
			return
		}
		if strings.Contains(string(b), `"matched"`) {
			t.Fatal("unexpected match")
		}
	}
}

func TestReportBan(t *testing.T) {
	hub, srv := newTestHub(t)
	// three different reporters need three different IPs, so test the ban list directly
	if hub.bans.Report("1.1.1.1", "9.9.9.9") || hub.bans.Report("1.1.1.1", "9.9.9.9") {
		t.Fatal("same reporter counted twice")
	}
	if hub.bans.Report("2.2.2.2", "9.9.9.9") {
		t.Fatal("two reporters should not ban")
	}
	if !hub.bans.Report("3.3.3.3", "9.9.9.9") {
		t.Fatal("three reporters should ban")
	}
	if !hub.bans.IsBanned("9.9.9.9") || hub.bans.IsBanned("8.8.8.8") {
		t.Fatal("ban state")
	}
	_ = srv
}

func TestOnlineAndLimits(t *testing.T) {
	hub, srv := newTestHub(t)
	conns := make([]*tc, 0, 10)
	for i := 0; i < 10; i++ {
		conns = append(conns, dial(t, srv))
	}
	if hub.Online() != 10 {
		t.Fatalf("online %d", hub.Online())
	}
	// the 11th connection from the same IP is refused
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil); err == nil {
		t.Fatal("expected refusal")
	}
	// message rate limit
	conns[0].send(map[string]any{"t": "find"})
	conns[0].expect("searching")
	conns[1].send(map[string]any{"t": "find"})
	conns[0].expect("matched")
	for i := 0; i < 30; i++ {
		conns[0].send(map[string]any{"t": "msg", "d": "x", "i": i})
	}
	conns[0].expect("rate")
}

func TestReplyAndReact(t *testing.T) {
	_, srv := newTestHub(t)
	a, b := dial(t, srv), dial(t, srv)
	a.send(map[string]any{"t": "find"})
	a.expect("searching")
	b.send(map[string]any{"t": "find"})
	a.expect("matched")
	b.expect("matched")

	a.send(map[string]any{"t": "msg", "d": "hi", "i": 7})
	if m := b.expect("msg"); m["i"] != float64(7) {
		t.Fatalf("id not relayed: %v", m)
	}
	b.send(map[string]any{"t": "msg", "d": "re", "i": 1, "r": 7})
	if m := a.expect("msg"); m["r"] != float64(7) || m["i"] != float64(1) {
		t.Fatalf("reply ref: %v", m)
	}
	b.send(map[string]any{"t": "react", "m": 7, "e": "love"})
	if m := a.expect("react"); m["m"] != float64(7) || m["e"] != "love" {
		t.Fatalf("react: %v", m)
	}
	b.send(map[string]any{"t": "react", "m": 7})
	if m := a.expect("react"); m["e"] != nil {
		t.Fatalf("remove: %v", m)
	}
	// unknown reaction is ignored, so the next valid one is the one that arrives
	b.send(map[string]any{"t": "react", "m": 7, "e": "<script>"})
	b.send(map[string]any{"t": "react", "m": 7, "e": "like"})
	if m := a.expect("react"); m["e"] != "like" {
		t.Fatalf("filter: %v", m)
	}
}

const testTok = "tok-aaaaaaaaaaaaaaaa"

func TestResumeAfterDrop(t *testing.T) {
	_, srv := newTestHub(t)
	a, b := dial(t, srv), dial(t, srv)
	a.send(map[string]any{"t": "find", "k": testTok})
	a.expect("searching")
	b.send(map[string]any{"t": "find", "k": "tok-bbbbbbbbbbbbbbbb"})
	a.expect("matched")
	b.expect("matched")

	// A drops, B is told, the chat stays alive
	a.c.CloseNow()
	if m := b.expect("peer"); m["v"] != false {
		t.Fatalf("peer away: %v", m)
	}
	b.send(map[string]any{"t": "msg", "d": "are you there", "i": 3})

	// A comes back on a new connection and gets what it missed
	a2 := dial(t, srv)
	a2.send(map[string]any{"t": "resume", "k": testTok})
	a2.expect("resumed")
	if m := a2.expect("msg"); m["d"] != "are you there" {
		t.Fatalf("missed message: %v", m)
	}
	if m := b.expect("peer"); m["v"] != true {
		t.Fatalf("peer back: %v", m)
	}
	a2.send(map[string]any{"t": "msg", "d": "yes", "i": 1})
	if m := b.expect("msg"); m["d"] != "yes" {
		t.Fatalf("after resume: %v", m)
	}
	b.send(map[string]any{"t": "msg", "d": "good", "i": 4})
	a2.expect("msg")

	// a second resume with the same token, from another connection, takes over again
	a3 := dial(t, srv)
	a3.send(map[string]any{"t": "resume", "k": testTok})
	a3.expect("resumed")
	b.expect("peer")
	b.send(map[string]any{"t": "msg", "d": "still ok", "i": 5})
	if m := a3.expect("msg"); m["d"] != "still ok" {
		t.Fatalf("takeover: %v", m)
	}

	// a bad token fails cleanly
	x := dial(t, srv)
	x.send(map[string]any{"t": "resume", "k": "tok-zzzzzzzzzzzzzzzz"})
	if m := x.expect("error"); m["c"] != "resume" {
		t.Fatalf("bad resume: %v", m)
	}
}

func TestResumeExpires(t *testing.T) {
	hub, srv := newTestHub(t)
	hub.grace = 300 * time.Millisecond
	a, b := dial(t, srv), dial(t, srv)
	a.send(map[string]any{"t": "find", "k": testTok})
	a.expect("searching")
	b.send(map[string]any{"t": "find"})
	a.expect("matched")
	b.expect("matched")
	a.c.CloseNow()
	b.expect("peer")
	b.expect("left")
	a2 := dial(t, srv)
	a2.send(map[string]any{"t": "resume", "k": testTok})
	if m := a2.expect("error"); m["c"] != "resume" {
		t.Fatalf("expired resume: %v", m)
	}
}

func TestLeaveDoesNotResume(t *testing.T) {
	_, srv := newTestHub(t)
	a, b := dial(t, srv), dial(t, srv)
	a.send(map[string]any{"t": "find", "k": testTok})
	a.expect("searching")
	b.send(map[string]any{"t": "find"})
	a.expect("matched")
	b.expect("matched")
	b.send(map[string]any{"t": "leave"})
	a.expect("left")
	a.c.CloseNow()
	a2 := dial(t, srv)
	a2.send(map[string]any{"t": "resume", "k": testTok})
	a2.expect("error")
}

func TestRegionLock(t *testing.T) {
	hub, srv := newTestHub(t)
	if _, err := hub.settings.Set(Settings{Region: "BD"}); err != nil {
		t.Fatal(err)
	}
	try := func(country string) string {
		h := http.Header{}
		if country != "" {
			h.Set("CF-IPCountry", country)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", &websocket.DialOptions{HTTPHeader: h})
		if err != nil {
			t.Fatal(err)
		}
		defer c.CloseNow()
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if m["t"] == "error" {
			return "blocked"
		}
		return "ok"
	}
	if got := try("BD"); got != "ok" {
		t.Fatalf("BD: %s", got)
	}
	if got := try("US"); got != "blocked" {
		t.Fatalf("US: %s", got)
	}
	if got := try(""); got != "blocked" {
		t.Fatalf("missing header: %s", got)
	}
	if _, err := hub.settings.Set(Settings{Region: "all"}); err != nil {
		t.Fatal(err)
	}
	if got := try("US"); got != "ok" {
		t.Fatalf("worldwide US: %s", got)
	}
}

func newTestClient(h *Hub, id uint64) *Client {
	return &Client{id: id, send: make(chan []byte, 16), hub: h}
}

func TestRematchRules(t *testing.T) {
	dir := t.TempDir()
	h := NewHub(NewSettingsStore(dir), NewStats(dir, time.UTC), NewTurnstile("", ""), newKeyer([]byte("salt")), 100, 10, nil)
	a, b, c := newTestClient(h, 1), newTestClient(h, 2), newTestClient(h, 3)

	h.mu.Lock()
	defer h.mu.Unlock()
	h.findLocked(a)
	h.findLocked(b)
	if a.partner != b || b.partner != a {
		t.Fatal("first two should pair")
	}
	h.endChatLocked(a, false)
	h.findLocked(a)
	h.findLocked(b)
	if a.partner != nil || b.partner != nil || h.waiting.Len() != 2 {
		t.Fatal("recent partners must not pair at once")
	}
	h.relaxLocked()
	if a.partner != nil {
		t.Fatal("must not relax before the wait is over")
	}
	h.findLocked(c)
	if c.partner != a {
		t.Fatal("a newcomer pairs with the first waiting person at once")
	}
	// b is left waiting alone, then c and a finish and only the old pair remains
	h.endChatLocked(c, false)
	h.findLocked(a)
	if a.partner != b {
		// a has met b recently, so it waits; b waited longer than 10 seconds
		b.since = time.Now().Add(-11 * time.Second)
		h.relaxLocked()
	}
	if a.partner != b || b.partner != a {
		t.Fatal("after the wait recent partners must pair")
	}
}
