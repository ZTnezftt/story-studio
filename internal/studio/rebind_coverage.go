package studio

import (
	"maps"
	"slices"
	"unicode/utf8"
)

type blockCoverage struct {
	used   bool
	length int
	// Changes in the number of active cues at each Unicode offset.
	delta map[int]int
}

// Measure the shots at their own read position against the pinned episode,
// including blocks without references. Inline cue text claims no coverage.
func (s *session) boardCoverage(board *Object, at int, basis *Basis) map[string]*blockCoverage {
	blocks := map[string]*blockCoverage{}
	for key, obj := range s.basisIndex(basis, false) {
		if obj.Kind == "block" {
			blocks[key] = &blockCoverage{length: utf8.RuneCountInString(str(obj.Fields, "text"))}
		}
	}
	for _, id := range board.Children {
		fields := s.get(id, at).Fields
		for _, key := range as[[]string](fields["sources"]) {
			blocks[key].used = true
		}
		for _, channel := range []string{"audio", "subtitles"} {
			for _, cue := range as[[]M](fields[channel]) {
				key := str(cue, "use")
				if key == "" {
					continue
				}
				b := blocks[key]
				b.used = true
				if b.delta == nil {
					b.delta = map[int]int{}
				}
				start, end := 0, b.length
				if span := as[[]int](cue["span"]); span != nil {
					start, end = span[0], span[1]
				}
				b.delta[start]++
				b.delta[end]--
			}
		}
	}
	return blocks
}

// Only the number of uses of each character matters here. Cue order and
// fidelity to the meaning of the source still require editorial review.
func (b *blockCoverage) cueIssues(key string) []M {
	var issues []M
	start, active := 0, 0
	for _, pos := range slices.Sorted(maps.Keys(b.delta)) {
		next := active + b.delta[pos]
		// Keep a continuous overlap together even as its multiplicity changes.
		if min(active, 2) != min(next, 2) {
			if pos > start && active != 1 {
				issue := "gap"
				if active > 1 {
					issue = "overlap"
				}
				issues = append(issues, M{"key": key, "issue": issue, "span": []int{start, pos}})
			}
			start = pos
		}
		active = next
	}
	if start < b.length {
		issues = append(issues, M{"key": key, "issue": "gap", "span": []int{start, b.length}})
	}
	return issues
}

func (s *session) coverageChanges(board *Object, oldBasis *Basis) []M {
	before := s.boardCoverage(s.get(board.ID, s.at), s.at, oldBasis)
	after := s.boardCoverage(board, s.seq, board.Basis)
	changes := []M{}
	for _, key := range slices.Sorted(maps.Keys(after)) {
		old, cur := before[key], after[key]
		switch {
		case old == nil && !cur.used:
			changes = append(changes, M{"key": key, "issue": "unused"})
		case old != nil && old.used && !cur.used:
			changes = append(changes, M{"key": key, "issue": "lostReference"})
		case old != nil && old.delta != nil && len(old.cueIssues(key)) == 0:
			changes = append(changes, cur.cueIssues(key)...)
		}
	}
	return changes
}
