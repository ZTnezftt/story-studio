package studio

// A child has a stable identity, a display number, and (for shots) a
// stable scene key. Insertions can change the number without moving the
// child relative to the other existing members. A changed scene boundary
// can move a shot without changing any number.
type childPosition struct {
	number int
	scene  string
}

type placement struct {
	before, after childPosition
	relative      int
}

func (p placement) reordered() bool { return p.before.number != p.relative }
func (p placement) moved() bool     { return p.reordered() || p.before.scene != p.after.scene }

func (p placement) describe() M {
	return M{"from": p.before.number, "to": p.after.number, "reorderedTo": p.relative,
		"fromScene": p.before.scene, "toScene": p.after.scene}
}

type layout map[string]childPosition

// Validate the complete partition before indexing the saved children.
// Empty scenes are legal, missing and overlapping ranges are not.
func boardScenes(board *Object) []M {
	scenes := as[[]M](board.Fields["scenes"])
	remaining := len(board.Children)
	for _, scene := range scenes {
		count := integer(scene, "count")
		ensure(count >= 0 && count <= remaining, "invalid scene size")
		remaining -= count
	}
	ensure(remaining == 0, "scene sizes do not cover every shot")
	return scenes
}

func positions(parent *Object) layout {
	rows := make(layout, len(parent.Children))
	if parent.Kind == "storyboard" {
		i := 0
		for _, scene := range boardScenes(parent) {
			for range integer(scene, "count") {
				rows[parent.Children[i]] = childPosition{i + 1, str(scene, "key")}
				i++
			}
		}
	} else {
		for i, id := range parent.Children {
			rows[id] = childPosition{number: i + 1}
		}
	}
	return rows
}

// Return only existing members, so callers can treat additions separately.
func (before layout) compare(parent *Object) map[string]placement {
	after := positions(parent)
	shared := make(map[string]placement, len(before))
	for _, id := range parent.Children {
		if prev, ok := before[id]; ok {
			shared[id] = placement{prev, after[id], len(shared) + 1}
		}
	}
	return shared
}

func layoutChanges(before, after *Object) (bool, int) {
	var order bool
	moved := 0
	for _, change := range positions(before).compare(after) {
		order = order || change.reordered()
		if change.moved() {
			moved++
		}
	}
	return order, moved
}
