package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type sample struct {
	T int64 `json:"t"`
	N int64 `json:"n"`
}

type Stats struct {
	mu       sync.Mutex
	path     string
	loc      *time.Location
	day      string
	chats    int64
	blocked  int64
	reports  int64
	peak     int64
	online   int64
	interval int64 // highest online count since last sample
	samples  []sample
}

type statsFile struct {
	Day     string   `json:"day"`
	Chats   int64    `json:"chats"`
	Blocked int64    `json:"blocked"`
	Reports int64    `json:"reports"`
	Peak    int64    `json:"peak"`
	Samples []sample `json:"samples"`
}

func NewStats(dir string, loc *time.Location) *Stats {
	s := &Stats{path: filepath.Join(dir, "stats.json"), loc: loc}
	s.day = s.today()
	if b, err := os.ReadFile(s.path); err == nil {
		var f statsFile
		if json.Unmarshal(b, &f) == nil {
			s.samples = f.Samples
			if f.Day == s.day {
				s.chats, s.blocked, s.reports, s.peak = f.Chats, f.Blocked, f.Reports, f.Peak
			}
		}
	}
	return s
}

func (s *Stats) today() string { return time.Now().In(s.loc).Format("2006-01-02") }

func (s *Stats) rollLocked() {
	if d := s.today(); d != s.day {
		s.day = d
		s.chats, s.blocked, s.reports, s.peak = 0, 0, 0, s.online
	}
}

func (s *Stats) AddChat()    { s.mu.Lock(); s.rollLocked(); s.chats++; s.mu.Unlock() }
func (s *Stats) AddBlocked() { s.mu.Lock(); s.rollLocked(); s.blocked++; s.mu.Unlock() }
func (s *Stats) AddReport()  { s.mu.Lock(); s.rollLocked(); s.reports++; s.mu.Unlock() }

func (s *Stats) SetOnline(n int64) {
	s.mu.Lock()
	s.rollLocked()
	s.online = n
	if n > s.peak {
		s.peak = n
	}
	if n > s.interval {
		s.interval = n
	}
	s.mu.Unlock()
}

// Sample records the highest online count of the last interval.
func (s *Stats) Sample() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	n := s.interval
	if n < s.online {
		n = s.online
	}
	s.samples = append(s.samples, sample{T: now.Unix(), N: n})
	s.interval = s.online
	cut := now.Add(-25 * time.Hour).Unix()
	i := 0
	for i < len(s.samples) && s.samples[i].T < cut {
		i++
	}
	s.samples = s.samples[i:]
}

type Snapshot struct {
	Chats   int64   `json:"chats"`
	Blocked int64   `json:"blocked"`
	Reports int64   `json:"reports"`
	Peak    int64   `json:"peak"`
	Hourly  []int64 `json:"hourly"`
}

func (s *Stats) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollLocked()
	hourly := make([]int64, 24)
	now := time.Now().Unix()
	for _, sm := range s.samples {
		ago := now - sm.T
		if ago < 0 || ago >= 24*3600 {
			continue
		}
		idx := 23 - int(ago/3600)
		if sm.N > hourly[idx] {
			hourly[idx] = sm.N
		}
	}
	if s.online > hourly[23] {
		hourly[23] = s.online
	}
	return Snapshot{Chats: s.chats, Blocked: s.blocked, Reports: s.reports, Peak: s.peak, Hourly: hourly}
}

func (s *Stats) Save() error {
	s.mu.Lock()
	f := statsFile{Day: s.day, Chats: s.chats, Blocked: s.blocked, Reports: s.reports, Peak: s.peak, Samples: append([]sample(nil), s.samples...)}
	s.mu.Unlock()
	return writeJSONAtomic(s.path, f)
}
