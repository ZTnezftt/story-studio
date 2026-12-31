package asset

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestPlanPreservesUnmanagedPins(t *testing.T) {
	id := asset("bag")
	other := M{"kind": "about", "target": "notes/source", "version": 2, "hash": "v2", "observedVersion": 3}
	source := M{"kind": "evidence", "target": "scene", "version": 1}
	old := M{"id": id, "version": 5, "hash": "old", "refs": []M{other, source}, "data": M{"name": "包"}}
	p := proposal{modified: set{}}
	p.put(id, data(old), []M{source}, old, nil, "")
	if len(p.edits) != 0 {
		t.Fatal("unchanged data must not cause an edit")
	}
	p.put(id, M{"name": "挎包"}, []M{source}, old, "old", "")
	got := rows(first(p.edits)["refs"])
	if !reflect.DeepEqual(got, []M{pick(other, "kind", "target", "version", "hash"), source}) {
		t.Fatal(got)
	}
}

func TestUsageBatchIsStrict(t *testing.T) {
	for _, batch := range []string{`[{"name":"one","name":"two"}]`, `[{"name":"x","session":"input"}]`, `[{"name":"x","op":"save"}]`} {
		reads := []string{}
		r, err := Run(func(op string, req M) M {
			reads = append(reads, op)
			return M{"ok": true, "data": M{"through": 1, "items": []M{}}}
		}, "uses", M{"batch": batch})
		if err == nil || r["code"] != "INVALID_REQUEST" || !slices.Equal(reads, []string{"brief", "catalog"}) {
			t.Fatal(batch, r, err, reads)
		}
	}
}
func TestDeepGraphAndNameIndex(t *testing.T) {
	ids := make([]int, 10000)
	edges := map[int][]int{}
	for i := range ids {
		ids[i] = len(ids) - i
		if ids[i] > 1 {
			edges[ids[i]] = []int{ids[i] - 1}
		}
	}
	if order := ordered(ids, edges); !slices.IsSorted(order) || len(order) != len(ids) {
		t.Fatal("wrong dependency order")
	}
	l := library{cards: index{}}
	for i, name := range []string{"Straße", "STRASSE", "室 内", "室内"} {
		k := asset(fmt.Sprintf("k%d", i))
		l.cards[k] = M{"data": M{"kind": "location", "name": name, "aliases": []string{name}}}
		l.cardIDs = append(l.cardIDs, k)
	}
	out := M{}
	l.locations(out, nil, false)
	if out["locationCandidateCount"] != 2 || len(rows(out["locationCandidates"])) != 2 {
		t.Fatal(out)
	}
}
