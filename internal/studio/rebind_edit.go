package studio

import "slices"

// A complete board checkout includes the read position, history and
// identity of the original order. Plain baseAt is enough for shot patches.
func rebindAt(r M) int {
	if r["boardBasis"] != nil {
		b := as[checkoutBasis](r["boardBasis"])
		ensure(r["baseAt"] == nil || integer(r, "baseAt") == b.At, "baseAt differs from boardBasis.at")
		return b.At
	}
	return integer(r, "baseAt")
}

func sceneKeysByPosition(board *Object) []string {
	keys := make([]string, 0, len(board.Children))
	for _, sc := range as[[]M](board.Fields["scenes"]) {
		for range integer(sc, "count") {
			keys = append(keys, str(sc, "key"))
		}
	}
	return keys
}

// Report the final position of every deliberately moved member, including
// changes of scene. Insertion alone shifts display numbers, not old order.
func (s *session) rebindLayout(board *Object, r M) M {
	out := M{}
	old := slices.Clone(board.Children)
	before := sceneKeysByPosition(board)
	if v, ok := r["order"]; ok {
		applyOrder(board, v)
	}
	var additions []*Object
	if v, ok := r["insert"]; ok {
		additions = s.insertShots(board, v, "/insert")
		out["inserted"] = s.numberedShots(board, additions)
	}
	after := sceneKeysByPosition(board)
	moves := []M{}
	positions := map[string]int{}
	for i, id := range old {
		positions[id] = i
	}
	existing := 0
	for j, id := range board.Children {
		i, ok := positions[id]
		if !ok {
			continue
		}
		if i != existing {
			moves = append(moves, M{"id": id, "key": s.get(id, s.at).Key, "from": i + 1, "reorderedTo": existing + 1, "to": j + 1,
				"fromScene": before[i], "toScene": after[j]})
		}
		existing++
	}
	if len(moves) > 0 {
		out["orderChanges"] = moves
	}
	return out
}

// The basis identifies the episode, not the board's shot key namespace.
func rebindEdits(board *Object, r M) ([]M, map[string]bool) {
	members := make(map[string]bool, len(board.Children))
	for _, cid := range board.Children {
		members[cid] = true
	}
	explicit := map[string]bool{}
	edits := as[[]M](r["edits"])
	if _, ok := r["edits"]; ok {
		ensure(len(edits) > 0, "empty edits")
	}
	for _, edit := range edits {
		for field := range edit {
			switch field {
			case "target", "base", "baseHash", "set":
			default:
				fail("INVALID_REQUEST", "unsupported rebind edit field: "+field)
			}
		}
		target := need(edit, "target")
		if !members[target] {
			fail("INVALID_REFERENCE", "expected a shot of this storyboard", target)
		}
		ensure(!explicit[target], "duplicate target")
		explicit[target] = true
	}
	return edits, explicit
}

// A shot with an explicit edit must be validated against the new basis only
// after applying its patch. Explicit audio decisions can refer to new script blocks.
func rebindLinks(o *Object, idx map[string]*Object, at int) bool {
	prior := o.Refs
	o.shotLinks(idx, at, "/shots/"+o.Key)
	ensure(len(prior) == len(o.Refs), "reference set mismatch")
	update := false
	for i, v := range o.Refs {
		if prior[i].Target != v.Target || prior[i].Kind != v.Kind {
			fail("INVALID_REFERENCE", "relinking a different entity requires editing the shot")
		}
		if prior[i].Version != v.Version {
			update = true
		}
	}
	return update
}

// Stage the board and update each affected shot once. A proposal uses the
// same plan twice: first without publication, then under confirmed adoption.
func (s *session) rebind(r M, proposal bool) M {
	board := s.get(need(r, "target"), s.at)
	ensure(board.Kind == "storyboard" && board.Basis != nil, "expected storyboard")
	baseAt := rebindAt(r)
	structural := r["order"] != nil || r["insert"] != nil
	if structural || r["boardBasis"] != nil {
		base := s.inputBasis(r["boardBasis"], true)
		ensure(base.Target == board.ID, "boardBasis must be the original storyboard checkout")
		s.checkoutKeys(base)
	}
	ensure(baseAt > 0 && baseAt <= s.at, "baseAt must be the board read position")
	b := s.inputBasis(r["basis"], false)
	if b == nil || b.Target != board.Basis.Target {
		fail("INVALID_REFERENCE", "select the same episode")
	}
	idx := s.basisIndex(b, true)
	if board.Commit > baseAt {
		fail("VERSION_CONFLICT", board.ID)
	}
	if str(r, "op") == "submit" && !proposal {
		ensure(r["confirm"] == true, "confirm the change in input")
	}
	edits, explicit := rebindEdits(board, r)
	var protected, blockers []M
	inspect := func(o *Object) {
		if !o.Protected {
			return
		}
		row := s.protectionRow(o)
		protected = append(protected, row)
		if !s.canEdit(o) {
			blockers = append(blockers, row)
		}
	}
	inspect(board)
	changed := []string{}
	var implicit []*Object
	for _, cid := range board.Children {
		o := s.get(cid, s.at)
		if o.Commit > baseAt {
			fail("VERSION_CONFLICT", cid)
		}
		if !explicit[cid] {
			if !rebindLinks(o, idx, b.At) {
				continue
			}
			implicit = append(implicit, o)
		}
		inspect(o)
		changed = append(changed, cid)
	}
	if !proposal && len(blockers) > 0 {
		fail("PROTECTED", "换版涉及受保护的手改，请核对全部受阻对象。", M{
			"blockers": blockers, "options": []string{"由原作者处理自己的手改", "用 asCandidate=true 提交换版候选，经审阅后明确采用"},
		})
	}
	oldBasis := board.Basis
	board.Basis = b
	for i, link := range board.Refs {
		if link.Kind == "basis" {
			board.Refs[i] = Link{"basis", b.Target, s.get(b.Target, b.At).Version, b.At}
		}
	}
	result := M{}
	if structural {
		result = s.rebindLayout(board, r)
		s.validateEdit(board)
	} else {
		board.sceneLinks(idx, b.At)
	}
	s.save(board, "rebind")
	result["id"], result["version"], result["updatedShots"] = board.ID, board.Version, changed
	if len(protected) > 0 {
		result["protectedTargets"] = protected
	}
	if len(edits) > 0 {
		if proposal && str(r, "op") == "submit" {
			for _, edit := range edits {
				if edit["baseHash"] == nil {
					fail("BASE_REQUIRED", "supply baseHash from read or catalog", edit["target"])
				}
			}
		}
		result["written"] = s.edit(M{"op": r["op"], "edits": edits}, proposal, false)["written"]
	}
	for _, shot := range implicit {
		s.save(shot, "rebind")
	}
	if str(r, "op") == "preview" {
		content, refs := result["orderChanges"] != nil || result["inserted"] != nil, *oldBasis != *b || len(implicit) > 0 || result["inserted"] != nil
		written, _ := result["written"].([]M)
		for _, row := range written {
			content = content || row["contentChanged"] == true
			refs = refs || row["referencesChanged"] == true
		}
		previewChanges(result, content, refs)
		// Use both pinned scripts and shot identities to locate an upstream
		// change even when the new wording no longer matches the cut.
		old := s.get(board.ID, s.at)
		before := s.shotScript(old.Basis).locateCut(old, s.shotsAt(old, s.at))
		after := s.shotScript(board.Basis).locateCut(board, s.shotsAt(board, s.seq))
		changes, _ := scriptDelta(before.script, after.script, true)
		for _, delta := range changes {
			after.locateChange(delta, before)
		}
		result["scriptChanges"] = changes
	}
	return result
}
