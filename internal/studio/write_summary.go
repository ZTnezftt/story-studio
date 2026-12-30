package studio

import "slices"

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
		// Insertion adds children, while order is a permutation.
		if children && len(cur.Children) == len(old.Children) {
			order = true
			if cur.Kind == "storyboard" {
				for i, id := range cur.Children {
					if old.Children[i] != id {
						moved++
					}
				}
			}
		}
		if shot {
			shots++
			if integer(old.Fields, "durationMs") != integer(cur.Fields, "durationMs") {
				duration++
			}
			if visualText(old.Fields) != visualText(cur.Fields) {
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
	if len(boards) == 1 {
		for id := range boards {
			board := s.get(id, s.seq)
			out["episodeNumber"] = s.episodeLocation(board.Basis.Target, s.seq)["episodeNumber"]
		}
	}
	if s.event.RequestID != "" {
		out["requestId"] = s.event.RequestID
	}
	return out
}
