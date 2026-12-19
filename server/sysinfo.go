package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type SysInfo struct {
	cpu atomic.Int64 // percent times 10
	mem atomic.Int64 // percent times 10
}

func readCPU() (idle, total uint64, ok bool) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0, false
	}
	parts := strings.Fields(sc.Text())
	if len(parts) < 5 || parts[0] != "cpu" {
		return 0, 0, false
	}
	for i, p := range parts[1:] {
		v, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		total += v
		if i == 3 || i == 4 { // idle and iowait
			idle += v
		}
	}
	return idle, total, true
}

func readMem() (pct float64, ok bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var total, avail float64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Fields(sc.Text())
		if len(p) < 2 {
			continue
		}
		v, _ := strconv.ParseFloat(p[1], 64)
		switch p[0] {
		case "MemTotal:":
			total = v
		case "MemAvailable:":
			avail = v
		}
	}
	if total == 0 {
		return 0, false
	}
	return (total - avail) / total * 100, true
}

func (s *SysInfo) Run(stop <-chan struct{}) {
	pi, pt, ok := readCPU()
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		if m, ok := readMem(); ok {
			s.mem.Store(int64(m * 10))
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
		if i, tt, ok2 := readCPU(); ok && ok2 && tt > pt {
			s.cpu.Store(int64((1 - float64(i-pi)/float64(tt-pt)) * 1000))
			pi, pt = i, tt
		} else if ok2 {
			pi, pt, ok = i, tt, true
		}
	}
}

func (s *SysInfo) CPU() float64 { return float64(s.cpu.Load()) / 10 }
func (s *SysInfo) Mem() float64 { return float64(s.mem.Load()) / 10 }
