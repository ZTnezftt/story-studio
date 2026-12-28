// Package docdb provides local, file-backed document collections. All indexes are
// discardable. Read operations never alter a document or its formal Git baseline.
package docdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Doc = map[string]any

var (
	ErrConflict      = errors.New("conflict: content changed")
	ErrBusy          = errors.New("busy: another writer holds the project")
	ErrPending       = errors.New("recovery required")
	ErrNotFound      = errors.New("not found")
	ErrInvalidCursor = errors.New("cursor expired or does not match this request")
	ErrUnavailable   = errors.New("index unavailable: refresh required")
)

func digest(b []byte) string { d := sha256.Sum256(b); return hex.EncodeToString(d[:]) }
func encoded(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
func pretty(v any) []byte                 { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }
func keys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
func str(v any) string                    { s, _ := v.(string); return s }
func clone(v any) any {
	switch x := v.(type) {
	case refList:
		return clone(x.unpack())
	case Doc:
		m := make(Doc, len(x))
		for k, t := range x {
			m[k] = clone(t)
		}
		return m
	case []any:
		a := make([]any, len(x))
		for i, t := range x {
			a[i] = clone(t)
		}
		return a
	}
	return v
}
func pathJoin(p, k string) string {
	if p == "" {
		return k
	}
	return p + "." + k
}
func pointer(p []string) string {
	var b strings.Builder
	for _, s := range p {
		b.WriteByte('/')
		b.WriteString(strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1"))
	}
	return b.String()
}
func childPath(p []string, s string) []string { return append(p[:len(p):len(p)], s) }
func lookup(v any, p []string) (any, bool) {
	for _, s := range p {
		switch x := v.(type) {
		case Doc:
			var ok bool
			v, ok = x[s]
			if !ok {
				return nil, false
			}
		case []any:
			n, e := strconv.Atoi(s)
			if e != nil || n < 0 || n >= len(x) {
				return nil, false
			}
			v = x[n]
		default:
			return nil, false
		}
	}
	return v, true
}

func cmpNumber(a, b json.Number) int {
	if a == b {
		return 0
	}
	ai, e1 := a.Int64()
	bi, e2 := b.Int64()
	if e1 == nil && e2 == nil {
		if ai < bi {
			return -1
		}
		if ai > bi {
			return 1
		}
		return 0
	}
	// Decimal comparison without losing large integral IDs to float64.
	ax, _ := new(big.Rat).SetString(a.String())
	bx, _ := new(big.Rat).SetString(b.String())
	if ax == nil || bx == nil {
		return strings.Compare(string(a), string(b))
	}
	return ax.Cmp(bx)
}
func same(a, b any) bool {
	if v, ok := a.(refList); ok {
		a = v.unpack()
	}
	if v, ok := b.(refList); ok {
		b = v.unpack()
	}
	switch v := a.(type) {
	case json.Number:
		n, ok := b.(json.Number)
		return ok && cmpNumber(v, n) == 0
	case Doc:
		w, ok := b.(Doc)
		if !ok || len(v) != len(w) {
			return false
		}
		for k, x := range v {
			y, ok := w[k]
			if !ok || !same(x, y) {
				return false
			}
		}
		return true
	case []any:
		w, ok := b.([]any)
		return ok && slices.EqualFunc(v, w, same)
	default:
		return a == b
	}
}

// Decode rejects duplicate JSON keys, trailing input, malformed UTF-8 and
// unknown fields in typed request/config envelopes. User JSON itself is open.
func Decode(b []byte, v any) error {
	if _, e := parse(b, false); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	d.DisallowUnknownFields()
	return d.Decode(v)
}

type member struct {
	key   string
	start int
	n     *node
}
type node struct {
	v          any
	start, end int
	members    []member
}
type parser struct {
	d     *json.Decoder
	b     []byte
	spans bool
}

func parse(b []byte, spans bool) (*node, error) {
	if !utf8.Valid(b) {
		return nil, errors.New("invalid UTF-8")
	}
	p := parser{json.NewDecoder(bytes.NewReader(b)), b, spans}
	p.d.UseNumber()
	n, e := p.value(0)
	if e == nil {
		if _, err := p.d.Token(); err != io.EOF {
			e = errors.New("unexpected trailing input")
		}
	}
	if e != nil {
		return nil, fmt.Errorf("JSON near byte %d: %w", p.d.InputOffset(), e)
	}
	return n, nil
}
func (p *parser) start() int {
	i := int(p.d.InputOffset())
	for i < len(p.b) && bytes.IndexByte([]byte(" \t\r\n,:"), p.b[i]) >= 0 {
		i++
	}
	return i
}
func (p *parser) value(depth int) (*node, error) {
	if depth > 192 {
		return nil, errors.New("maximum nesting exceeded")
	}
	n := new(node)
	if p.spans {
		n.start = p.start()
	}
	t, e := p.d.Token()
	if e != nil {
		return nil, e
	}
	switch t {
	case json.Delim('{'):
		m := Doc{}
		for p.d.More() {
			start := 0
			if p.spans {
				start = p.start()
			}
			k, e := p.d.Token()
			if e != nil {
				return nil, e
			}
			s, ok := k.(string)
			if !ok {
				return nil, errors.New("expected object key")
			}
			if _, ok = m[s]; ok {
				return nil, fmt.Errorf("duplicate key %q", s)
			}
			x, e := p.value(depth + 1)
			if e != nil {
				return nil, e
			}
			m[s] = x.v
			if p.spans {
				n.members = append(n.members, member{s, start, x})
			}
		}
		n.v = m
		_, e = p.d.Token()
	case json.Delim('['):
		a := []any{}
		for p.d.More() {
			x, e := p.value(depth + 1)
			if e != nil {
				return nil, e
			}
			if p.spans {
				n.members = append(n.members, member{strconv.Itoa(len(a)), x.start, x})
			}
			a = append(a, x.v)
		}
		n.v = a
		_, e = p.d.Token()
	default:
		n.v = t
	}
	if p.spans {
		n.end = int(p.d.InputOffset())
	}
	return n, e
}
func (n *node) get(p []string) *node {
	for _, k := range p {
		var sub *node
		for _, m := range n.members {
			if m.key == k {
				sub = m.n
				break
			}
		}
		n = sub
		if n == nil {
			break
		}
	}
	return n
}
func splice(b []byte, start, end int, part []byte) []byte {
	out := make([]byte, 0, len(b)-end+start+len(part))
	out = append(out, b[:start]...)
	out = append(out, part...)
	return append(out, b[end:]...)
}
func (n *node) replace(b []byte, value any) []byte { return splice(b, n.start, n.end, encoded(value)) }
func (n *node) remove(b []byte, i int) []byte {
	start, end := n.members[i].start, n.members[i].n.end
	if i > 0 {
		start = n.members[i-1].n.end
	} else if len(n.members) > 1 {
		end = n.members[1].start
	}
	return splice(b, start, end, nil)
}
func (n *node) insertRaw(b []byte, i int, raw []byte) []byte {
	if i < len(n.members) {
		pos := n.members[i].start
		return splice(b, pos, pos, append(slices.Clone(raw), ',', ' '))
	}
	pos := n.start + 1
	if i > 0 {
		pos = n.members[i-1].n.end
		raw = append([]byte(", "), raw...)
	}
	return splice(b, pos, pos, raw)
}

// Patch just the selected span. Formatting, extension fields and numeric
// lexemes of neighboring objects are not rewritten by a one-field edit.
func patch(b []byte, p []string, v any, unset bool) ([]byte, error) {
	root, e := parse(b, true)
	if e != nil {
		return nil, e
	}
	if len(p) == 0 {
		return nil, errors.New("empty patch path")
	}
	n := root
	for i, k := range p {
		sub := n.get([]string{k})
		if sub == nil {
			if unset {
				return nil, fmt.Errorf("field %q missing", k)
			}
			if _, ok := n.v.(Doc); !ok {
				return nil, fmt.Errorf("not an object at %s", pointer(p[:i]))
			}
			for j := len(p) - 1; j > i; j-- {
				v = Doc{p[j]: v}
			}
			part := append(encoded(k), ':', ' ')
			part = append(part, encoded(v)...)
			return n.insertRaw(b, len(n.members), part), nil
		}
		if i == len(p)-1 {
			if unset {
				if _, ok := n.v.(Doc); !ok {
					return nil, errors.New("unset requires object field")
				}
				for j, m := range n.members {
					if m.key == k {
						return n.remove(b, j), nil
					}
				}
			}
			return sub.replace(b, v), nil
		}
		n = sub
	}
	return nil, errors.New("invalid patch")
}
