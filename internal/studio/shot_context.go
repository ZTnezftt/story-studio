package studio

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

type shotReview struct {
	s                                        *session
	at, after, neighbors, targetMs           int
	compare, summary, outline, compareSpeech bool
	includeScript                            bool
	scripts                                  map[Basis]*shotScript
	focus, selection                         string
	related                                  map[string][]M
	terms                                    []string
}

type reviewBoard struct {
	board    *Object
	location M
}

func (s *session) shotContext(r M, at, limit int) M {
	q := &shotReview{s: s, at: at, after: integer(r, "after"), compare: r["after"] != nil,
		summary: r["summaryOnly"] == true, outline: r["outline"] == true, selection: str(r, "selection"), neighbors: 1,
		related: map[string][]M{}, scripts: map[Basis]*shotScript{}, includeScript: r["includeScript"] == true}
	speech := r["speechSummary"] == true
	if speech {
		ensure(!q.compare && !q.outline && r["neighbors"] == nil && (r["selection"] == nil || q.selection == "all"),
			"speechSummary requires whole boards without after, outline or neighbors")
		q.summary = true
	}
	if r["terms"] != nil {
		q.terms = as[[]string](r["terms"])
		ensure(!q.summary && len(q.terms) > 0, "terms require a nonempty list and a detailed view")
		seen := map[string]bool{}
		for _, term := range q.terms {
			ensure(strings.TrimSpace(term) != "" && !seen[term], "terms must be distinct and nonempty")
			seen[term] = true
		}
	}
	offset := integer(r, "offset")
	ensure(offset >= 0 && q.after >= 0 && q.after <= at, "expected offset >= 0 and 0 <= after <= at")
	if r["neighbors"] != nil {
		q.neighbors = integer(r, "neighbors")
	}
	ensure(q.neighbors >= 0 && q.neighbors <= 50, "neighbors must be 0..50")
	if r["selection"] == nil {
		q.selection = "all"
	}
	ensure(q.selection == "all" || q.selection == "affected" || q.selection == "changed" && q.compare,
		"selection must be all, affected, or changed with after")
	if r["targetMs"] != nil {
		q.targetMs = integer(r, "targetMs")
		ensure(q.targetMs > 0 && q.targetMs <= maxDurationMs, "targetMs must be a positive integer in the exact millisecond range")
	}
	out := M{"at": at, "selection": q.selection, "worktreePending": len(s.status()), "worktreeDiagnostics": len(s.view.Diagnostics())}
	if q.outline {
		ensure(!q.summary, "choose outline or summaryOnly")
		out["outline"] = true
	}
	if q.compare {
		out["after"] = q.after
	}
	if r["formalVersion"] != nil {
		out["formalVersion"] = r["formalVersion"]
	}
	boards := q.boards(r, out)
	if q.includeScript {
		ensure(q.outline && q.selection == "all" && q.focus == "", "includeScript requires outline of whole boards")
		out["includeScript"] = true
	}
	if speech {
		ensure(q.focus == "", "speechSummary requires a whole board, episode or screenplay")
		out["speechSummary"] = true
	}
	if r["compareSpeech"] == true {
		ensure(!q.summary && q.focus == "" && q.selection == "all", "compareSpeech compares complete boards. Use selection=all with details")
		q.compareSpeech = true
		out["compareSpeech"] = true
	}
	if len(q.terms) > 0 {
		out["terms"] = q.terms
	}
	out["boardCount"] = len(boards)
	boards = boards[min(offset, len(boards)):]
	if len(boards) > limit {
		next := maps.Clone(r)
		delete(next, "requestId")
		if next["formalVersion"] == nil {
			next["at"] = at
		}
		next["offset"], next["limit"] = offset+limit, limit
		out["next"] = next
		boards = boards[:limit]
	}
	if !q.summary && !q.outline {
		q.collectRelated(boards)
	}
	items, totals := []M{}, map[string]int{}
	for _, b := range boards {
		var item M
		if speech {
			item = q.speechSummary(b)
		} else {
			item = q.inspect(b)
		}
		items = append(items, item)
		for k, n := range item["counts"].(map[string]int) {
			totals[k] += n
		}
	}
	out["items"], out["pageCounts"] = items, totals
	return out
}

// Interval discovery includes script-only edits (even new blocks without
// users), restored boards, reordered roots and explicit edits to other shots.
// An episode with alternative boards has no implicit winner.
func (q *shotReview) boards(r, out M) []reviewBoard {
	s := q.s
	// An explicit set is also an explicit order. Do not inspect any other
	// cut, even one based on the same episode at the same save.
	if r["boardIds"] != nil {
		ensure(r["target"] == nil && r["formalVersion"] == nil && r["shotKey"] == nil && !q.compare,
			"boardIds cannot be combined with target, formalVersion, shotKey or after")
		ids := as[[]string](r["boardIds"])
		ensure(len(ids) > 0 && len(ids) <= 100, "supply 1..100 boardIds")
		seen := map[string]bool{}
		boards := make([]reviewBoard, 0, len(ids))
		for _, id := range ids {
			ensure(objectID(id) && !seen[id], "boardIds must contain distinct board IDs")
			seen[id] = true
			board := s.get(id, q.at)
			ensure(board.Kind == "storyboard", "boardIds must contain storyboard IDs")
			boards = append(boards, reviewBoard{board, s.episodeLocation(board.Basis.Target, q.at)})
		}
		return boards
	}
	var target *Object
	if r["target"] != nil {
		target = s.get(need(r, "target"), q.at)
		ensure(r["formalVersion"] == nil || target.Kind == "storyboard" || target.Kind == "shot", "formalVersion requires storyboard or shot")
		switch target.Kind {
		case "shot":
			ensure(q.selection == "all", "a shot target already selects the focus")
			q.focus = target.ID
			target = s.get(target.Root, q.at)
		case "storyboard", "episode", "screenplay":
		default:
			fail("INVALID_REQUEST", "target must be a shot, storyboard, episode or screenplay ID")
		}
	} else {
		ensure(q.compare || q.summary, "supply target, after, or summaryOnly=true")
	}
	if r["shotKey"] != nil {
		ensure(target != nil && target.Kind == "storyboard" && q.focus == "" && q.selection == "all" && !q.summary,
			"shotKey requires a storyboard target and the all selection with details")
		key := need(r, "shotKey")
		for _, id := range target.Children {
			if s.get(id, q.at).Key == key {
				q.focus = id
				break
			}
		}
		if q.focus == "" {
			fail("NOT_FOUND", "unknown shot key in this storyboard", key)
		}
	}
	touched := map[string]bool{}
	if target == nil && q.compare {
		for seq := q.after + 1; seq <= q.at; seq++ {
			for _, c := range s.log.events[seq].Changes {
				if c.After == 0 {
					continue
				}
				switch c.Kind {
				case "shot", "storyboard":
					touched[c.Root] = true
				case "screenplay":
					touched[c.ID] = true
				case "episode", "scene", "block":
					touched[s.ancestor(c.ID, "episode", seq)] = true
				}
			}
		}
	}
	result := []reviewBoard{}
	noBoard := map[string]bool{}
	for _, id := range s.log.order {
		rev := s.revision(id, q.at, 0)
		if rev == nil {
			continue
		}
		if rev.Kind == "episode" {
			if target == nil && (!q.compare || touched[id] || touched[rev.Parent]) || target != nil && target.ID == rev.Parent {
				noBoard[id] = true
			}
		}
		if rev.Kind != "storyboard" || target != nil && target.Kind == "storyboard" && id != target.ID {
			continue
		}
		board := s.get(id, q.at)
		ep := board.Basis.Target
		script := s.revision(ep, q.at, 0).Parent
		if target == nil {
			if q.compare && !touched[id] && !touched[ep] && !touched[script] {
				continue
			}
		} else if target.ID != id && target.ID != ep && target.ID != script {
			continue
		}
		location := s.episodeLocation(ep, q.at)
		if target == nil && q.compare {
			location["boardTouched"], location["scriptTouched"] = touched[id], touched[ep] || touched[script]
		}
		result = append(result, reviewBoard{board, location})
	}
	for _, b := range result {
		delete(noBoard, b.board.Basis.Target)
	}
	if len(noBoard) > 0 {
		out["episodesWithoutBoard"] = slices.Sorted(maps.Keys(noBoard))
	}
	if target != nil && target.Kind == "episode" {
		if len(result) == 0 {
			fail("NOT_FOUND", "episode has no saved storyboard at this point")
		}
		if len(result) > 1 {
			ids := []string{}
			for _, b := range result {
				ids = append(ids, b.board.ID)
			}
			fail("AMBIGUOUS", "specify a storyboard ID for this episode", M{"episode": target.ID, "boards": ids})
		}
	}
	slices.SortStableFunc(result, func(a, b reviewBoard) int {
		return cmp.Or(cmp.Compare(str(a.location, "screenplay"), str(b.location, "screenplay")),
			cmp.Compare(integer(a.location, "episodeNumber"), integer(b.location, "episodeNumber")))
	})
	return result
}

// Only explicitly linked public comments and shot assignments are included.
// A stale assignment identifies the exact shot revision it was made for.
func (q *shotReview) collectRelated(boards []reviewBoard) {
	selected := map[string]bool{}
	for _, b := range boards {
		selected[b.board.ID] = true
		for _, id := range b.board.Children {
			selected[id] = true
		}
	}
	if len(selected) == 0 {
		return
	}
	for _, id := range q.s.log.order {
		v := q.s.revision(id, q.at, 0)
		if v == nil || v.Kind != "comment" && v.Kind != "asset" {
			continue
		}
		o := q.s.get(id, q.at)
		for _, link := range o.Refs {
			if !selected[link.Target] || o.Kind == "asset" && (link.Kind != "of_shot" || q.s.revision(link.Target, q.at, 0).Kind != "shot") {
				continue
			}
			row := M{"id": id, "version": o.Version, "kind": o.Kind, "relation": link.Kind, "usesVersion": link.Version,
				"stale": q.s.revision(link.Target, q.at, 0).After != link.Version}
			if o.Kind == "comment" {
				row["text"] = o.Fields["text"]
			} else {
				links := []Link{}
				for _, a := range o.Refs {
					if kind, _ := typedID(a.Target); kind == "asset" {
						links = append(links, a)
					}
				}
				row["assets"] = links
			}
			q.related[link.Target] = append(q.related[link.Target], row)
		}
	}
}

func (q *shotReview) withTarget(timing M) M {
	if q.targetMs > 0 {
		timing["targetMs"] = q.targetMs
		if ms, ok := timing["durationMs"].(int); ok {
			timing["differenceMs"] = ms - q.targetMs
		} else if known := integer(timing, "knownDurationMs"); known > q.targetMs {
			timing["knownOverTargetMs"] = known - q.targetMs
		}
	}
	return timing
}

// Count the recorded cues of each cut, never the current script or a merged
// set of alternatives. The empty speaker is distinct from named narrators.
func (q *shotReview) speechSummary(b reviewBoard) M {
	board, out := b.board, b.location
	cut := q.s.boardReviewAt(board, q.at)
	out["board"], out["version"], out["basisAt"] = board.ID, board.Version, board.Basis.At
	out["timing"] = q.withTarget(cut.timing)
	type speakerTotal struct {
		Speaker     string `json:"speaker"`
		Cues        int    `json:"cues"`
		SpokenChars int    `json:"spokenChars"`
	}
	speakers := []speakerTotal{}
	byName := map[string]int{}
	counts := map[string]int{"boards": 1, "shots": len(cut.rows), "cues": 0, "spokenChars": integer(cut.timing, "spokenChars")}
	for _, row := range cut.rows {
		audio, _ := row["audio"].([]M)
		for _, cue := range audio {
			name := str(cue, "speaker")
			i, ok := byName[name]
			if !ok {
				i = len(speakers)
				byName[name] = i
				speakers = append(speakers, speakerTotal{Speaker: name})
			}
			speakers[i].Cues++
			speakers[i].SpokenChars += spokenLength(str(cue, "text"))
			counts["cues"]++
		}
	}
	out["speakers"], out["counts"] = speakers, counts
	return out
}

// Reuse only exactly equal bases, including the snapshot fingerprint.
// Parallel cuts of an episode may have been made at different saves.
func (q *shotReview) script(b *Basis) *shotScript {
	if q.scripts[*b] == nil {
		q.scripts[*b] = q.s.shotScript(b)
	}
	return q.scripts[*b]
}

// The two comparisons answer distinct questions. The first explains the
// rebind. The second shows upstream work the selected board has not taken.
func (q *shotReview) inspect(b reviewBoard) M {
	board, out := b.board, b.location
	s := q.s
	out["board"], out["version"], out["basisAt"] = board.ID, board.Version, board.Basis.At
	current := q.script(board.Basis)
	out["basisEpisodeNumber"] = current.context["position"]
	out["title"] = current.ordered[0].Fields["title"]
	var previous *shotScript
	var oldBoard *Object
	var placements map[string]placement
	if q.compare {
		oldBoard = s.find(board.ID, q.after, 0)
		if oldBoard != nil {
			out["previousBasisAt"], out["previousVersion"] = oldBoard.Basis.At, oldBoard.Version
			previous = current
			if *oldBoard.Basis != *board.Basis {
				previous = q.script(oldBoard.Basis)
			}
			placements = positions(oldBoard).compare(board)
		} else {
			out["created"] = true
		}
	}
	head := current
	if board.Basis.At != q.at {
		head = q.script(&Basis{Project: s.uid, Target: board.Basis.Target, At: q.at})
	}
	applied, bound := scriptDelta(previous, current, !q.summary && !q.outline)
	outstanding, pending := scriptDelta(current, head, !q.summary && !q.outline)
	out["basisChanges"], out["pendingScriptChanges"] = applied, outstanding
	shots := s.shotsAt(board, q.at)
	cut := current.locateCut(board, shots)
	out["timing"] = q.withTarget(cut.timing)
	out["scenes"] = board.Fields["scenes"]
	var oldCut *cutSources
	if oldBoard != nil {
		oldCut = previous.locateCut(oldBoard, s.shotsAt(oldBoard, q.after))
	}
	counts := map[string]int{"boards": 1, "shots": len(shots), "revisedShots": 0, "directShots": 0, "pendingShots": 0}
	for _, change := range outstanding {
		cut.locateChange(change, nil)
	}
	for _, change := range applied {
		cut.locateChange(change, oldCut)
	}
	for _, node := range current.ordered {
		if node.Kind != "block" {
			continue
		}
		kind := str(node.Fields, "kind")
		counts[kind+"Blocks"]++
		if bound[node.ID] {
			counts["changed"+strings.ToUpper(kind[:1])+kind[1:]+"Blocks"]++
		}
	}
	if q.summary {
		for _, issue := range cut.issues {
			delete(issue, "text")
		}
	}
	counts["reviewCount"] = len(cut.issues)
	out["review"] = cut.issues
	rows := []M{}
	focus := map[int]bool{}
	changes := map[string][]string{}
	movedKeys := []M{}
	for i, shot := range shots {
		row := cut.rows[i]
		var old *Object
		place, existed := placements[shot.ID]
		if existed {
			old = s.get(shot.ID, q.after)
		}
		revised := q.compare && (old == nil || old.Version != shot.Version)
		// Retain display-number changes for readers locating a shot after
		// insertion. Count actual moves exactly as in the write receipt.
		moved := existed && (place.moved() || place.before.number != place.after.number)
		if revised {
			kind := shotChange(old, shot)
			changes[kind] = append(changes[kind], shot.Key)
			row["change"] = kind
			counts["revisedShots"]++
			counts[kind]++
			if old != nil {
				row["changedFields"] = append([]string{}, slices.Sorted(maps.Keys(changedFields(old.Fields, shot.Fields)))...)
			}
		}
		if moved {
			move := place.describe()
			if place.moved() {
				counts["movedShots"]++
			} else {
				counts["renumberedShots"]++
				move["renumberedOnly"] = true
			}
			move["key"] = shot.Key
			movedKeys = append(movedKeys, move)
			row["previousNumber"], row["previousSceneKey"] = place.before.number, place.before.scene
		}
		direct, suggested := current.changedSource(row, bound)
		direct = direct || usesChanged(shot, bound) || usesChanged(old, bound)
		if old != nil {
			linked, possible := previous.changedSource(oldCut.rows[place.before.number-1], bound)
			direct, suggested = direct || linked, suggested || possible
		}
		stale, possible := current.changedSource(row, pending)
		stale = stale || usesChanged(shot, pending)
		if direct {
			row["basisChanged"] = true
			counts["directShots"]++
		} else if suggested {
			row["basisSuggested"] = true
			counts["suggestedShots"]++
		}
		if stale {
			row["scriptChanged"] = true
			counts["pendingShots"]++
		} else if possible {
			row["scriptSuggested"] = true
			counts["pendingSuggestions"]++
		}
		if !q.summary && !q.outline && old != nil && (revised || moved || direct || suggested) {
			row["before"] = oldCut.rows[place.before.number-1]
		}
		if v := q.related[shot.ID]; len(v) > 0 {
			row["related"] = v
		}
		if q.focus != "" {
			focus[i] = shot.ID == q.focus
		} else {
			focus[i] = q.selection == "all" || revised || moved || q.selection == "affected" && (direct || stale || suggested || possible)
		}
		rows = append(rows, row)
	}
	if len(movedKeys) > 0 {
		out["orderChanges"] = movedKeys
	}
	out["shotChanges"], out["counts"] = changes, counts
	if !q.summary {
		if v := q.related[board.ID]; len(v) > 0 {
			out["related"] = v
		}
		q.selectRows(out, current, rows, focus)
		if q.compareSpeech {
			out["speechDiff"] = current.speechDiff(rows)
		}
		if len(q.terms) > 0 {
			source, _ := out["script"].([]M)
			out["termHits"] = q.termHits(source, out["shots"].([]M))
		}
	}
	return out
}

func (q *shotReview) selectRows(out M, script *shotScript, rows []M, focus map[int]bool) {
	selected := []M{}
	relevant := map[string]bool{}
	for i, row := range rows {
		if !focus[i] {
			neighbor := false
			for j := i - q.neighbors; j <= i+q.neighbors; j++ {
				if focus[j] {
					neighbor = true
					break
				}
			}
			if !neighbor {
				continue
			}
			row["neighbor"] = true
		}
		if q.outline {
			light := M{}
			for _, key := range []string{"id", "key", "number", "version", "commit", "durationMs", "startMs", "endMs", "scene", "sceneNumber", "sceneKey", "scriptScenes", "sceneSource", "sceneCandidates", "sourceScenes", "sources", "matches", "linkStatus", "size", "angle", "move", "sound", "notes", "audio", "start", "action", "end", "change", "changedFields", "previousNumber", "previousSceneKey", "neighbor", "basisChanged", "scriptChanged", "basisSuggested", "scriptSuggested", "spokenChars"} {
				if v, ok := row[key]; ok {
					light[key] = v
				}
			}
			selected = append(selected, light)
			continue
		}
		selected = append(selected, row)
		for _, key := range as[[]string](row["scriptScenes"]) {
			relevant[script.byKey[key].ID] = true
		}
		for _, match := range row["matches"].([]M) {
			for _, key := range as[[]string](match["targets"]) {
				n := script.byKey[key]
				relevant[n.ID], relevant[n.Parent] = true, true
			}
		}
		refs := row["refs"].([]Link)
		if prev, ok := row["before"].(M); ok {
			refs = append(slices.Clone(refs), prev["refs"].([]Link)...)
		}
		for _, link := range refs {
			relevant[link.Target] = true
			if node := script.byID[link.Target]; node != nil {
				relevant[node.Parent] = true
			}
		}
	}
	if q.outline && !q.includeScript {
		out["shots"] = selected
		return
	}
	sources := []M{}
	for _, n := range script.ordered {
		if len(selected) == len(rows) || relevant[n.ID] || n.Kind == "episode" {
			sources = append(sources, script.describe(n, true))
		}
	}
	out["shots"], out["script"] = selected, sources
}
