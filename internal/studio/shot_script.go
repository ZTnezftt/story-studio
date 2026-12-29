package studio

import (
	"maps"
	"math"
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

func spokenLength(text string) int {
	count := 0
	for _, ch := range text {
		if unicode.IsLetter(ch) || unicode.IsNumber(ch) {
			count++
		}
	}
	return count
}

// Expand cues before counting. Inline sound descriptions have no declared
// speaker or category. Preserve them without guessing a reading duration.
func (x *shotScript) shot(o *Object, number int, rate float64) M {
	row := maps.Clone(o.Fields)
	row["id"], row["key"], row["number"], row["version"], row["commit"] = o.ID, o.Key, number, o.Version, o.Commit
	row["refs"] = o.Refs
	spoken := 0
	for _, channel := range []string{"audio", "subtitles"} {
		cues := as[[]M](o.Fields[channel])
		if len(cues) == 0 {
			continue
		}
		for _, cue := range cues {
			if key := str(cue, "use"); key != "" {
				block := lookup(x.byKey, key, "block")
				text := cueText(cue, block.Fields)
				cue["text"], cue["version"] = text, block.Version
				for _, k := range []string{"kind", "speaker", "delivery", "tone"} {
					if v, ok := block.Fields[k]; ok {
						cue[k] = v
					}
				}
				if cue["kind"] == "dialogue" || cue["kind"] == "narration" {
					spoken += spokenLength(text)
				}
			}
		}
		row[channel] = cues
	}
	row["spokenChars"] = spoken
	if rate > 0 {
		estimate := math.Ceil(float64(spoken) * 1000 / rate)
		ensure(estimate <= 9007199254740991, "charsPerSecond too small for an estimate")
		row["readMs"] = int(estimate)
	}
	return row
}
