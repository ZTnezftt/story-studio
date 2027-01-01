package studio

import (
	"maps"
	"slices"
)

// Evaluate the entire transaction in a private write set. A proposal may
// contain new types, their instances, inserts, records and a new product.
// Nothing except the proposal itself can reach the publishing transaction.
func (s *session) recordCandidate(r M) M {
	trial := *s
	trial.reset()
	var plan M
	switch {
	case str(r, "mode") == "rebind":
		plan = trial.rebind(r, true)
	case r["edits"] != nil:
		plan = trial.edit(r, false, true)
	default:
		plan = trial.create(r, true)
	}
	// Apply the same whole-board validation as an actual write. The receipt
	// of a proposal still reports zero published object revisions.
	s.proposedSummary = trial.writeSummary(false)
	if str(r, "op") == "preview" || str(r, "op") == "validate" {
		delete(plan, "keys")
		delete(plan, "id")
		// Generated identities belong only to the adopted cut.
		delete(plan, "scenes")
		delete(plan, "shots")
		s.n = 1
		return M{"mode": "candidate", "proposed": plan}
	}
	p := &proposal{ID: id(), Request: as[M](r)}
	if str(r, "mode") == "rebind" {
		p.UpdatedShots = as[[]string](plan["updatedShots"])
	}
	s.event.Proposal = p
	s.change(p.ID, "creative", "candidate", 0, 0)
	return M{"candidate": p.ID}
}

type proposalTarget struct {
	id   string
	base int
}

// Resolve short names in the original checkout. A stale proposal must remain
// reviewable even when it can no longer be adopted against the current cut.
func (s *session) proposalTargets(p *proposal) []proposalTarget {
	r := p.Request
	var targets []proposalTarget
	if str(r, "mode") == "rebind" {
		at := rebindAt(r)
		for _, id := range append([]string{str(r, "target")}, p.UpdatedShots...) {
			targets = append(targets, proposalTarget{id, s.get(id, at).Version})
		}
		return targets
	}
	var idx map[string]*Object
	for _, edit := range as[[]M](r["edits"]) {
		if key := str(edit, "key"); key != "" {
			if idx == nil {
				idx = s.basisIndex(as[*Basis](r["basis"]), false)
			}
			o := lookup(idx, key, "")
			targets = append(targets, proposalTarget{o.ID, o.Version})
		} else {
			targets = append(targets, proposalTarget{str(edit, "target"), integer(edit, "base")})
		}
	}
	return targets
}

// The proposal event already commits to the exact input snapshot via its
// parent hash. Resolve omitted versions there, never at review/adoption time.
// References within the proposed batch instead follow the staged result.
// Explicit historical versions are intentionally independent of currentness.
func (s *session) proposalInputs(e *event, targets []proposalTarget) []M {
	r := e.Proposal.Request
	seen := map[string]bool{}
	for _, t := range targets {
		seen[t.id] = true
	}
	var pins []M
	add := func(links any, owner proposalTarget) {
		for _, link := range as[[]M](links) {
			id := str(link, "target")
			if link["version"] != nil || seen[id] {
				continue
			}
			// Only an actual product's immutable input is implicit here.
			// An asset can independently use the same relation name.
			if owner.base > 0 && link["kind"] == "basis" && s.find(owner.id, e.Seq-1, owner.base).isBasis(link) {
				continue
			}
			seen[id] = true
			o := s.get(id, e.Seq-1)
			pins = append(pins, M{"target": id, "version": o.Version, "hash": o.Hash()})
		}
	}
	add(r["noteRefs"], proposalTarget{})
	if str(r, "mode") != "rebind" {
		for i, edit := range as[[]M](r["edits"]) {
			add(edit["refs"], targets[i])
		}
	}
	return pins
}

func (s *session) touches(p *proposal, ids map[string]bool) bool {
	for _, t := range s.proposalTargets(p) {
		if ids[t.id] {
			return true
		}
	}
	return false
}

func (s *session) openEdits(ids map[string]bool, at int) []string {
	var pending []string
	for id, e := range s.log.proposals {
		if e.Seq <= at && s.proposalState(id, at) == "open" && s.touches(e.Proposal, ids) {
			pending = append(pending, id)
		}
	}
	slices.Sort(pending)
	return pending
}

func (s *session) reviewProposal(id string, at int, space string) M {
	state := s.proposalState(id, at)
	event := s.log.proposals[id]
	p := event.Proposal
	r := as[M](p.Request)
	out := M{"record": r, "state": state, "proposedBy": event.Actor, "proposedAt": event.Seq, "at": at}
	if space == "creative" {
		delete(r, "records")
		// A proposed citation has not published its note. Omit the entire
		// replacement list if partial redaction could look like a clear.
		if r["noteRefs"] != nil {
			delete(r, "noteRefs")
			out["hiddenReferences"] = true
		}
		if edits := as[[]M](r["edits"]); edits != nil {
			for _, edit := range edits {
				for _, ref := range as[[]M](edit["refs"]) {
					if isWorkspaceNote(str(ref, "target")) {
						delete(edit, "refs")
						out["hiddenReferences"] = true
						break
					}
				}
			}
			r["edits"] = edits
		}
	}
	if state != "open" {
		res := s.log.resolutions[id]
		out["resolvedBy"], out["resolvedAt"] = res.Actor, res.Seq
		if space != "creative" {
			out["reason"] = res.Reason
		}
		return out
	}

	protected, conflicts := []M{}, []M{}
	// The edit base and input checkout can refer to different revisions of
	// the same object. Check both, coalescing only identical expectations.
	checked := map[proposalTarget]bool{}
	hiddenConflict := false
	compare := func(id string, expected int, private bool) {
		key := proposalTarget{id, expected}
		if checked[key] {
			return
		}
		checked[key] = true
		actual := 0
		if rev := s.revision(id, at, 0); rev != nil {
			actual = rev.After
		}
		pending := at == s.at && s.dirty(id)
		if actual != expected || pending {
			if space == "creative" && private {
				hiddenConflict = true
				return
			}
			conflicts = append(conflicts, M{"target": id, "expected": expected, "actual": actual, "pendingExternal": pending})
		}
	}
	edits := as[[]M](p.Request["edits"])
	targets := s.proposalTargets(p)
	pins := s.proposalInputs(event, targets)
	if len(pins) > 0 && space == "both" {
		out["referenceInputs"] = pins
	}
	for _, pin := range pins {
		target := str(pin, "target")
		compare(target, integer(pin, "version"), isWorkspaceNote(target))
	}
	for i, t := range targets {
		compare(t.id, t.base, false)
		if o := s.find(t.id, at, 0); o != nil && o.Protected {
			protected = append(protected, s.protectionRow(o))
		}
		if str(r, "mode") == "candidate" && t.base > 0 && edits[i]["refs"] == nil {
			// As in edit, retaining existing note links requires that those
			// pinned notes still be current when the proposal is adopted.
			for _, link := range s.find(t.id, at, t.base).Refs {
				if isWorkspaceNote(link.Target) {
					compare(link.Target, link.Version, true)
				}
			}
		}
	}
	// The entire original board must be current, even the untouched shots.
	if str(r, "mode") == "rebind" {
		baseAt := rebindAt(r)
		board := s.get(str(r, "target"), baseAt)
		for _, id := range board.Children {
			compare(id, s.revision(id, baseAt, 0).After, false)
		}
	}
	if b := as[*Basis](r["basis"]); b != nil && (str(r, "mode") == "rebind" || str(r, "inputPolicy") != "pinned") {
		root := s.get(b.Target, b.At)
		compare(root.ID, root.Version, false)
		var idx map[string]*Object
		if r["sourceKeys"] != nil {
			idx, _ = s.sourceIndex(b, as[[]string](r["sourceKeys"]), false)
			parents := map[string]bool{}
			for _, p := range idx {
				parents[p.Parent] = true
			}
			for _, parent := range slices.Sorted(maps.Keys(parents)) {
				compare(parent, s.revision(parent, b.At, 0).After, false)
			}
		} else {
			idx = s.basisIndex(b, false)
		}
		for _, key := range slices.Sorted(maps.Keys(idx)) {
			o := idx[key]
			compare(o.ID, o.Version, false)
		}
		if root.Kind == "episode" {
			parent := s.get(root.Parent, b.At)
			if len(edits) > 0 && edits[0]["key"] != nil || parent.Fields["title"] != s.get(root.Parent, at).Fields["title"] || at == s.at && s.dirty(root.Parent) {
				compare(parent.ID, parent.Version, false)
			}
		}
	}
	for _, record := range as[[]M](p.Request["records"]) {
		compare(str(record, "path"), 0, true)
		for _, use := range as[[]M](record["uses"]) {
			compare(str(use, "target"), integer(use, "version"), true)
		}
	}
	if hiddenConflict {
		conflicts = append(conflicts, M{"internal": true})
	}
	out["protectedTargets"], out["conflicts"] = protected, conflicts
	out["stale"] = len(conflicts) > 0
	return out
}
