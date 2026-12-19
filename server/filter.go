package main

import (
	"regexp"
	"strings"
	"unicode"
)

type Action int

const (
	Allow Action = iota
	Mask
	Block
)

type Result struct {
	Action Action
	Text   string
}

// Filter checks one message against the blocklist. It is immutable once built.
type Filter struct {
	words         []string
	linkRules     []string
	blockAllLinks bool
	maskWords     bool
	blockPhones   bool
	blockEmails   bool
}

var tlds = `com|net|org|io|me|xyz|info|bd|in|co|app|dev|ly|gl|tk|ru|cc|ws|biz|site|online|top|club|shop|store|link|live|vip|pro|tv|to|us|uk|pk|ng|id|ai|gg|fun|click|bet|win|cfd|work|cloud|page|one|asia|icu|buzz|monster|cyou|sbs|lol|ink|run`

var (
	rePhone  = regexp.MustCompile(`\+?[0-9](?:[\s.\-_()/,]{0,2}[0-9]){9,}`)
	reEmail  = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+\s{0,2}(?:@|\(at\)|\[at\]|\{at\})\s{0,2}[a-z0-9\-]+(?:\s{0,2}(?:\.|\(dot\)|\[dot\]|\{dot\})\s{0,2}[a-z0-9\-]+)+`)
	reScheme = regexp.MustCompile(`(?i)\b(?:https?://|ftp://|www\.)[^\s]+`)
	reBare   = regexp.MustCompile(`(?i)\b[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*\.(?:` + tlds + `)\b(?:/[^\s]*)?`)
)

func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 0x200b && r <= 0x200f || r == 0xfeff {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// asciiDigits turns Bangla, Arabic-Indic and full width digits into 0-9.
func asciiDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x09E6 && r <= 0x09EF:
			r = '0' + (r - 0x09E6)
		case r >= 0x0660 && r <= 0x0669:
			r = '0' + (r - 0x0660)
		case r >= 0x06F0 && r <= 0x06F9:
			r = '0' + (r - 0x06F0)
		case r >= 0xFF10 && r <= 0xFF19:
			r = '0' + (r - 0xFF10)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func hasPhone(text string) bool { return rePhone.MatchString(asciiDigits(normalize(text))) }
func hasEmail(text string) bool { return reEmail.MatchString(normalize(text)) }

func NewFilter(s Settings) *Filter {
	f := &Filter{blockAllLinks: s.BlockAllLinks, maskWords: s.MaskWords, blockPhones: s.BlockPhones, blockEmails: s.BlockEmails}
	for _, w := range s.Words {
		if w = normalize(strings.TrimSpace(w)); w != "" {
			f.words = append(f.words, w)
		}
	}
	for _, l := range s.Links {
		if l = hostOnly(normalize(strings.TrimSpace(l))); l != "" {
			f.linkRules = append(f.linkRules, l)
		}
	}
	return f
}

func hostOnly(s string) string {
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "ftp://")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndex(s, ":"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(strings.TrimPrefix(s, "www."), ".")
}

func (f *Filter) linkBlocked(host string) bool {
	for _, r := range f.linkRules {
		if strings.HasPrefix(r, "*.") {
			if strings.HasSuffix(host, r[1:]) {
				return true
			}
			continue
		}
		if host == r || strings.HasSuffix(host, "."+r) {
			return true
		}
	}
	return false
}

func (f *Filter) hasBlockedLink(text string) bool {
	norm := normalize(text)
	found := false
	check := func(m string) {
		if found {
			return
		}
		if f.blockAllLinks {
			found = true
			return
		}
		if f.linkBlocked(hostOnly(m)) {
			found = true
		}
	}
	for _, m := range reScheme.FindAllString(norm, -1) {
		check(m)
	}
	for _, m := range reBare.FindAllString(norm, -1) {
		check(m)
	}
	return found
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// maskWordsIn replaces each blocked word with stars, matching whole words only.
func (f *Filter) maskWordsIn(text string) (string, bool) {
	if len(f.words) == 0 {
		return text, false
	}
	orig := []rune(text)
	low := []rune(normalize(text))
	if len(orig) != len(low) {
		// normalization changed the length, so fall back to the lowered text
		orig = low
	}
	hit := false
	for _, w := range f.words {
		wr := []rune(w)
		for i := 0; i+len(wr) <= len(low); i++ {
			if string(low[i:i+len(wr)]) != w {
				continue
			}
			if i > 0 && isWordRune(low[i-1]) {
				continue
			}
			if j := i + len(wr); j < len(low) && isWordRune(low[j]) {
				continue
			}
			for k := i; k < i+len(wr); k++ {
				orig[k] = '*'
			}
			hit = true
			i += len(wr) - 1
		}
	}
	return string(orig), hit
}

func (f *Filter) Check(text string) Result {
	if f.hasBlockedLink(text) {
		return Result{Action: Block}
	}
	if f.blockPhones && hasPhone(text) {
		return Result{Action: Block}
	}
	if f.blockEmails && hasEmail(text) {
		return Result{Action: Block}
	}
	masked, hit := f.maskWordsIn(text)
	if !hit {
		return Result{Action: Allow, Text: text}
	}
	if f.maskWords {
		return Result{Action: Mask, Text: masked}
	}
	return Result{Action: Block}
}
