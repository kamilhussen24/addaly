package main

import (
	"container/list"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// defaultGrace is how long a dropped chat waits for its owner to come back.
const defaultGrace = 45 * time.Second

const (
	stIdle = iota
	stWaiting
	stChatting
)

type inMsg struct {
	T    string `json:"t"`
	D    string `json:"d,omitempty"`
	V    bool   `json:"v,omitempty"`
	I    int64  `json:"i,omitempty"`
	R    int64  `json:"r,omitempty"`
	O    bool   `json:"o,omitempty"`
	M    int64  `json:"m,omitempty"`
	E    string `json:"e,omitempty"`
	K    string `json:"k,omitempty"`
	Tok  string `json:"tok,omitempty"`
	Pass string `json:"pass,omitempty"`
}

type outMsg struct {
	T string `json:"t"`
	D string `json:"d,omitempty"`
	V *bool  `json:"v,omitempty"`
	N int64  `json:"n,omitempty"`
	I int64  `json:"i,omitempty"`
	R int64  `json:"r,omitempty"`
	O bool   `json:"o,omitempty"`
	M int64  `json:"m,omitempty"`
	E string `json:"e,omitempty"`
	C string `json:"c,omitempty"`
}

// reactionKeys is the fixed set of allowed reactions. Anything else is ignored.
var reactionKeys = map[string]bool{"like": true, "laugh": true, "love": true, "wow": true, "sad": true, "thanks": true}

func enc(m outMsg) []byte {
	b, _ := json.Marshal(m)
	return b
}

var (
	msgSearching = enc(outMsg{T: "searching"})
	msgMatched   = enc(outMsg{T: "matched"})
	msgLeft      = enc(outMsg{T: "left"})
	msgRate      = enc(outMsg{T: "rate"})
	msgBanned    = enc(outMsg{T: "banned"})
	msgVerify    = enc(outMsg{T: "error", C: "verify"})
	msgPong      = enc(outMsg{T: "pong"})
	msgResumed   = enc(outMsg{T: "resumed"})
	msgRegion    = enc(outMsg{T: "error", C: "region"})
	msgResumeBad = enc(outMsg{T: "error", C: "resume"})
	vTrue        = true
	vFalse       = false
	msgTypingOn  = enc(outMsg{T: "typing", V: &vTrue})
	msgTypingOff = enc(outMsg{T: "typing", V: &vFalse})
	msgPeerAway  = enc(outMsg{T: "peer", V: &vFalse})
	msgPeerBack  = enc(outMsg{T: "peer", V: &vTrue})
)

type Client struct {
	id         uint64
	ip         string
	ipKey      string
	conn       *websocket.Conn
	send       chan []byte
	hub        *Hub
	bucket     tokenBucket
	strikes    int
	verified   bool
	lastTyping time.Time
	lastSeen   time.Time
	closed     atomic.Bool
	detached   atomic.Bool
	noResume   atomic.Bool
	pmu        sync.Mutex
	pending    [][]byte

	// guarded by hub.mu
	state   int
	partner *Client
	elem    *list.Element
	recent  [recentKeep]uint64 // the last few partners, newest first
	since   time.Time          // when this client started waiting
	tok     string
	timer   *time.Timer
}

func (c *Client) push(b []byte) {
	if c.closed.Load() {
		if c.detached.Load() && string(b) != string(msgTypingOn) && string(b) != string(msgTypingOff) {
			c.pmu.Lock()
			if len(c.pending) < 64 {
				c.pending = append(c.pending, b)
			}
			c.pmu.Unlock()
		}
		return
	}
	select {
	case c.send <- b:
	default:
		c.kill()
	}
}

func (c *Client) kill() {
	if c.closed.CompareAndSwap(false, true) {
		go c.conn.CloseNow()
	}
}

type Hub struct {
	mu       sync.Mutex
	clients  map[uint64]*Client
	toks     map[string]*Client
	grace    time.Duration
	waiting  *list.List
	nextID   uint64
	online   atomic.Int64
	maxOnl   int64
	settings *SettingsStore
	stats    *Stats
	bans     *BanList
	ips      *ipLimiter
	keys     *keyer
	ts       *Turnstile
	pass     *Pass
	origins  []string
}

func NewHub(settings *SettingsStore, stats *Stats, ts *Turnstile, keys *keyer, maxOnline int64, maxPerIP int, origins []string) *Hub {
	return &Hub{
		clients:  map[uint64]*Client{},
		toks:     map[string]*Client{},
		grace:    defaultGrace,
		waiting:  list.New(),
		maxOnl:   maxOnline,
		settings: settings,
		stats:    stats,
		bans:     NewBanList(keys),
		ips:      newIPLimiter(maxPerIP),
		keys:     keys,
		ts:       ts,
		origins:  origins,
	}
}

func (h *Hub) Online() int64 { return h.online.Load() }

// checkOn is true when the Cloudflare keys are set and the admin has switched the check on.
func (h *Hub) checkOn() bool { return h.ts.Enabled() && h.settings.Get().HumanCheck }

// ---------- matching ----------

func (h *Hub) endChatLocked(c *Client, notify bool) {
	p := c.partner
	if p != nil {
		c.partner, p.partner = nil, nil
		p.state = stIdle
		p.remember(c.id)
		c.remember(p.id)
		if notify {
			p.push(msgLeft)
		}
	}
	if c.elem != nil {
		h.waiting.Remove(c.elem)
		c.elem = nil
	}
	c.state = stIdle
}

// recentKeep is how many past partners a client avoids. relaxAfter is how long someone waits
// before meeting a recent partner again, so a quiet site never leaves two people stuck.
const (
	recentKeep = 5
	relaxAfter = 10 * time.Second
)

func (c *Client) remember(id uint64) {
	copy(c.recent[1:], c.recent[:recentKeep-1])
	c.recent[0] = id
}

func (c *Client) metRecently(id uint64) bool {
	for _, r := range c.recent {
		if r == id {
			return true
		}
	}
	return false
}

func (h *Hub) pairLocked(c, o *Client, e *list.Element) {
	h.waiting.Remove(e)
	o.elem = nil
	c.partner, o.partner = o, c
	c.state, o.state = stChatting, stChatting
	c.push(msgMatched)
	o.push(msgMatched)
	h.stats.AddChat()
}

func (h *Hub) findLocked(c *Client) {
	if c.state != stIdle {
		return
	}
	scanned := 0
	for e := h.waiting.Front(); e != nil && scanned < 16; e = e.Next() {
		scanned++
		o := e.Value.(*Client)
		if o == c || o.metRecently(c.id) || c.metRecently(o.id) {
			continue
		}
		h.pairLocked(c, o, e)
		return
	}
	c.since = time.Now()
	c.elem = h.waiting.PushBack(c)
	c.state = stWaiting
	c.push(msgSearching)
}

// relaxLocked runs every second. Anyone who has waited past relaxAfter is paired with the next
// waiting person, even a recent partner, because nobody new has shown up.
func (h *Hub) relaxLocked() {
	if h.waiting.Len() < 2 {
		return
	}
	now := time.Now()
	scanned := 0
	for e := h.waiting.Front(); e != nil && scanned < 64; scanned++ {
		a := e.Value.(*Client)
		next := e.Next()
		if now.Sub(a.since) < relaxAfter {
			e = next
			continue
		}
		var pe *list.Element
		for f := h.waiting.Front(); f != nil; f = f.Next() {
			if f != e {
				pe = f
				break
			}
		}
		if pe == nil {
			return
		}
		b := pe.Value.(*Client)
		h.waiting.Remove(e)
		a.elem = nil
		h.pairLocked(a, b, pe)
		e = h.waiting.Front()
	}
}

func (h *Hub) find(c *Client) {
	h.mu.Lock()
	h.findLocked(c)
	h.mu.Unlock()
}

func (h *Hub) next(c *Client) {
	h.mu.Lock()
	h.endChatLocked(c, true)
	h.findLocked(c)
	h.mu.Unlock()
}

func (h *Hub) leave(c *Client) {
	h.mu.Lock()
	h.endChatLocked(c, true)
	h.mu.Unlock()
}

func (h *Hub) partnerOf(c *Client) *Client {
	h.mu.Lock()
	p := c.partner
	h.mu.Unlock()
	return p
}

func (h *Hub) report(c *Client) {
	h.mu.Lock()
	p := c.partner
	h.endChatLocked(c, true)
	h.mu.Unlock()
	if p == nil {
		return
	}
	h.stats.AddReport()
	if h.settings.Get().AutoBan && h.bans.Report(c.ip, p.ip) {
		p.push(msgBanned)
		time.AfterFunc(500*time.Millisecond, p.kill)
	}
}

// ---------- resume ----------

func validTok(k string) bool {
	if len(k) < 16 || len(k) > 64 {
		return false
	}
	for i := 0; i < len(k); i++ {
		ch := k[i]
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			return false
		}
	}
	return true
}

func (h *Hub) setTok(c *Client, k string) {
	if !validTok(k) {
		return
	}
	h.mu.Lock()
	if c.tok == "" {
		if _, taken := h.toks[k]; !taken {
			c.tok = k
			h.toks[k] = c
		}
	}
	h.mu.Unlock()
}

// resume moves a running chat from an old or dropped connection to c.
func (h *Hub) resume(c *Client, k string) {
	if !validTok(k) {
		c.push(msgResumeBad)
		return
	}
	h.mu.Lock()
	old := h.toks[k]
	if old == nil || old == c || old.partner == nil || old.state != stChatting || c.state != stIdle || c.partner != nil {
		h.mu.Unlock()
		c.push(msgResumeBad)
		return
	}
	p := old.partner
	if old.timer != nil {
		old.timer.Stop()
		old.timer = nil
	}
	wasAttached := !old.detached.Load()
	old.partner, old.state = nil, stIdle
	old.tok = ""
	c.partner, p.partner = p, c
	c.state = stChatting
	c.verified = true
	c.tok = k
	h.toks[k] = c
	old.pmu.Lock()
	pending := old.pending
	old.pending = nil
	old.pmu.Unlock()
	h.mu.Unlock()
	if wasAttached {
		old.noResume.Store(true)
		old.kill()
	}
	c.push(msgResumed)
	for _, b := range pending {
		c.push(b)
	}
	p.push(msgPeerBack)
}

// expire ends a dropped chat whose owner did not come back in time.
func (h *Hub) expire(c *Client) {
	h.mu.Lock()
	if c.detached.Load() && c.tok != "" && h.toks[c.tok] == c {
		delete(h.toks, c.tok)
		c.tok = ""
		h.endChatLocked(c, true)
	}
	h.mu.Unlock()
}

// ---------- message handling ----------

func (h *Hub) handle(ctx context.Context, c *Client, m inMsg) {
	switch m.T {
	case "ping":
		c.push(msgPong)
	case "find":
		if !c.verified && h.pass.Valid(m.Pass) {
			c.verified = true
		}
		if !c.verified {
			if h.checkOn() {
				if !h.ts.Verify(ctx, m.Tok) {
					c.push(msgVerify)
					return
				}
			}
			c.verified = true
		}
		h.setTok(c, m.K)
		h.find(c)
	case "resume":
		h.resume(c, m.K)
	case "next":
		if c.verified {
			h.next(c)
		}
	case "leave":
		h.leave(c)
	case "report":
		h.report(c)
	case "typing":
		p := h.partnerOf(c)
		if p == nil {
			return
		}
		if m.V {
			if time.Since(c.lastTyping) < 400*time.Millisecond {
				return
			}
			c.lastTyping = time.Now()
			p.push(msgTypingOn)
		} else {
			p.push(msgTypingOff)
		}
	case "msg":
		if !c.bucket.Allow() {
			c.strikes++
			c.push(msgRate)
			if c.strikes > 40 {
				c.noResume.Store(true)
				c.kill()
			}
			return
		}
		text := cleanText(m.D)
		if text == "" {
			return
		}
		p := h.partnerOf(c)
		if p == nil {
			return
		}
		res := h.settings.Filter().Check(text)
		switch res.Action {
		case Block:
			h.stats.AddBlocked()
			c.push(enc(outMsg{T: "blocked", I: m.I}))
			return
		case Mask:
			h.stats.AddBlocked()
			text = res.Text
		}
		p.push(enc(outMsg{T: "msg", D: text, I: m.I, R: m.R, O: m.O}))
	case "seen":
		if m.M <= 0 || time.Since(c.lastSeen) < 150*time.Millisecond {
			return
		}
		c.lastSeen = time.Now()
		if p := h.partnerOf(c); p != nil {
			p.push(enc(outMsg{T: "seen", M: m.M}))
		}
	case "react":
		if m.M <= 0 || (m.E != "" && !reactionKeys[m.E]) {
			return
		}
		if !c.bucket.Allow() {
			c.push(msgRate)
			return
		}
		if p := h.partnerOf(c); p != nil {
			p.push(enc(outMsg{T: "react", M: m.M, E: m.E}))
		}
	}
}

// ---------- websocket ----------

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if h.bans.IsBanned(ip) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if h.settings.Get().Region == "BD" && visitorCountry(r) != "BD" {
		// let the page show a clear message instead of a silent failure
		if conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.origins, CompressionMode: websocket.CompressionDisabled}); err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			_ = conn.Write(ctx, websocket.MessageText, msgRegion)
			cancel()
			_ = conn.Close(websocket.StatusPolicyViolation, "region")
		}
		return
	}
	if h.online.Load() >= h.maxOnl {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	key := h.keys.key(ip)
	if !h.ips.Acquire(key) {
		http.Error(w, "too many connections", http.StatusTooManyRequests)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns:  h.origins,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		h.ips.Release(key)
		return
	}
	conn.SetReadLimit(4096)

	c := &Client{ip: ip, ipKey: key, conn: conn, send: make(chan []byte, 48), hub: h, bucket: newBucket(6, 2)}
	c.verified = h.pass.FromRequest(r)
	h.mu.Lock()
	h.nextID++
	c.id = h.nextID
	h.clients[c.id] = c
	h.mu.Unlock()
	h.stats.SetOnline(h.online.Add(1))

	ctx, cancel := context.WithCancel(r.Context())
	defer func() {
		cancel()
		h.mu.Lock()
		delete(h.clients, c.id)
		if c.tok != "" && c.state == stChatting && c.partner != nil && !c.noResume.Load() && !h.bans.IsBanned(c.ip) {
			// keep the chat alive for a short time so a refresh or a network drop can resume it
			c.detached.Store(true)
			c.closed.Store(true)
			p := c.partner
			c.timer = time.AfterFunc(h.grace, func() { h.expire(c) })
			p.push(msgPeerAway)
		} else {
			if c.tok != "" && h.toks[c.tok] == c {
				delete(h.toks, c.tok)
			}
			h.endChatLocked(c, true)
			c.closed.Store(true)
		}
		h.mu.Unlock()
		h.stats.SetOnline(h.online.Add(-1))
		h.ips.Release(key)
		conn.CloseNow()
	}()

	c.push(enc(outMsg{T: "hello", N: h.online.Load()}))
	go c.writeLoop(ctx)

	for {
		rctx, rc := context.WithTimeout(ctx, 80*time.Second)
		_, data, err := conn.Read(rctx)
		rc()
		if err != nil {
			return
		}
		var m inMsg
		if json.Unmarshal(data, &m) != nil {
			c.strikes++
			if c.strikes > 40 {
				c.noResume.Store(true)
				return
			}
			continue
		}
		h.handle(ctx, c, m)
		if c.closed.Load() {
			return
		}
	}
}

func (c *Client) writeLoop(ctx context.Context) {
	for {
		select {
		case b := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			err := c.conn.Write(wctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				c.kill()
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// Run broadcasts the online count and does housekeeping until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	sample := time.NewTicker(5 * time.Minute)
	save := time.NewTicker(time.Minute)
	defer tick.Stop()
	defer sample.Stop()
	defer save.Stop()
	var last int64 = -1
	var sinceSend int
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			h.mu.Lock()
			h.relaxLocked()
			h.mu.Unlock()
			n := h.online.Load()
			sinceSend++
			// small rooms hear about every change within a second, big rooms are spread out
			gap := 1
			if n > 10000 {
				gap = 5
			} else if n > 1000 {
				gap = 2
			}
			if sinceSend < gap || (n == last && sinceSend < 30) {
				continue
			}
			last, sinceSend = n, 0
			b := enc(outMsg{T: "online", N: n})
			h.mu.Lock()
			for _, c := range h.clients {
				c.push(b)
			}
			h.mu.Unlock()
		case <-sample.C:
			h.stats.Sample()
			h.bans.Sweep()
		case <-save.C:
			_ = h.stats.Save()
		}
	}
}
