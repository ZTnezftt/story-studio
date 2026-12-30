package studio

import (
	"maps"
	"slices"
)

type blockCoverage struct {
	channel             string
	shots, cueShots     []int
	length              int
	lastShot, lastStart int
	reversals           []M
	// Changes in the number of active cues at each Unicode offset.
	delta map[int]int
}

func (b *blockCoverage) mark(shot int) {
	if n := len(b.shots); n == 0 || b.shots[n-1] != shot {
		b.shots = append(b.shots, shot)
	}
}

func (s *session) shotsAt(board *Object, at int) []*Object {
	shots := make([]*Object, len(board.Children))
	for i, id := range board.Children {
		shots[i] = s.get(id, at)
	}
	return shots
}

func (b *blockCoverage) add(span textPoint, n int) {
	b.mark(n)
	if b.lastShot != n {
		b.cueShots = append(b.cueShots, n)
	}
	if b.delta == nil {
		b.delta = map[int]int{}
	}
	if span.lo < b.lastStart {
		b.reversals = append(b.reversals, M{"key": span.key, "issue": "outOfOrder", "channel": "audio", "previousShot": b.lastShot, "previousStart": b.lastStart, "shot": n, "span": []int{span.lo, span.hi}})
	}
	b.lastShot, b.lastStart = n, span.lo
	b.delta[span.lo]++
	b.delta[span.hi]--
}

// Report missing/repeated characters separately from playback order.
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
	return append(issues, b.reversals...)
}

// A missing match is only a prompt to review. An action need not have
// a one-to-one representation, and a source link is not a spoken cue.
func (b *blockCoverage) issues(key string) []M {
	if b.channel == "" {
		return nil
	}
	if b.delta == nil {
		return []M{{"issue": "unmatchedDialogue", "key": key}}
	}
	return b.cueIssues(key)
}

func (s *session) boardReviewAt(board *Object, at int) *cutReview {
	x := s.shotScript(board.Basis)
	cut := x.reviewCut(board, s.shotsAt(board, at), 0)
	cut.issues = append(cut.issues, x.coverageIssues(cut.coverage, nil, map[string]int{})...)
	return cut
}

func coverageChanges(before, after *cutReview) []M {
	seen := map[string]bool{}
	for _, issue := range before.issues {
		seen[enc(issue)] = true
	}
	changes := []M{}
	for _, issue := range after.issues {
		if !seen[enc(issue)] {
			changes = append(changes, issue)
		}
	}
	return changes
}
