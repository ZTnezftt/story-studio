package studio

import (
	"slices"
	"strings"
)

// Compare saved versions, never pending file bytes. Appending a new rule
// can change the meaning of earlier events, so the type of edit is only a
// reading aid. Only explicit local selections can exclude a text change.
func noteChange(before, after *Object, lines []int, selectors, original []string, whole bool) (M, bool) {
	a, b := str(before.Fields, "text"), str(after.Fields, "text")
	kind := "modifiedExisting"
	if tail, ok := strings.CutPrefix(b, a); ok {
		switch {
		case tail == "":
			kind = "unchangedText"
		case a == "", strings.HasSuffix(a, "\n"), strings.HasPrefix(tail, "\n"), strings.HasPrefix(tail, "\r\n"):
			kind = "appendedOnly"
		}
	}
	change := M{"fromVersion": before.Version, "toVersion": after.Version, "kind": kind}
	refsChanged := !slices.Equal(before.Refs, after.Refs)
	if refsChanged {
		change["refsChanged"] = true
	}
	if whole {
		change["wholeInput"] = true
	}
	changed := true
	if len(lines) != 0 {
		old, ok := selectedLines(a, lines)
		cur, valid := selectedLines(b, lines)
		changed = !ok || !valid || old != cur
		change["selectionChanged"] = changed
	}
	if len(selectors) != 0 {
		// The original selectors have already been validated. Deleted or
		// ambiguous headings now yield empty entries and require review.
		current, _ := SelectNoteSections(b, selectors)
		var affected []string
		for i, name := range selectors {
			if original[i] != current[i] {
				affected = append(affected, name)
			}
		}
		changed = len(affected) > 0
		change["selectionChanged"] = changed
		if changed {
			change["changedSections"] = affected
		}
	}
	return change, whole || refsChanged || changed
}
