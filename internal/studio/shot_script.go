package studio

import (
	"maps"
	"slices"
	"unicode"
)

// The lookup by key is local to one verified episode checkout. Cross-cut
// comparisons use IDs. Script order also matters when no text changed.
type shotScript struct {
	byKey, byID map[string]*Object
	ordered     []*Object
	context     M
}

func (s *session) shotScript(b *Basis) *shotScript {
	x := &shotScript{byKey: s.basisIndex(b, false), byID: map[string]*Object{}}
	for _, n := range x.byKey {
		x.byID[n.ID] = n
	}
	var visit func(string)
	visit = func(id string) {
		n := x.byID[id]
		checkArchive(n != nil, "missing script member "+id)
		x.ordered = append(x.ordered, n)
		for _, cid := range n.Children {
			visit(cid)
		}
	}
	visit(b.Target)
	x.context = s.episodeContext(x.ordered[0], b.At)
	return x
}

func (x *shotScript) describe(n *Object, detail bool) M {
	if n == nil {
		return nil
	}
	row := M{"id": n.ID, "key": n.Key, "type": n.Kind, "version": n.Version}
	if n.Kind == "block" {
		row["kind"] = n.Fields["kind"]
		row["scene"] = x.byID[n.Parent].Key
	}
	if detail {
		maps.Copy(row, n.Fields)
	}
	return row
}

func (x *shotScript) order(n *Object) []string {
	keys := []string{}
	for _, id := range n.Children {
		keys = append(keys, x.byID[id].Key)
	}
	return keys
}

// Include unreferenced or newly inserted material, and changes affecting
// just the parent order. Never rewrite an old cue using the newer script.
func scriptDelta(left, right *shotScript, detail bool) ([]M, map[string]bool) {
	rows, changed := []M{}, map[string]bool{}
	if left == nil || left == right {
		return rows, changed
	}
	if enc(left.context) != enc(right.context) {
		row := M{"type": "screenplay", "changedFields": slices.Sorted(maps.Keys(changedFields(left.context, right.context)))}
		if detail {
			row["before"], row["after"] = left.context, right.context
		}
		rows = append(rows, row)
	}
	for _, n := range append(slices.Clone(right.ordered), left.ordered...) {
		a, b := left.byID[n.ID], right.byID[n.ID]
		if changed[n.ID] || a != nil && b != nil && a.Version == b.Version {
			continue
		}
		changed[n.ID] = true
		row := M{"key": n.Key, "type": n.Kind, "before": left.describe(a, detail), "after": right.describe(b, detail)}
		if a != nil && b != nil && !slices.Equal(a.Children, b.Children) {
			row["beforeOrder"], row["afterOrder"] = left.order(a), right.order(b)
		}
		rows = append(rows, row)
	}
	return rows, changed
}

func usesChanged(o *Object, changes map[string]bool) bool {
	if o != nil {
		for _, ref := range o.Refs {
			if changes[ref.Target] {
				return true
			}
		}
	}
	return false
}

func spokenBlock(kind string) bool {
	return kind == "dialogue" || kind == "narration"
}

func SpokenLength(text string) int {
	count := 0
	for _, ch := range text {
		if unicode.IsLetter(ch) || unicode.IsNumber(ch) {
			count++
		}
	}
	return count
}

// Count content, never punctuation, speaker names, actions or a
// characters-per-second estimate. Worktree queries may see unvalidated data.
func spokenChars(collection string, fields M) int {
	if collection == "blocks" {
		if spokenBlock(str(fields, "kind")) {
			return SpokenLength(str(fields, "text"))
		}
		return 0
	}
	total := 0
	switch cues := fields["audio"].(type) {
	case []any:
		for _, v := range cues {
			cue, _ := v.(M)
			total += SpokenLength(str(cue, "text"))
		}
	case []M:
		for _, cue := range cues {
			total += SpokenLength(str(cue, "text"))
		}
	}
	return total
}

func shotRow(o *Object, number int) M {
	row := maps.Clone(o.Fields)
	row["id"], row["key"], row["number"], row["version"], row["commit"] = o.ID, o.Key, number, o.Version, o.Commit
	row["refs"] = o.Refs
	if row["audio"] != nil {
		row["audio"] = as[[]M](row["audio"])
	}
	row["spokenChars"] = spokenChars("shots", row)
	return row
}
