package docdb

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Pages are bounded in both rows and compact JSON bytes (including LF).
// Explicit single-record reads, raw text, and FullStatus opt out.
const (
	DefaultPageBytes = 24 << 10
	MaxPageBytes     = 1 << 20
	DefaultPageSize  = 40
)

var ErrPageTooSmall = errors.New("one row exceeds the page budget; raise maxBytes, narrow the projection or use an explicit detail read")

type PageOptions struct {
	Limit    int    `json:"limit,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
	MaxBytes int    `json:"maxBytes,omitempty"`
}

type ListPage[T any] struct {
	Total   int    `json:"total"`
	Items   []T    `json:"items"`
	HasMore bool   `json:"hasMore"`
	Next    string `json:"next,omitempty"`
}

func (o PageOptions) bounds(fallback int) (int, int, error) {
	n, b := o.Limit, o.MaxBytes
	if n == 0 {
		n = fallback
	}
	if b == 0 {
		b = DefaultPageBytes
	}
	if n < 1 || n > 500 {
		return 0, 0, errors.New("limit must be 1–500")
	}
	if b < 1024 || b > MaxPageBytes {
		return 0, 0, fmt.Errorf("maxBytes must be 1024–%d", MaxPageBytes)
	}
	return n, b, nil
}
func (o PageOptions) token(spec any) func(int) string {
	o.Cursor = ""
	// Bind the page size and the view as well as the endpoint/filters.
	seed := digest(encoded([]any{spec, o}))
	return func(n int) string {
		k := strconv.Itoa(n)
		return k + "." + digest([]byte(seed+"."+k))
	}
}
func pageStart(cursor string, total int, token func(int) string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	s, _, ok := strings.Cut(cursor, ".")
	n, e := strconv.Atoi(s)
	if !ok || e != nil || n <= 0 || n >= total || token(n) != cursor {
		return 0, ErrInvalidCursor
	}
	return n, nil
}
func section[T any](v []T, lo, hi int) []T {
	return v[min(lo, len(v)):min(hi, len(v)):min(hi, len(v))]
}

// Check the exact envelope including cursor, optional warnings and totals.
// Last pages may omit the cursor, so try the full candidate first.
func fitEnd(lo, hi, budget int, render func(int) any) (int, error) {
	fits := func(end int) bool { return len(encoded(render(end)))+1 <= budget }
	if fits(hi) {
		return hi, nil
	}
	a, b := lo, hi
	for a+1 < b {
		mid := a + (b-a)/2
		if fits(mid) {
			a = mid
		} else {
			b = mid
		}
	}
	if a == lo {
		return 0, ErrPageTooSmall
	}
	return a, nil
}
func listPage[T any](items []T, opts PageOptions, spec any) (ListPage[T], error) {
	var empty ListPage[T]
	limit, budget, err := opts.bounds(DefaultPageSize)
	if err != nil {
		return empty, err
	}
	token := opts.token(spec)
	lo, err := pageStart(opts.Cursor, len(items), token)
	if err != nil {
		return empty, err
	}
	at := func(n int) ListPage[T] {
		p := ListPage[T]{Total: len(items), Items: section(items, lo, n), HasMore: n < len(items)}
		if p.Items == nil {
			p.Items = []T{}
		}
		if p.HasMore {
			p.Next = token(n)
		}
		return p
	}
	end, err := fitEnd(lo, min(len(items), lo+limit), budget, func(n int) any { return at(n) })
	if err != nil {
		return empty, err
	}
	p := at(end)
	p.Items = append([]T{}, p.Items...)
	return p, nil
}

func countsPage(counts map[string]int, names []string, lo, hi int) map[string]int {
	out := map[string]int{}
	for _, k := range section(names, lo, hi) {
		out[k] = counts[k]
	}
	return out
}
func (r *Reader) StatsPage(opts PageOptions) (Stats, error) {
	all, e := r.fullStats()
	if e != nil {
		return Stats{}, e
	}
	limit, budget, e := opts.bounds(DefaultPageSize)
	if e != nil {
		return Stats{}, e
	}
	keys := keys(all.Collections)
	if opts.Cursor == "" && len(keys) <= limit && len(encoded(all))+1 <= budget {
		return all, nil
	}
	token := opts.token([]any{"stats", r.token()})
	lo, e := pageStart(opts.Cursor, len(keys), token)
	if e != nil {
		return Stats{}, e
	}
	at := func(n int) Stats {
		p := all
		p.Collections = countsPage(all.Collections, keys, lo, n)
		p.HasMore = n < len(keys)
		if p.HasMore {
			p.Next = token(n)
		}
		return p
	}
	end, e := fitEnd(lo, min(len(keys), lo+limit), budget, func(n int) any { return at(n) })
	if e != nil {
		return Stats{}, e
	}
	return at(end), nil
}
func (r *Reader) Stats() (Stats, error) { return r.StatsPage(PageOptions{}) }

// StatusPage pages staged paths, working paths, diagnostics and collection
// counts together. The totals always describe the complete project.
func (d *DB) StatusPage(opts PageOptions) (Status, error) {
	s, e := d.FullStatus()
	if e != nil {
		return Status{}, e
	}
	return statusPage(s, opts)
}
func (d *DB) Status() (Status, error) { return d.StatusPage(PageOptions{}) }

func statusPage(s Status, opts PageOptions) (Status, error) {
	limit, budget, e := opts.bounds(DefaultPageSize)
	if e != nil {
		return Status{}, e
	}
	names := keys(s.Collections)
	total := max(len(names), len(s.Git.Staged), len(s.Changes), len(s.Diagnostics))
	if opts.Cursor == "" && total <= limit && len(encoded(s))+1 <= budget {
		return s, nil
	}
	token := opts.token([]any{"status", s, s.fingerprint})
	lo, e := pageStart(opts.Cursor, total, token)
	if e != nil {
		return Status{}, e
	}
	at := func(n int) Status {
		p := s
		p.Collections = countsPage(s.Collections, names, lo, n)
		p.Changes = section(s.Changes, lo, n)
		p.Git.Staged = section(s.Git.Staged, lo, n)
		p.Diagnostics = section(s.Diagnostics, lo, n)
		p.HasMore = n < total
		p.Truncated = p.HasMore || lo > 0
		if p.HasMore {
			p.Next = token(n)
		}
		return p
	}
	end, e := fitEnd(lo, min(total, lo+limit), budget, func(n int) any { return at(n) })
	if e != nil {
		return Status{}, e
	}
	p := at(end)
	p.Git.Staged = append([]string(nil), p.Git.Staged...)
	p.Changes = append([]string{}, p.Changes...)
	p.Diagnostics = append([]Diagnostic{}, p.Diagnostics...)
	return p, nil
}
func (d *DB) VersionsPage(opts PageOptions) (ListPage[Version], error) {
	if _, _, err := opts.bounds(DefaultPageSize); err != nil {
		return ListPage[Version]{}, err
	}
	items, err := d.Versions()
	if err != nil {
		return ListPage[Version]{}, err
	}
	return listPage(items, opts, []any{"versions", items})
}
func (d *DB) HistoryPage(id string, opts PageOptions) (ListPage[HistoryItem], error) {
	if _, _, err := opts.bounds(DefaultPageSize); err != nil {
		return ListPage[HistoryItem]{}, err
	}
	items, err := d.History(id)
	if err != nil {
		return ListPage[HistoryItem]{}, err
	}
	return listPage(items, opts, []any{"history", id, items})
}
