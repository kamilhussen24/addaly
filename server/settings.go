package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

type Settings struct {
	Words         []string `json:"words"`
	Links         []string `json:"links"`
	BlockAllLinks bool     `json:"blockAllLinks"`
	MaskWords     bool     `json:"maskWords"`
	AutoBan       bool     `json:"autoBan"`
	Region        string   `json:"region"` // "all" or "BD"
	BlockPhones   bool     `json:"blockPhones"`
	BlockEmails   bool     `json:"blockEmails"`
	HumanCheck    bool     `json:"humanCheck"` // ask new visitors for the Cloudflare check; off by default
}

func defaultSettings() Settings {
	return Settings{
		Words:       []string{"scam", "casino", "betting", "spam"},
		Links:       []string{"t.me", "wa.me", "bit.ly", "discord.gg", "*.xyz"},
		MaskWords:   true,
		AutoBan:     true,
		Region:      "all",
		BlockPhones: true,
		BlockEmails: true,
	}
}

type SettingsStore struct {
	mu     sync.Mutex
	path   string
	cur    atomic.Pointer[Settings]
	filter atomic.Pointer[Filter]
}

func NewSettingsStore(dir string) *SettingsStore {
	s := &SettingsStore{path: filepath.Join(dir, "settings.json")}
	cfg := defaultSettings()
	if b, err := os.ReadFile(s.path); err == nil {
		loaded := defaultSettings()
		if json.Unmarshal(b, &loaded) == nil {
			cfg = sanitize(loaded)
		}
	}
	s.apply(cfg)
	return s
}

func (s *SettingsStore) apply(cfg Settings) {
	s.cur.Store(&cfg)
	s.filter.Store(NewFilter(cfg))
}

func (s *SettingsStore) Get() Settings   { return *s.cur.Load() }
func (s *SettingsStore) Filter() *Filter { return s.filter.Load() }

func (s *SettingsStore) Set(cfg Settings) (Settings, error) {
	cfg = sanitize(cfg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSONAtomic(s.path, cfg); err != nil {
		return s.Get(), err
	}
	s.apply(cfg)
	return cfg, nil
}

func cleanList(in []string, isLink bool) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.ToLower(strings.TrimSpace(v))
		if isLink {
			v = hostOnly(v)
			if strings.HasPrefix(v, "*.") {
				// keep wildcard prefix
			}
		}
		runes := []rune(v)
		if len(runes) == 0 || len(runes) > 64 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if len(out) >= 500 {
			break
		}
	}
	sort.Strings(out)
	return out
}

func sanitize(c Settings) Settings {
	c.Words = cleanList(c.Words, false)
	c.Links = cleanList(c.Links, true)
	if c.Region != "BD" {
		c.Region = "all"
	}
	return c
}

func writeJSONAtomic(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
