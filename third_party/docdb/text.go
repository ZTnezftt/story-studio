package docdb

import (
	"encoding/json"
	"errors"
	"fmt"
	pinyin "github.com/mozillazg/go-pinyin"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type leaf struct{ path, s string }
type hit struct {
	field, s     string
	lo, hi, cost int
	reason       string
	phonetic     bool
} // lo,hi are byte offsets internally
type matcher func(string) (hit, bool)

func (h hit) annotate(out Doc) {
	if h.reason == "" {
		return
	}
	offset := utf8.RuneCountInString(h.s[:h.lo])
	start, end := h.lo, h.hi
	for n := 0; start > 0 && n < 28; n++ {
		_, size := utf8.DecodeLastRuneInString(h.s[:start])
		start -= size
	}
	for n := 0; end < len(h.s) && n < 42; n++ {
		_, size := utf8.DecodeRuneInString(h.s[end:])
		end += size
	}
	prefix, suffix := "", ""
	if start > 0 {
		prefix = "…"
	}
	if end < len(h.s) {
		suffix = "…"
	}
	out["field"] = h.field
	out["reason"] = h.reason
	out["offset"] = offset
	out["length"] = utf8.RuneCountInString(h.s[h.lo:h.hi])
	out["excerpt"] = prefix + short(h.s[start:end], 152) + suffix
	out["match"] = short(h.s[h.lo:h.hi], 72)
	if h.reason == "$fuzzy" {
		out["edits"] = h.cost
		if h.phonetic {
			out["phonetic"] = true
		}
	}
}
func short(s string, n int) string {
	for j := range s {
		if n == 0 {
			return s[:j] + "…"
		}
		n--
	}
	return s
}
func leaves(a []leaf, p string, v any) []leaf {
	switch x := v.(type) {
	case string:
		a = append(a, leaf{p, x})
	case Doc:
		for _, k := range keys(x) {
			a = leaves(a, pathJoin(p, k), x[k])
		}
	case []any:
		for j, u := range x {
			a = leaves(a, pathJoin(p, strconv.Itoa(j)), u)
		}
	}
	return a
}
func searchLeaves(r *record, c Collection) []leaf {
	var a []leaf
	for _, k := range keys(r.data) {
		if k != c.IDField && k != c.RefsField && k != c.ParentField {
			a = leaves(a, k, r.data[k])
		}
	}
	for _, k := range keys(r.inherited) {
		a = leaves(a, k, r.inherited[k])
	}
	return a
}
func literal(op, needle string) matcher {
	return func(s string) (hit, bool) {
		pos := -1
		switch op {
		case "$startsWith":
			if strings.HasPrefix(s, needle) {
				pos = 0
			}
		case "$endsWith":
			if strings.HasSuffix(s, needle) {
				pos = len(s) - len(needle)
			}
		case "$eq":
			if s == needle {
				pos = 0
			}
		default:
			pos = strings.Index(s, needle)
		}
		if pos < 0 {
			return hit{}, false
		}
		return hit{s: s, lo: pos, hi: pos + len(needle), reason: op}, true
	}
}
func pattern(op string, arg any) (matcher, error) {
	if op == "$fuzzy" {
		term := str(arg)
		budget := 1
		mode := "edit"
		if o, ok := arg.(Doc); ok {
			for k := range o {
				if k != "value" && k != "maxEdits" && k != "mode" {
					return nil, fmt.Errorf("unknown $fuzzy option %q", k)
				}
			}
			term = str(o["value"])
			if v, ok := o["mode"]; ok {
				mode = str(v)
			}
			if x, ok := o["maxEdits"]; ok {
				n, _ := x.(json.Number)
				var e error
				budget, e = strconv.Atoi(n.String())
				if e != nil {
					return nil, errors.New("invalid maxEdits")
				}
			}
		}
		m := utf8.RuneCountInString(term)
		if m == 0 || m > 96 || budget < 0 || budget > 3 || budget >= m {
			return nil, errors.New("$fuzzy needs 1–96 characters and 0–3 maxEdits smaller than the term length")
		}
		switch mode {
		case "edit":
			return rankedFuzzy(term, budget), nil
		case "phonetic":
			return phonetic(term, budget), nil
		case "whole":
			return whole(term, budget), nil
		default:
			return nil, errors.New("unknown fuzzy mode: choose edit, phonetic or whole")
		}
	}
	s, ok := arg.(string)
	if !ok || s == "" || len(s) > 4096 {
		return nil, fmt.Errorf("%s requires a nonempty string of at most 4096 bytes", op)
	}
	if op != "$regex" && op != "$like" {
		return literal(op, s), nil
	}
	if op == "$like" {
		var b strings.Builder
		b.WriteString("(?s)^")
		escaped := false
		for _, r := range s {
			if escaped {
				b.WriteString(regexp.QuoteMeta(string(r)))
				escaped = false
				continue
			}
			switch r {
			case '\\':
				escaped = true
			case '*':
				b.WriteString(".*")
			case '?':
				b.WriteString(".")
			default:
				b.WriteString(regexp.QuoteMeta(string(r)))
			}
		}
		if escaped {
			return nil, errors.New("trailing escape in $like")
		}
		s = b.String() + "$"
	}
	re, e := regexp.Compile(s)
	if e != nil {
		return nil, e
	}
	return func(text string) (hit, bool) {
		span := re.FindStringIndex(text)
		if span == nil {
			return hit{}, false
		}
		return hit{s: text, lo: span[0], hi: span[1], reason: op}, true
	}, nil
}

// Levenshtein substring matching over Unicode code points. Column zero starts
// a fresh substring at every rune. Two rows keep memory independent of text
// length. For equal distances prefer spans closest to the supplied length.
func fuzzy(term string, budget int) matcher {
	q := []rune(term)
	m := len(q)
	type cell struct{ dist, start, chars int }
	return func(text string) (hit, bool) {
		if k := strings.Index(text, term); k >= 0 {
			return hit{s: text, lo: k, hi: k + len(term), reason: "$fuzzy"}, true
		}
		if budget == 0 {
			return hit{}, false
		}
		var a, b [97]cell
		prev, cur := &a, &b
		for i := 0; i <= m; i++ {
			prev[i].dist = i
		}
		best := hit{cost: budget + 1}
		delta := m + budget + 1
		for pos, r := range text {
			end := pos + utf8.RuneLen(r)
			cur[0] = cell{start: end}
			for j := 1; j <= m; j++ {
				sub := prev[j-1]
				sub.chars++
				if q[j-1] != r {
					sub.dist++
				}
				ins := prev[j]
				ins.dist++
				ins.chars++
				del := cur[j-1]
				del.dist++
				if ins.dist < sub.dist || ins.dist == sub.dist && abs(ins.chars-j) < abs(sub.chars-j) {
					sub = ins
				}
				if del.dist < sub.dist || del.dist == sub.dist && abs(del.chars-j) < abs(sub.chars-j) {
					sub = del
				}
				cur[j] = sub
			}
			c := cur[m]
			diff := abs(c.chars - m)
			if c.dist <= budget && (c.dist < best.cost || c.dist == best.cost && diff < delta) {
				best = hit{s: text, lo: c.start, hi: end, cost: c.dist, reason: "$fuzzy"}
				delta = diff
			}
			prev, cur = cur, prev
		}
		return best, best.cost <= budget
	}
}
func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

type searchPlan struct{ all, any, exclude [][]matcher }

func compileSearch(arg any, c Config) (*searchPlan, error) {
	if arg == nil {
		return nil, nil
	}
	if s, ok := arg.(string); ok {
		arg = Doc{"any": []any{s}}
	}
	o, ok := arg.(Doc)
	if !ok {
		return nil, errors.New("$search must be a term or an object")
	}
	plan := &searchPlan{}
	expand := false
	if x, present := o["synonyms"]; present {
		if expand, ok = x.(bool); !ok {
			return nil, errors.New("synonyms must be boolean")
		}
	}
	for _, k := range keys(o) {
		switch k {
		case "synonyms":
			continue
		case "$fuzzy", "$regex", "$like":
			m, e := pattern(k, o[k])
			if e != nil {
				return nil, e
			}
			plan.all = append(plan.all, []matcher{m})
			continue
		case "all", "any", "exclude":
		default:
			return nil, fmt.Errorf("unknown $search option %q", k)
		}
		a, ok := o[k].([]any)
		if !ok || len(a) == 0 || len(a) > 128 {
			return nil, fmt.Errorf("$search.%s needs 1–128 terms", k)
		}
		for _, v := range a {
			term := str(v)
			m, e := pattern("$search", term)
			if e != nil {
				return nil, e
			}
			group := []matcher{m}
			if expand {
				for _, s := range c.Synonyms[term] {
					group = append(group, literal("synonym", s))
				}
			}
			switch k {
			case "all":
				plan.all = append(plan.all, group)
			case "any":
				plan.any = append(plan.any, group)
			case "exclude":
				plan.exclude = append(plan.exclude, group)
			}
		}
	}
	if len(plan.any)+len(plan.all) == 0 {
		return nil, errors.New("$search needs a positive term")
	}
	return plan, nil
}
func (p *searchPlan) match(a []leaf) (hit, bool) {
	if p == nil {
		return hit{}, true
	}
	find := func(group []matcher) (hit, bool) {
		var best hit
		for _, m := range group {
			for _, l := range a {
				if h, ok := m(l.s); ok {
					h.field = l.path
					if h.cost == 0 {
						return h, true
					}
					if best.reason == "" || better(h, best) {
						best = h
					}
				}
			}
		}
		return best, best.reason != ""
	}
	for _, g := range p.exclude {
		if _, ok := find(g); ok {
			return hit{}, false
		}
	}
	var selected hit
	for _, g := range p.all {
		h, ok := find(g)
		if !ok {
			return hit{}, false
		}
		if selected.reason == "" {
			selected = h
		}
	}
	if len(p.any) > 0 {
		for _, g := range p.any {
			if h, ok := find(g); ok {
				if selected.reason != "" {
					return selected, true
				}
				return h, true
			}
		}
		return hit{}, false
	}
	return selected, true
}

func better(h, best hit) bool {
	return h.cost < best.cost || h.cost == best.cost && h.phonetic && !best.phonetic
}

// Phonetic mode permits only same-syllable Han substitutions, without
// inserting/deleting characters, dropping punctuation, or changing Latin text.
// Pronunciation cache is scoped to one compiled request.
func phonetic(term string, budget int) matcher {
	q := []rune(term)
	cache := map[rune][]string{}
	sounds := func(r rune) []string {
		if !unicode.Is(unicode.Han, r) {
			return nil
		}
		if existing, ok := cache[r]; ok {
			return existing
		}
		list := pinyin.SinglePinyin(r, pinyin.Args{Style: pinyin.Normal, Heteronym: true})
		cache[r] = list
		return list
	}
	alike := func(a, b rune) bool {
		if !unicode.Is(unicode.Han, a) || !unicode.Is(unicode.Han, b) {
			return false
		}
		for _, s := range sounds(a) {
			if slices.Contains(sounds(b), s) {
				return true
			}
		}
		return false
	}
	return func(text string) (hit, bool) {
		if at := strings.Index(text, term); at >= 0 {
			return hit{s: text, lo: at, hi: at + len(term), reason: "$fuzzy"}, true
		}
		if budget == 0 {
			return hit{}, false
		}
		best := hit{cost: budget + 1}
		for pos := range text {
			edits, end := 0, pos
			for _, r := range q {
				if end == len(text) {
					return best, best.cost <= budget
				}
				ch, width := utf8.DecodeRuneInString(text[end:])
				end += width
				if r != ch {
					edits++
					if edits >= best.cost || !alike(ch, r) {
						edits = budget + 1
						break
					}
				}
			}
			if edits < best.cost {
				best = hit{s: text, lo: pos, hi: end, reason: "$fuzzy", cost: edits, phonetic: true}
				if edits == 1 {
					return best, true
				}
			}
		}
		return best, best.cost <= budget
	}
}
func rankedFuzzy(term string, budget int) matcher {
	byEdit := fuzzy(term, budget)
	bySound := phonetic(term, budget)
	return func(text string) (hit, bool) {
		h, ok := byEdit(text)
		if ok && h.cost > 0 {
			if ph, found := bySound(text); found && ph.cost == h.cost {
				return ph, true
			}
		}
		return h, ok
	}
}
func whole(term string, budget int) matcher {
	q := []rune(term)
	return func(text string) (hit, bool) {
		m := len(q)
		if abs(utf8.RuneCountInString(text)-m) > budget {
			return hit{}, false
		}
		var row [97]int
		for j := 0; j <= m; j++ {
			row[j] = j
		}
		for _, r := range text {
			left := row[0]
			row[0]++
			for j := 1; j <= m; j++ {
				change := 0
				if q[j-1] != r {
					change = 1
				}
				old := row[j]
				row[j] = min(row[j-1]+1, old+1, left+change)
				left = old
			}
		}
		return hit{s: text, lo: 0, hi: len(text), cost: row[m], reason: "$fuzzy"}, row[m] <= budget
	}
}
