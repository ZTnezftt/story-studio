package studio

// A rebind's basis identifies the episode, not a shot key namespace.
// Limit direct edits to existing members, then reuse the normal edit path
// for revision guards, protection, normalization and preview details.
func (s *session) rebindEdits(board *Object, r M) []M {
	members := make(map[string]bool, len(board.Children))
	for _, cid := range board.Children {
		members[cid] = true
	}
	edits := as[[]M](r["edits"])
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
	}
	return s.edit(M{"op": r["op"], "edits": edits}, false, false)["written"].([]M)
}
