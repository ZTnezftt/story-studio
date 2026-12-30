package studio

import (
	"maps"
	"slices"
)

// Compare the final staged revisions with the saved cut, including implicit
// rebinds and inserts. Never infer success from the requested fields. The
// receipt describes this transaction even when replayed after another edit.
func (s *session) writeSummary(candidate bool) M {
	var created, unchanged, notes, refs int
	var shots, addedShots, moved, duration, picture int
	var order bool
	boards := map[string]bool{}
	for _, cur := range s.staged {
		shot := cur.Kind == "shot"
		if shot || cur.Kind == "storyboard" {
			boards[cur.Root] = true
		}
		if cur.Kind == "note" {
			notes++
		}
		if cur.Version == 1 {
			created++
			if shot {
				addedShots++
			}
			continue
		}
		old := s.get(cur.ID, s.at)
		links := !slices.Equal(old.Refs, cur.Refs) || enc(old.Basis) != enc(cur.Basis)
		children := !slices.Equal(old.Children, cur.Children)
		if !links && !children && enc(old.Fields) == enc(cur.Fields) {
			unchanged++
			continue
		}
		if links {
			refs++
		}
		// Compare the relative order of old members. Adding a shot can
		// shift every display number without reordering a single old shot.
		if children && len(old.Children) > 0 {
			prior := map[string]bool{}
			for _, id := range old.Children {
				prior[id] = true
			}
			same := 0
			changes := 0
			for _, id := range cur.Children {
				if prior[id] {
					if old.Children[same] != id {
						changes++
					}
					same++
				}
			}
			if same == len(old.Children) && changes > 0 {
				order = true
				if cur.Kind == "storyboard" {
					moved += changes
				}
			}
		}
		if shot {
			shots++
			if integer(old.Fields, "durationMs") != integer(cur.Fields, "durationMs") {
				duration++
			}
			if pictureChanged(old.Fields, cur.Fields) {
				picture++
			}
		}
	}
	total := len(s.staged)
	status := "changed"
	switch {
	case candidate:
		status = "candidate"
	case total == 0:
		status = "noRevision"
	case total == notes:
		status = "notesOnly"
	case total == unchanged:
		status = "metadataOnly"
	}
	out := M{"status": status, "objectCount": total, "created": created, "metadataOnly": unchanged,
		"referencesChanged": refs, "orderChanged": order}
	if len(boards) != 0 {
		out["boardCount"] = len(boards)
		out["shotsCreated"], out["shotsChanged"], out["shotsMoved"] = addedShots, shots, moved
		out["durationChanged"], out["pictureChanged"] = duration, picture
	}
	// Every affected board must pass the same duration bound, including in
	// a multi-board save. Bound the receipt sample independently of the check.
	if len(boards) > 0 {
		var reviewCount int
		var issues []M
		for _, id := range slices.Sorted(maps.Keys(boards)) {
			board := s.get(id, s.seq)
			review := s.boardReviewAt(board, s.seq)
			if len(boards) == 1 {
				out["episodeNumber"] = s.episodeLocation(board.Basis.Target, s.seq)["episodeNumber"]
				out["timing"] = review.timing
			}
			reviewCount += len(review.issues)
			for _, issue := range review.issues[:min(10-len(issues), len(review.issues))] {
				if len(boards) > 1 {
					issue["board"] = id
				}
				issues = append(issues, issue)
			}
		}
		out["reviewCount"] = reviewCount
		if len(issues) > 0 {
			out["review"] = issues
		}
	}
	if s.event.RequestID != "" {
		out["requestId"] = s.event.RequestID
	}
	return out
}
