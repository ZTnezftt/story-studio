package docdb

import (
	"encoding/json"
	"strings"
)

// Metadata is sufficient for graph traversal. Keep the immutable source bytes
// with the reader's view, and decode full evidence only for explicit Basis.
type snapshotMeta struct {
	Target, Collection, Scope string
	Current                   bool
}

func decodeSnapshot(raw []byte) (snapshot, bool) {
	n, e := parse(raw, false)
	if e != nil {
		return snapshot{}, false
	}
	m, _ := n.v.(Doc)
	data, _ := m["data"].(Doc)
	v := snapshot{Target: str(m["target"]), Collection: str(m["collection"]), Scope: str(m["scope"]), Data: data, Schema: m["schema"]}
	return v, v.Target != "" && v.Collection != "" && v.Scope != "" && v.Data != nil
}
func (i *index) evidence(key string) (snapshot, bool) {
	if _, ok := i.snapshots[key]; !ok {
		return snapshot{}, false
	}
	if i.readDir != "" {
		return i.readEvidence(key)
	}
	return decodeSnapshot(i.files[snapshotDir+key+".json"])
}
func (i *index) inspectEvidence(prior *index, names []string, load *readBatch) {
	meta := make([]snapshotMeta, len(names))
	keyFor := func(path string) string { return strings.TrimSuffix(strings.TrimPrefix(path, snapshotDir), ".json") }
	parallel(len(names), func(j int) {
		p := names[j]
		key := keyFor(p)
		raw, reuse := load.read(i.files, p, prior)
		if reuse {
			if old, ok := prior.snapshots[key]; ok && prior.objects[old.Target] == i.objects[old.Target] {
				meta[j] = old
				return
			}
		}
		if digest(raw) != key {
			return
		}
		v, ok := decodeSnapshot(raw)
		if !ok {
			return
		}
		current := false
		if t := i.objects[v.Target]; t != nil {
			current = sameSource(v.Data, t.data, i.cfg.Collections[t.col].RefsField)
		}
		meta[j] = snapshotMeta{v.Target, v.Collection, v.Scope, current}
	})
	for j, p := range names {
		if meta[j].Target == "" {
			i.diagnose(Diagnostic{"snapshot", p, "", "", "unreadable or modified reference snapshot"})
		} else {
			i.snapshots[keyFor(p)] = meta[j]
		}
	}
}

// Avoid one large Go map per stored reference. The less common attributes
// remain ordinary JSON values, including large numbers and extension fields.
type attribute struct {
	name  string
	value any
}
type reference struct {
	Kind, To, Basis string
	extra           []attribute
}
type refList []reference

func packRefs(a []any) refList {
	out := make(refList, len(a))
	for j, item := range a {
		m := item.(Doc)
		row := reference{Kind: str(m["kind"]), To: str(m["target"]), Basis: str(m["basis"])}
		if n := len(m) - 2; n > 0 {
			if row.Basis != "" {
				n--
			}
			row.extra = make([]attribute, 0, n)
			for k, v := range m {
				if k != "kind" && k != "target" && k != "basis" {
					row.extra = append(row.extra, attribute{k, v})
				}
			}
		}
		out[j] = row
	}
	return out
}
func (a refList) unpack() []any {
	rows := make([]any, len(a))
	for j, x := range a {
		m := Doc{"kind": x.Kind, "target": x.To}
		if x.Basis != "" {
			m["basis"] = x.Basis
		}
		for _, f := range x.extra {
			m[f.name] = f.value
		}
		rows[j] = m
	}
	return rows
}
func (a refList) MarshalJSON() ([]byte, error) { return json.Marshal(a.unpack()) }
func refsArray(v any) ([]any, bool) {
	if a, ok := v.(refList); ok {
		return a.unpack(), true
	}
	a, ok := v.([]any)
	return a, ok
}
