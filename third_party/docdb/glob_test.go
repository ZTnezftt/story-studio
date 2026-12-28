package docdb

import (
	"io/fs"
	"math/rand"
	"path"
	"strings"
	"testing"
	"unicode/utf8"
)

func oldValidPath(p string) bool {
	if !fs.ValidPath(p) || p == "." || !utf8.ValidString(p) || strings.ContainsAny(p, "\\\x00\t\n\r:") {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if strings.EqualFold(s, ".git") || strings.EqualFold(s, ".docdb") {
			return false
		}
	}
	return true
}

func oldGlob(p, s string) bool {
	if !strings.Contains(p, "**") {
		ok, _ := path.Match(p, s)
		return ok
	}
	a, b := strings.Split(p, "/"), strings.Split(s, "/")
	ok := make([]bool, len(b)+1)
	ok[0] = true
	for _, component := range a {
		if component == "**" {
			for j := 1; j <= len(b); j++ {
				ok[j] = ok[j] || ok[j-1]
			}
			continue
		}
		for j := len(b); j > 0; j-- {
			m, _ := path.Match(component, b[j-1])
			ok[j] = ok[j-1] && m
		}
		ok[0] = false
	}
	return ok[len(b)]
}

func TestGlobAndValidPathEquivalence(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	segChars := []rune("abcXYZ019._-*:?[]\\ \t\x01\x7f\x00é�")
	seg := func() string {
		switch r.Intn(12) {
		case 0:
			return ".git"
		case 1:
			return ".DOCDB"
		case 2:
			return "."
		case 3:
			return ".."
		case 4:
			return ""
		case 5:
			return "*.json"
		case 6:
			return "**"
		case 7:
			return "[a-c]x"
		case 8:
			return "a**b"
		}
		n := r.Intn(6)
		b := make([]rune, n)
		for i := range b {
			b[i] = segChars[r.Intn(len(segChars))]
		}
		s := string(b)
		if r.Intn(20) == 0 {
			s += "\xff\xfe"
		}
		return s
	}
	join := func() string {
		n := 1 + r.Intn(4)
		parts := make([]string, n)
		for i := range parts {
			parts[i] = seg()
		}
		p := strings.Join(parts, "/")
		if r.Intn(10) == 0 {
			p = "/" + p
		}
		if r.Intn(10) == 0 {
			p += "/"
		}
		return p
	}
	for i := 0; i < 200000; i++ {
		p := join()
		if got, want := validPath(p), oldValidPath(p); got != want {
			t.Fatalf("validPath(%q)=%v want %v", p, got, want)
		}
		pat, s := join(), join()
		cp := compilePattern(pat)
		if got, want := cp.match(s), oldGlob(pat, s); got != want {
			t.Fatalf("match(%q,%q)=%v want %v", pat, s, got, want)
		}
	}
	// Config-level equivalence on realistic patterns.
	cfg, e := config([]byte(`{"version":1,"collections":{"a":{"files":"creative/*/*.json"},"b":{"files":"creative/*/*.json"},"c":{"files":"workspace/**/*.md","scope":"internal"},"d":{"files":"*.json"},"e":{"files":"types/*.json","schema":"types/schema.json"}},"attachments":["studio/meta/**","media/**"]}`))
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 50000; i++ {
		p := join()
		// old managed
		want := false
		if oldValidPath(p) || strings.HasPrefix(p, snapshotDir) && oldValidPath(strings.TrimPrefix(p, snapshotDir)) && !strings.Contains(strings.TrimPrefix(p, snapshotDir), "/") && strings.HasSuffix(p, ".json") {
			if p == configName || strings.HasPrefix(p, snapshotDir) {
				want = true
			} else {
				for _, c := range cfg.Collections {
					if p == c.Schema || oldGlob(c.Files, p) {
						want = true
					}
				}
				for _, a := range cfg.Attachments {
					if oldGlob(a, p) {
						want = true
					}
				}
			}
		}
		if got := cfg.managed(p); got != want {
			t.Fatalf("managed(%q)=%v want %v", p, got, want)
		}
	}
}
