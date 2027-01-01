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
		if len(old.Children) > 0 && (children || cur.Kind == "storyboard") {
			reordered, count := layoutChanges(old, cur)
			order = order || reordered
			if cur.Kind == "storyboard" {
				moved += count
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
		var warnings sceneWarnings
		for _, id := range slices.Sorted(maps.Keys(boards)) {
			board := s.get(id, s.seq)
			review := s.boardReviewAt(board, s.seq)
			s.checkSceneLinks(board, review.rows, len(boards) > 1, &warnings)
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
		if warnings.count > 0 {
			out["sceneWarningCount"], out["sceneWarnings"] = warnings.count, warnings.items
		}
		out["reviewCount"] = reviewCount
		if len(issues) > 0 {
			out["review"] = issues
		}
	}
	// Candidate object counts describe publication, but scene warnings
	// must describe the proposed cut, before adoption.
	if candidate && s.proposedSummary["sceneWarnings"] != nil {
		out["sceneWarningCount"] = s.proposedSummary["sceneWarningCount"]
		out["sceneWarnings"] = s.proposedSummary["sceneWarnings"]
	}
	if s.event.RequestID != "" {
		out["requestId"] = s.event.RequestID
	}
	return out
}

type sceneWarnings struct {
	count int
	items []M
}

// A scene needs a default scope only for shots without their own decision.
// Block and cue references alone do not set that scope in shot-context.
func needsSceneScope(rows []M) bool {
shots:
	for _, row := range rows {
		for _, link := range as[[]M](row["links"]) {
			switch link["kind"] {
			case "scene":
				continue shots
			case "added", "unlinked":
				if link["cue"] == nil {
					continue shots
				}
			}
		}
		return true
	}
	return false
}

// Use only the pinned episode's scene headers, never its dialogue or a
// newer script. A unique title is useful for navigation, not a saved link.
func (s *session) checkSceneLinks(board *Object, rows []M, multi bool, warnings *sceneWarnings) {
	var headers []*Object
	for i, sc := range boardScenes(board) {
		n := integer(sc, "count")
		shots := rows[:n]
		rows = rows[n:]
		if _, explicit := sc["scriptScenes"]; explicit || !needsSceneScope(shots) {
			continue
		}
		if headers == nil {
			basis := board.Basis
			ep := s.get(basis.Target, basis.At)
			headers = make([]*Object, 0, len(ep.Children))
			for _, id := range ep.Children {
				headers = append(headers, s.get(id, basis.At))
			}
		}
		match := sceneKeys(sc, headers)
		if match.source != "none" {
			continue
		}
		warnings.count++
		if len(warnings.items) >= 10 {
			continue
		}
		issue := M{"issue": "unmatchedScene", "sceneNumber": i + 1, "scene": sc["scene"]}
		if multi {
			issue["board"] = board.ID
		}
		if count := len(match.candidates); count > 0 {
			if count > 1 {
				issue["issue"] = "ambiguousScene"
			}
			issue["candidateCount"] = count
			issue["sceneCandidates"] = match.candidates[:min(10, count)]
		}
		warnings.items = append(warnings.items, issue)
	}
}
