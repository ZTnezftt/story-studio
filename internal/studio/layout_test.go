package studio

import (
	"slices"
	"testing"
)

// Independently enumerate the old/new scene boundary, the order of the
// original members and the insertion point. A display shift is not a move.
func TestLayoutOrderAndSceneChanges(t *testing.T) {
	board := func(ids []string, boundary int) *Object {
		return &Object{Kind: "storyboard", Children: ids, Fields: M{"scenes": []M{
			{"key": "inside", "count": boundary}, {"key": "outside", "count": len(ids) - boundary},
		}}}
	}
	ids := []string{"a", "b", "c"}
	for original := 0; original <= len(ids); original++ {
		before := board(ids, original)
		for _, order := range [][]string{
			{"a", "b", "c"}, {"a", "c", "b"}, {"b", "a", "c"},
			{"b", "c", "a"}, {"c", "a", "b"}, {"c", "b", "a"},
		} {
			for insert := 0; insert <= len(order); insert++ {
				all := slices.Insert(slices.Clone(order), insert, "new")
				for boundary := 0; boundary <= len(all); boundary++ {
					after := board(all, boundary)
					changed, count := layoutChanges(before, after)
					changes := positions(before).compare(after)
					expected := 0
					for i, id := range ids {
						j := slices.Index(all, id)
						moved := order[i] != id || (i < original) != (j < boundary)
						if moved {
							expected++
						}
						c := changes[id]
						if c.moved() != moved || c.before.number != i+1 || c.after.number != j+1 || c.relative != slices.Index(order, id)+1 {
							t.Fatalf("boundaries %d -> %d, %v, %s: %+v", original, boundary, all, id, c)
						}
					}
					if changed == slices.Equal(order, ids) || count != expected || len(changes) != len(ids) {
						t.Fatalf("boundaries %d -> %d, %v: changed=%v count=%d want=%d", original, boundary, all, changed, count, expected)
					}
				}
			}
		}
	}
}

func TestTimingTotalsCompleteOnly(t *testing.T) {
	full := timingTotals{shots: 2, timed: 2, ms: 1234}.summary()
	missing := timingTotals{shots: 2, timed: 1, ms: 700}.summary()
	empty := timingTotals{}.summary()
	for _, unknown := range []M{nil, empty, missing} {
		for _, rows := range [][]M{{unknown, full}, {full, unknown}, {full, unknown, full}} {
			total, known := timingTotals{}, 0
			for _, row := range rows {
				total.addEpisode(row)
				known += integer(row, "knownDurationMs")
			}
			result := total.summary()
			if result["durationMs"] != nil || result["knownDurationMs"] != known {
				t.Fatalf("invalid duration for %v: %v", rows, result)
			}
		}
	}
	total := timingTotals{}
	total.addEpisode(full)
	total.addEpisode(full)
	if got := total.summary()["durationMs"]; got != 2468 {
		t.Fatal(got)
	}
}
