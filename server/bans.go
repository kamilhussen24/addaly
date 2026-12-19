package main

import (
	"sync"
	"time"
)

type reportEntry struct {
	reporters map[string]struct{}
	first     time.Time
}

// BanList keeps temporary bans and recent reports in memory only.
type BanList struct {
	mu      sync.Mutex
	banned  map[string]time.Time
	reports map[string]*reportEntry
	k       *keyer
}

const (
	banDuration  = 15 * time.Minute
	reportWindow = time.Hour
	reportsToBan = 3
)

func NewBanList(k *keyer) *BanList {
	return &BanList{banned: map[string]time.Time{}, reports: map[string]*reportEntry{}, k: k}
}

func (b *BanList) IsBanned(ip string) bool {
	key := b.k.key(ip)
	b.mu.Lock()
	defer b.mu.Unlock()
	exp, ok := b.banned[key]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(b.banned, key)
		return false
	}
	return true
}

// Report records a report from reporterIP about targetIP. It returns true when the target is now banned.
func (b *BanList) Report(reporterIP, targetIP string) bool {
	t, r := b.k.key(targetIP), b.k.key(reporterIP)
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.reports[t]
	if e == nil || time.Since(e.first) > reportWindow {
		e = &reportEntry{reporters: map[string]struct{}{}, first: time.Now()}
		b.reports[t] = e
	}
	e.reporters[r] = struct{}{}
	if len(e.reporters) >= reportsToBan {
		b.banned[t] = time.Now().Add(banDuration)
		delete(b.reports, t)
		return true
	}
	return false
}

func (b *BanList) Sweep() {
	now := time.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, exp := range b.banned {
		if now.After(exp) {
			delete(b.banned, k)
		}
	}
	for k, e := range b.reports {
		if now.Sub(e.first) > reportWindow {
			delete(b.reports, k)
		}
	}
}
