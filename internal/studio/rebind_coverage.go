package studio

import (
	"maps"
	"slices"
	"unicode/utf8"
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

func cueChannel(kind string) string {
	switch kind {
	case "subtitle":
		return "subtitles"
	case "dialogue", "sound", "narration":
		return "audio"
	}
	return ""
}

// Measure the shots at their own read position against the pinned episode,
// including blocks without references. Inline cue text claims no coverage.
func (s *session) boardCoverage(board *Object, at int, basis *Basis) map[string]*blockCoverage {
	return measureCoverage(s.shotsAt(board, at), s.basisIndex(basis, false))
}

func (s *session) shotsAt(board *Object, at int) []*Object {
	shots := make([]*Object, len(board.Children))
	for i, id := range board.Children {
		shots[i] = s.get(id, at)
	}
	return shots
}

func measureCoverage(shots []*Object, index map[string]*Object) map[string]*blockCoverage {
	blocks := map[string]*blockCoverage{}
	for key, obj := range index {
		if obj.Kind == "block" {
			blocks[key] = &blockCoverage{channel: cueChannel(str(obj.Fields, "kind")), length: utf8.RuneCountInString(str(obj.Fields, "text"))}
		}
	}
	for i, shot := range shots {
		fields := shot.Fields
		for _, key := range as[[]string](fields["sources"]) {
			blocks[key].mark(i + 1)
		}
		for _, channel := range []string{"audio", "subtitles"} {
			for _, cue := range as[[]M](fields[channel]) {
				key := str(cue, "use")
				if key == "" {
					continue
				}
				b := blocks[key]
				b.mark(i + 1)
				if b.lastShot != i+1 {
					b.cueShots = append(b.cueShots, i+1)
				}
				if b.delta == nil {
					b.delta = map[int]int{}
				}
				start, end := 0, b.length
				if span := as[[]int](cue["span"]); span != nil {
					start, end = span[0], span[1]
				}
				// Traverse the actual cut, including repeated cues in a single
				// shot. Sorting the interval boundaries below loses this order.
				if start < b.lastStart {
					b.reversals = append(b.reversals, M{"key": key, "issue": "outOfOrder", "channel": channel,
						"previousShot": b.lastShot, "previousStart": b.lastStart, "shot": i + 1, "span": []int{start, end}})
				}
				b.lastShot, b.lastStart = i+1, start
				b.delta[start]++
				b.delta[end]--
			}
		}
	}
	return blocks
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

// Referencing a dialogue block as a visual source does not render any sound.
func (b *blockCoverage) issues(key string) []M {
	switch {
	case len(b.shots) == 0:
		return []M{{"key": key, "issue": "unused"}}
	case b.channel == "":
		return nil
	case b.delta == nil:
		return []M{{"key": key, "issue": "missingCue", "channel": b.channel}}
	default:
		return b.cueIssues(key)
	}
}

func (s *session) coverageChanges(board *Object, oldBasis *Basis) []M {
	before := s.boardCoverage(s.get(board.ID, s.at), s.at, oldBasis)
	after := s.boardCoverage(board, s.seq, board.Basis)
	changes := []M{}
	for _, key := range slices.Sorted(maps.Keys(after)) {
		old, cur := before[key], after[key]
		if old != nil && len(old.shots) > 0 && len(cur.shots) == 0 {
			changes = append(changes, M{"key": key, "issue": "lostReference"})
			continue
		}
		issues := cur.issues(key)
		if len(issues) == 0 {
			continue
		}
		previous := map[string]bool{}
		if old != nil {
			for _, issue := range old.issues(key) {
				previous[enc(issue)] = true
			}
		}
		for _, issue := range issues {
			if !previous[enc(issue)] {
				changes = append(changes, issue)
			}
		}
	}
	return changes
}

// Delivery checks the final cut, even if a gap was introduced by a separate edit.
func (s *session) deliveryCoverage(board *Object, at, episode int) []M {
	blocks := s.boardCoverage(board, at, board.Basis)
	var rows []M
	for _, key := range slices.Sorted(maps.Keys(blocks)) {
		b := blocks[key]
		for _, issue := range b.issues(key) {
			issue["episode"] = episode
			if len(b.shots) > 0 {
				issue["shots"] = b.shots
			}
			rows = append(rows, issue)
		}
	}
	return rows
}
