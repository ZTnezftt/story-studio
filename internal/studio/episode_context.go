package studio

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// This is a local management query, never part of the public HTTP surface.
// Free-form planning notes have no inferred per-episode semantics. Callers
// can select a known range of lines; otherwise we label the whole excerpt.
func (s *session) episodeBrief(r M, limit int) M {
	maxText := 600
	if r["textLimit"] != nil {
		maxText = integer(r, "textLimit")
	}
	ensure(maxText >= 1 && maxText <= 10000, "textLimit 1..10000")
	ensure(limit <= 100, "episode-context limit 1..100")
	if r["memory"] != nil {
		for _, key := range []string{"target", "number", "plan", "config", "planLines", "after", "textLimit", "draftKeys", "previousEpisode", "noPlan", "noPrevious"} {
			ensure(r[key] == nil, "memory cannot be combined with "+key)
		}
		return s.memoryUses(need(r, "memory"), integer(r, "offset"), limit)
	}
	ensure(r["offset"] == nil, "offset requires memory")
	after := integer(r, "after")
	ensure(after >= 0 && after <= s.at, "after outside history")
	target, number := str(r, "target"), integer(r, "number")
	ensure(target != "" && r["number"] == nil || number > 0 && r["target"] == nil, "choose one saved episode target or draft number")
	out := M{"project": s.uid, "at": s.at, "after": after, "pendingCount": len(s.status()), "diagnosticCount": len(s.view.Diagnostics())}
	for _, key := range []string{"noPlan", "noPrevious"} {
		if r[key] != nil {
			_, ok := r[key].(bool)
			ensure(ok && number > 0, key+" requires a boolean and draft number")
		}
	}
	ensure(r["noPlan"] != true || r["plan"] == nil && r["planLines"] == nil, "noPlan conflicts with plan or planLines")
	ensure(r["noPrevious"] != true || r["previousEpisode"] == nil, "noPrevious conflicts with previousEpisode")
	if r["previousEpisode"] != nil {
		ensure(number > 1, "previousEpisode requires draft number greater than one")
	}
	if r["draftKeys"] != nil {
		keys := as[[]string](r["draftKeys"])
		ensure(number > 0 && len(keys) > 0, "draftKeys require a draft number and nonempty keys")
		conflicts := s.draftKeyConflicts(number, keys)
		sampleRows(out, "keyConflicts", "keyConflictCount", conflicts, limit)
	}
	related := map[string]bool{}
	missing := func(path string) M {
		row := M{"id": path, "missing": true}
		if s.actual[path] != "" {
			row["pending"] = true
		}
		return row
	}
	pickText := func(row M, text string) {
		chars := []rune(text)
		if len(chars) > maxText {
			row["truncated"] = true
			chars = chars[:maxText]
		}
		row["text"] = string(chars)
	}
	describe := func(o *Object) M {
		related[o.ID] = true
		row := M{"id": o.ID, "version": o.Version, "commit": o.Commit}
		if o.Key != "" {
			row["key"] = o.Key
		}
		if o.Protected {
			row["protected"] = true
		}
		if s.dirty(o.ID) {
			row["pending"] = true
		}
		if cur := len(s.log.versions[o.ID]); cur != o.Version {
			row["currentVersion"], row["stale"] = cur, true
		}
		return row
	}
	planLines := as[[]int](r["planLines"])
	if r["planLines"] != nil {
		ensure(len(planLines) == 2 && planLines[0] > 0 && planLines[0] <= planLines[1], "planLines requires [first,last], starting at 1")
	}
	paths, choices := s.planningPaths(r, number)
	if len(choices) > 1 {
		sampleRows(out, "planningChoices", "planningChoiceCount", choices, limit)
	}
	for _, name := range []string{"config", "plan"} {
		path := paths.Config
		if name == "plan" {
			if r["noPlan"] == true {
				continue
			}
			path = paths.Plan
		}
		note := s.find(path, s.at, 0)
		if note == nil {
			out[name] = missing(path)
			continue
		}
		row := describe(note)
		if name == "config" {
			row["creativeHash"] = creativeConfig(note)
		}
		if r["after"] != nil {
			row["changedSinceAfter"] = note.Commit > after
		}
		text := str(note.Fields, "text")
		if name == "plan" {
			lines := strings.Split(text, "\n")
			row["lineCount"] = len(lines)
			if number > 0 {
				section := selectPlan(text, number, planLines)
				if section.issue != "" {
					row["issue"] = section.issue
				}
				row["numbered"] = section.numbered
				if len(section.preambleLines) > 0 {
					row["preambleLines"] = section.preambleLines
				}
				if len(section.diagnostics) > 0 {
					sampleRows(row, "constraintIssues", "constraintIssueCount", section.diagnostics, limit)
				}
				if len(section.lines) > 0 {
					row["lines"] = section.lines
				}
				if len(section.constraints) > 0 {
					// A long list of global facts must not bypass the text budget.
					remaining := maxText
					facts := []string{}
					for _, fact := range section.constraints {
						remaining -= len([]rune(fact))
						if remaining < 0 {
							break
						}
						facts = append(facts, fact)
					}
					row["constraints"], row["constraintCount"] = facts, len(section.constraints)
					if len(facts) < len(section.constraints) {
						row["constraintsTruncated"] = true
						row["constraintLines"] = section.constraintLines
					}
				}
				text = section.text
			} else if len(planLines) > 0 {
				ensure(planLines[1] <= len(lines), "planLines exceeds saved plan")
				text = strings.Join(lines[planLines[0]-1:planLines[1]], "\n")
				row["lines"] = planLines
			}
		}
		pickText(row, text)
		out[name] = row
	}

	// Adopted episodes use the parent's current order. Number selects the
	// documented internal draft path only, never another script by ordinal.
	var current, previous *Object
	if target != "" {
		current = s.get(target, s.at)
		ensure(current.Kind == "episode", "target must be a saved episode ID")
		parent := s.get(current.Parent, s.at)
		pos := slices.Index(parent.Children, target)
		checkArchive(pos >= 0, "episode missing from its screenplay")
		out["position"], out["screenplay"] = pos+1, describe(parent)
		if pos > 0 {
			previous = s.get(parent.Children[pos-1], s.at)
		}
	} else {
		draft := func(n int) string { return fmt.Sprintf("workspace/drafts/剧本/%02d.json", n) }
		target = draft(number)
		out["draftNumber"] = number
		current = s.find(target, s.at, 0)
		if number > 1 && r["noPrevious"] != true {
			if r["previousEpisode"] != nil {
				previous = s.get(need(r, "previousEpisode"), s.at)
				ensure(previous.Kind == "episode", "previousEpisode must be an episode ID")
			} else if d := readContextDraft(current); d != nil && d.Planning != nil && d.Planning.Previous != nil {
				prev := s.find(d.Planning.Previous.Target, s.at, 0)
				if prev != nil && prev.Kind == "episode" {
					previous = prev
				}
			} else {
				previous = s.find(draft(number-1), s.at, 0)
			}
			if previous == nil {
				out["previous"] = missing(draft(number - 1))
			}
		}
	}
	if previous != nil {
		row := describe(previous)
		blocks := []M{}
		if previous.Kind == "episode" {
			parent := s.get(previous.Parent, s.at)
			row["adopted"], row["screenplay"], row["position"] = true, parent.ID, position(parent, previous.ID)
			if s.dirty(parent.ID) {
				row["pendingParent"] = true
			}
			if v := str(previous.Fields, "title"); v != "" {
				row["title"] = v
			}
			for _, id := range previous.Children {
				scene := s.get(id, s.at)
				related[id] = true
				if s.dirty(id) {
					row["pendingDescendants"] = true
				}
				for _, block := range scene.Children {
					o := s.get(block, s.at)
					related[block] = true
					if s.dirty(block) {
						row["pendingDescendants"] = true
					}
					blocks = append(blocks, contextBlock(o.Key, o.Fields))
				}
			}
		} else if d := readContextDraft(previous); d != nil {
			row["title"] = d.Episode.Title
			for _, scene := range d.Episode.Scenes {
				for _, block := range scene.Blocks {
					if str(block, "text") != "" {
						blocks = append(blocks, contextBlock(str(block, "key"), block))
					}
				}
			}
		}
		if len(blocks) == 0 {
			row["missingEnding"] = true
		} else {
			tail := blocks[max(0, len(blocks)-2):]
			for _, block := range tail {
				pickText(block, str(block, "text"))
			}
			row["lastBlocks"] = tail
		}
		row["blockCount"] = len(blocks)
		if number > 1 && previous.Kind == "note" {
			row["draftReview"] = s.draftReview(previous, number-1)
		}
		out["previous"] = row
	}

	sources, notes := []M{}, []M{}
	seen := map[string]bool{}
	selected := map[string]bool{target: true}
	add := func(o *Object, owner, relation string, viaVersion int) {
		if o.Kind != "paragraph" && o.Kind != "note" && o.Kind != "comment" {
			return
		}
		key := fmt.Sprintf("%s@%d", o.ID, o.Version)
		if seen[key] {
			return
		}
		seen[key] = true
		row := describe(o)
		row["via"], row["relation"] = owner, relation
		if viaVersion > 0 {
			row["viaVersion"] = viaVersion
			if len(s.log.versions[owner]) != viaVersion {
				row["viaStale"] = true
			}
		}
		pickText(row, str(o.Fields, "text"))
		if o.Kind == "paragraph" {
			row["chapter"] = o.Parent
			sources = append(sources, row)
		} else {
			notes = append(notes, row)
		}
	}
	if current == nil {
		out["current"] = missing(target)
	} else {
		row := describe(current)
		out["current"] = row
		if current.Kind == "episode" {
			if v := str(current.Fields, "title"); v != "" {
				row["title"] = v
			}
			var visit func(*Object)
			visit = func(o *Object) {
				selected[o.ID], related[o.ID] = true, true
				if o.ID != target && s.dirty(o.ID) {
					row["pendingDescendants"] = true
				}
				for _, l := range o.Refs {
					source := s.find(l.Target, l.At, l.Version)
					checkArchive(source != nil, "missing pinned episode source")
					add(source, o.ID, l.Kind, o.Version)
				}
				for _, id := range o.Children {
					visit(s.get(id, s.at))
				}
			}
			visit(current)
			s.eachAssembly(target, func(ep, draft *Object) {
				if basis := s.creativeBasis(draft); basis != nil {
					row["creativeBasis"] = basis
				}
			})
			// A board is an independent root. Include its hand edits and
			// proposals without folding other drafts' notes into this episode.
			boards := []M{}
			for _, id := range s.log.order {
				if s.log.versions[id][0].Kind != "storyboard" {
					continue
				}
				board := s.get(id, s.at)
				if board.Basis == nil || board.Basis.Target != current.ID {
					continue
				}
				row := describe(board)
				row["basisAt"], row["shotCount"] = board.Basis.At, len(board.Children)
				boards = append(boards, row)
				for _, shot := range board.Children {
					related[shot] = true
				}
			}
			sampleRows(out, "boards", "boardCount", boards, limit)
		} else {
			row["draftReview"] = s.draftReview(current, number)
			if basis := s.creativeBasis(current); basis != nil {
				row["creativeBasis"] = basis
			}
			s.draftSources(current, row, add)
		}
	}
	// Only explicit links to this episode or one of its members qualify.
	// A note about the screenplay as a whole is not an episode decision.
	for _, id := range s.log.order {
		kind := s.log.versions[id][0].Kind
		if kind != "note" && kind != "comment" || id == target {
			continue
		}
		note := s.get(id, s.at)
		for _, l := range note.Refs {
			if selected[l.Target] {
				add(note, l.Target, l.Kind, l.Version)
				break
			}
		}
	}
	sampleRows(out, "sources", "sourceCount", sources, limit)
	sampleRows(out, "notes", "noteCount", notes, limit)
	s.contextChanges(out, related, after, limit)
	return out
}

func contextBlock(key string, fields M) M {
	result := M{"key": key}
	for _, name := range []string{"kind", "speaker", "delivery", "tone", "text"} {
		if v, ok := fields[name]; ok {
			result[name] = v
		}
	}
	return result
}

// Internal notes are free-form. A partial or unrelated JSON note at a
// conventional draft path must not break the rest of the context query.
type contextDraft struct {
	Basis    *checkoutBasis
	Planning *draftPlanning
	Episode  *struct {
		Key, Title string
		Scenes     []struct {
			Key    string
			Blocks []M
		}
	}
}

// Short names have to be unique in the assembled screenplay. Check a
// proposed episode before the manager writes a private draft. Arbitrary
// workspace notes still use ordinary edit semantics.
func (s *session) draftKeyConflicts(n int, proposed []string) []M {
	owners := map[string]int{}
	var conflicts []M
	mark := func(key string, number int) {
		if key == "" {
			return
		}
		if prior := owners[key]; prior > 0 {
			if n == 0 || prior == n {
				conflicts = append(conflicts, M{"key": key, "number": number, "other": prior})
			}
		} else {
			owners[key] = number
		}
	}
	for _, key := range proposed {
		mark(key, n)
	}
	for _, id := range s.log.order {
		number := draftNumber(id)
		if number == 0 || n == number {
			continue
		}
		d := readContextDraft(s.get(id, s.at))
		if d == nil {
			continue
		}
		mark(d.Episode.Key, number)
		for _, scene := range d.Episode.Scenes {
			mark(scene.Key, number)
			for _, block := range scene.Blocks {
				mark(str(block, "key"), number)
			}
		}
	}
	return conflicts
}

func readContextDraft(o *Object) *contextDraft {
	if o == nil {
		return nil
	}
	var d contextDraft
	if json.Unmarshal([]byte(str(o.Fields, "text")), &d) != nil || d.Episode == nil {
		return nil
	}
	return &d
}

func (s *session) draftSources(o *Object, row M, add func(*Object, string, string, int)) {
	d := readContextDraft(o)
	if d != nil && d.Basis == nil && d.Planning != nil {
		row["title"], row["key"] = d.Episode.Title, d.Episode.Key
		if len(o.Refs) > 0 {
			row["invalidBasis"] = true
			return
		}
		for _, scene := range d.Episode.Scenes {
			for _, block := range scene.Blocks {
				if value, present := block["from"]; present {
					if refs, ok := value.([]any); !ok || len(refs) != 0 {
						row["invalidSources"] = true
						return
					}
				}
			}
		}
		return
	}
	if d == nil || d.Basis == nil || d.Basis.Snapshot == "" {
		row["missingBasisOrEpisode"] = true
		return
	}
	b := d.Basis
	row["title"], row["key"] = d.Episode.Title, d.Episode.Key
	if b.Project != s.uid || b.At < 1 || b.At > o.Commit || b.EditHead != "" && b.EditHead != s.editHead(b.At) {
		row["invalidBasis"] = true
		return
	}
	book := s.find(b.Target, b.At, 0)
	idx := map[string]*Object{}
	if book == nil || book.Kind != "novel" || s.fingerprint(book, s.assemble(book, b.At, idx), b.At) != b.Snapshot {
		row["invalidBasis"] = true
		return
	}
	row["sourceAt"] = b.At
	for _, scene := range d.Episode.Scenes {
		for _, block := range scene.Blocks {
			refs, ok := block["from"].([]any)
			if !ok && block["from"] != nil {
				row["invalidSources"] = true
			}
			for _, ref := range refs {
				key, _ := ref.(string)
				src := idx[key]
				if src == nil || src.Kind != "paragraph" {
					row["invalidSources"] = true
					continue
				}
				add(src, str(block, "key"), "from", 0)
			}
		}
	}
}

func (s *session) contextChanges(out M, related map[string]bool, after, limit int) {
	changes, candidates := []M{}, []M{}
	total := 0
	for n := s.at; n > 0; n-- {
		e := s.log.events[n]
		if p := e.Proposal; p != nil && s.proposalState(p.ID, s.at) == "open" {
			total++
			b := as[*Basis](p.Request["basis"])
			edits := as[[]M](p.Request["edits"])
			match := s.touches(p, related)
			if !match && b != nil && (len(edits) == 0 || edits[0]["key"] == nil) {
				match = related[b.Target]
			}
			if match {
				candidates = append(candidates, M{"id": p.ID, "commit": n, "state": "open"})
			}
		}
		if n > after && (strings.HasPrefix(e.Actor, "human/") || e.Op == "sync") {
			for i, change := range e.Changes {
				if related[change.ID] {
					changes = append(changes, eventRow(e, i))
				}
			}
		}
	}
	out["openCount"] = total
	sampleRows(out, "candidates", "relatedOpenCount", candidates, limit)
	sampleRows(out, "humanChanges", "humanChangeCount", changes, limit)
}
