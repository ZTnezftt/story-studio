package studio

import (
	"maps"
	"slices"
)

// Proposal validation may stage an entire product. Publish just the proposal,
// never the proposed objects or an original supplied with a new product.
func (s *session) recordCandidate(r, plan M) M {
	s.staged = map[string]*Object{}
	s.event.Changes = nil
	s.event.Originals = nil
	s.n = 0
	if str(r, "op") == "preview" || str(r, "op") == "validate" {
		delete(plan, "keys")
		delete(plan, "id")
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
		at := integer(r, "baseAt")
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
	if space == "creative" {
		delete(r, "records")
	}
	out := M{"record": r, "state": state, "proposedBy": event.Actor, "proposedAt": event.Seq, "at": at}
	if state != "open" {
		res := s.log.resolutions[id]
		out["resolvedBy"], out["resolvedAt"] = res.Actor, res.Seq
		if space != "creative" {
			out["reason"] = res.Reason
		}
		return out
	}

	protected, conflicts := []M{}, []M{}
	checked := map[string]bool{}
	compare := func(id string, expected int) {
		if checked[id] {
			return
		}
		checked[id] = true
		actual := 0
		if rev := s.revision(id, at, 0); rev != nil {
			actual = rev.After
		}
		pending := at == s.at && s.dirty(id)
		if actual != expected || pending {
			conflicts = append(conflicts, M{"target": id, "expected": expected, "actual": actual, "pendingExternal": pending})
		}
	}
	for _, t := range s.proposalTargets(p) {
		compare(t.id, t.base)
		if o := s.find(t.id, at, 0); o != nil && o.Protected {
			protected = append(protected, s.protectionRow(o))
		}
	}
	// The entire original board must be current, even the untouched shots.
	if str(r, "mode") == "rebind" {
		baseAt := integer(r, "baseAt")
		board := s.get(str(r, "target"), baseAt)
		for _, id := range board.Children {
			compare(id, s.revision(id, baseAt, 0).After)
		}
	}
	if b := as[*Basis](r["basis"]); b != nil && str(r, "inputPolicy") != "pinned" {
		root := s.get(b.Target, b.At)
		compare(root.ID, root.Version)
		idx := s.basisIndex(b, false)
		for _, key := range slices.Sorted(maps.Keys(idx)) {
			o := idx[key]
			compare(o.ID, o.Version)
		}
		if root.Kind == "episode" {
			parent := s.get(root.Parent, b.At)
			edits := as[[]M](r["edits"])
			if len(edits) > 0 && edits[0]["key"] != nil || parent.Fields["title"] != s.get(root.Parent, at).Fields["title"] || at == s.at && s.dirty(root.Parent) {
				compare(parent.ID, parent.Version)
			}
		}
	}
	for _, record := range as[[]M](r["records"]) {
		compare(str(record, "path"), 0)
		for _, use := range as[[]M](record["uses"]) {
			compare(str(use, "target"), integer(use, "version"))
		}
	}
	out["protectedTargets"], out["conflicts"] = protected, conflicts
	out["stale"] = len(conflicts) > 0
	return out
}
