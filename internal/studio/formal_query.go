package studio

// For leaves the boundaries are consecutive local revisions. A container
// can change with no root revision, so its ranges use history(after, at].
func formalRange(list []*event, index int) M {
	e := list[index]
	f := e.Finalization
	after, first := 0, 1
	if index > 0 {
		prev := list[index-1].Finalization
		after, first = prev.At, prev.Revision+1
	}
	row := M{"number": f.Number, "revision": f.Revision, "revisionCommit": f.RevisionCommit,
		"scope": f.Scope, "after": after, "at": f.At, "commit": e.Seq, "actor": e.Actor, "time": e.Time,
		"reason": e.Reason, "members": f.Members, "references": f.References, "manifestHash": f.ManifestHash,
		"draftDependencies": f.DraftDependencies}
	if f.Scope == "object" {
		row["fromRevision"] = first
		row["toRevision"] = f.Revision
	}
	return row
}

// Report the file-level conflict boundary used by finalize, including
// descendants that live in other files. Never mix disk status into past cuts.
func (s *session) formalPending(o *Object) bool {
	if s.pendingFormal == nil {
		s.pendingFormal = map[string]bool{}
		for id, revs := range s.log.versions {
			latest := revs[len(revs)-1]
			if latest.Space != "creative" || !s.dirty(id) {
				continue
			}
			for v := &latest; v != nil && !s.pendingFormal[v.ID]; v = s.revision(v.Parent, s.at, 0) {
				s.pendingFormal[v.ID] = true
			}
		}
	}
	switch o.Kind {
	case "episode":
		if s.dirty(o.Parent) {
			return true
		}
	case "asset":
		_, typ := typedID(o.ID)
		if s.dirty("types/" + typ + ".json") {
			return true
		}
	}
	return s.pendingFormal[o.ID]
}

func (s *session) formalSummary(o *Object, at int) M {
	list := s.log.formalAt(o.ID, at)
	scope := formalScope(o.Kind)
	row := M{"target": o.ID, "currentRevision": o.Version, "scope": scope, "latestFormalVersion": len(list)}
	if at == s.at {
		row["pendingExternal"] = s.formalPending(o)
	}
	after, first := 0, 1
	changed, revised := true, true
	if len(list) > 0 {
		last := list[len(list)-1].Finalization
		row["formalRevision"] = last.Revision
		row["formalAt"] = last.At
		after, first = last.At, last.Revision+1
		now, _ := s.formalCut(o.ID, at, compareCut)
		changed = now.ContentHash != last.ContentHash
		revised = now.ManifestHash != last.ManifestHash
	}
	row["hasDraft"] = changed
	if revised {
		draft := M{"scope": scope, "after": after, "at": at, "contentChanged": changed}
		if scope == "object" {
			draft["fromRevision"] = first
			draft["toRevision"] = o.Version
		}
		row["draft"] = draft
	}
	return row
}

func (s *session) formalVersions(r M, at, limit int) M {
	target := need(r, "target")
	o := s.find(target, at, 0)
	if o == nil || formalScope(o.Kind) == "" {
		fail("NOT_FOUND", "unknown creative object")
	}
	offset := integer(r, "offset")
	ensure(offset >= 0, "invalid offset")
	list := s.log.formalAt(target, at)
	items := []M{}
	for i := len(list) - 1 - offset; i >= 0 && len(items) <= limit; i-- {
		items = append(items, formalRange(list, i))
	}
	page := s.page(at, offset, limit, items)
	for k, v := range s.formalSummary(o, at) {
		page[k] = v
	}
	return page
}

// An explicit formal selector resolves to an accepted cut, never to a Git
// version, the current files or the root revision's creation commit.
func (s *session) formalSelector(r M, op string) {
	target := str(r, "target")
	if op == "catalog" && target == "" {
		target = str(r, "parent")
	}
	ensure(target != "", "formalVersion requires a target or catalog parent")
	e := s.selectFormal(target, integer(r, "formalVersion"))
	f := e.Finalization
	if op == "history" || op == "restore" {
		ensure(r["scope"] == nil || str(r, "scope") == f.Scope, "scope conflicts with formal version")
		r["scope"] = f.Scope
	}
	if op == "history" {
		ensure(r["after"] == nil, "formal version provides the history range")
		r["after"] = formalRange(s.log.formals[target], f.Number-1)["after"]
	}
	r["at"] = f.At
}

// Return per-member deltas in traversal order. The old revision diff endpoint
// still compares two local revisions of a single object.
func (s *session) formalDiff(r M, at, limit int) M {
	target := need(r, "target")
	from, to, offset := integer(r, "from"), integer(r, "to"), integer(r, "offset")
	ensure(from > 0 && (r["to"] == nil || to > 0) && offset >= 0, "expected positive formal numbers and nonnegative offset")
	cut := func(number int) int {
		e := s.selectFormal(target, number)
		if e.Seq > at {
			fail("NOT_FOUND", "formal version not yet created")
		}
		return e.Finalization.At
	}
	left, right := cut(from), at
	if to > 0 {
		right = cut(to)
	}
	var order []string
	seen := map[string]bool{}
	members := func(pos int) map[string]*Object {
		nodes := map[string]*Object{}
		var visit func(string)
		visit = func(id string) {
			checkArchive(nodes[id] == nil, "duplicate member")
			o := s.get(id, pos)
			nodes[id] = o
			if !seen[id] {
				order = append(order, id)
				seen[id] = true
			}
			for _, child := range o.Children {
				visit(child)
			}
		}
		visit(target)
		return nodes
	}
	before, after := members(left), members(right)
	rows := []M{}
	skip := offset
	for _, id := range order {
		a, b := before[id], after[id]
		if a != nil && b != nil && (a.Version == b.Version || enc(formalContent(a)) == enc(formalContent(b))) {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		rows = append(rows, M{"id": id, "before": a, "after": b})
		if len(rows) > limit {
			break
		}
	}
	out := s.page(at, offset, limit, rows)
	out["target"], out["fromAt"], out["toAt"] = target, left, right
	if o := before[target]; o.Kind == "episode" {
		a, b := s.episodeContext(o, left), s.episodeContext(o, right)
		if enc(a) != enc(b) {
			out["contextChange"] = M{"before": a, "after": b}
		}
	}
	return out
}
