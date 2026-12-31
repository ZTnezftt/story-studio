package studio

import "story.studio/headless/third_party/docdb"

func eventRow(e *event, n int) M {
	c := e.Changes[n]
	row := M{"commit": e.Seq, "item": n + 1, "id": c.ID, "workspace": c.Space, "action": c.Action, "before": c.Before, "after": c.After, "actor": e.Actor, "time": e.Time}
	if f := e.Finalization; f != nil {
		row["formalVersion"] = f.Number
		row["revision"] = f.Revision
	}
	return row
}
func (s *session) impactCount() int {
	p, err := s.reader.Find(docdb.Query{Filter: M{"$refsChanged": true}, CountOnly: true})
	must(err)
	return p.Total
}

// This is an entry point, not a stored handoff or a propagation decision.
func (s *session) brief(limit int) M {
	counts := map[string]int{}
	for _, id := range s.log.order {
		counts[s.log.versions[id][0].Kind]++
	}
	candidates, recent := []M{}, []M{}
	pending := 0
	for j := s.at; j > 0; j-- {
		e := s.log.events[j]
		if p := e.Proposal; p != nil && s.proposalState(p.ID, s.at) == "open" {
			pending++
			if len(candidates) < limit {
				candidates = append(candidates, M{"id": p.ID, "commit": j})
			}
		}
		for n := len(e.Changes) - 1; n >= 0 && len(recent) < limit; n-- {
			recent = append(recent, eventRow(e, n))
		}
	}
	return M{"project": s.uid, "title": s.title, "through": s.at, "lock": s.currentLease().info(), "counts": counts,
		"openCount": pending, "open": candidates, "recent": recent, "dbVersion": dbVersion, "storage": engine,
		"pendingFiles": s.status(), "changedReferences": s.impactCount(), "diagnosticCount": len(s.view.Diagnostics())}
}

// An explicit sample always advertises the full count and whether rows were
// omitted. A client can reopen status even when the saved sequence is stable.
func sampleRows[T any](out M, field, count string, rows []T, n int) {
	out[count] = len(rows)
	out[field] = rows[:min(len(rows), n)]
	if len(rows) > n {
		out[field+"Truncated"] = true
	}
}

func sampleBrief(out M, limit int) {
	for _, k := range []string{"recent", "open"} {
		rows := out[k].([]M)
		out[k] = rows[:min(len(rows), limit)]
		if len(rows) > limit {
			out[k+"Truncated"] = true
		}
	}
	sampleRows(out, "pendingFiles", "pendingCount", out["pendingFiles"].([]fileState), limit)
	if out["openCount"].(int) > limit {
		out["openTruncated"] = true
	}
}

func sampleGit(out M, state docdb.GitState, limit int) {
	state.Staged = state.Staged[:min(len(state.Staged), limit)]
	out["git"] = state
	if state.StagedCount > len(state.Staged) {
		out["stagedTruncated"] = true
	}
}

// Produce one read-only entry point for the three clocks. The diff summary
// deliberately has no cursor: it has not consumed page one of a review.
func (s *session) handoff(r M, limit int) M {
	out := s.brief(limit)
	sampleBrief(out, limit)
	paths, choices := s.planningPaths(r, nil)
	// Report the selected config independently of plan coverage and sampling.
	if path := paths.Config; path != "" {
		row := M{"id": path}
		if v := s.revision(path, s.at, 0); v != nil {
			row["version"] = v.After
			if s.dirty(path) {
				row["pending"] = true
			}
		} else {
			row["missing"] = true
			if s.actual[path] != "" {
				row["pending"] = true
			}
		}
		out["config"] = row
	}
	planningIDs := map[string]bool{paths.Config: true, paths.Plan: true}
	if len(choices) > 1 {
		clear(planningIDs)
		for _, pair := range choices {
			planningIDs[pair.Config], planningIDs[pair.Plan] = true, true
		}
	}
	if len(choices) > 1 {
		sampleRows(out, "planningChoices", "planningChoiceCount", choices, limit)
	} else if plan := s.planProgress(paths, limit); plan != nil {
		out["planProgress"] = plan
	}
	if drafts := s.draftProgress(limit); drafts != nil {
		out["draftProgress"] = drafts
	}
	if hint := s.recentBoards(); hint != nil {
		out["recentBoardHint"] = hint
	}
	st, err := s.db.FullStatus()
	must(err)
	sampleGit(out, st.Git, limit)
	sampleRows(out, "diagnostics", "diagnosticCount", st.Diagnostics, limit)
	diff, err := s.db.Diff(docdb.DiffOptions{Limit: 1})
	must(err)
	base := st.Git.Version
	if base == "" {
		base = "empty"
	}
	if base != diff.From || diff.FileCount != st.ChangeCount {
		fail("VERSION_CONFLICT", "formal baseline changed, repeat handoff")
	}
	out["diff"] = M{"from": diff.From, "to": diff.To, "fileCount": diff.FileCount, "objectCount": diff.ObjectCount}
	out["incomplete"] = diff.Incomplete || st.Incomplete || st.DiagnosticCount != 0
	after := integer(r, "after")
	if after < 0 || after > s.at {
		fail("CURSOR_INVALID", "outside history")
	}
	counts := map[string]int{}
	planning := []M{}
	total := 0
	for _, e := range s.log.events[1:] {
		total += len(e.Changes)
		if r["after"] != nil && e.Seq > after {
			for i, c := range e.Changes {
				counts[c.Space]++
				if planningIDs[c.ID] {
					planning = append(planning, eventRow(e, i))
				}
			}
		}
	}
	out["recentCount"] = total
	if total > limit {
		out["recentTruncated"] = true
	}
	if r["after"] != nil {
		out["saved"] = M{"after": after, "through": s.at, "commits": s.at - after, "changes": counts}
		sampleRows(out, "planningChanges", "planningChangeCount", planning, limit)
	}
	expand := []string{}
	if out["pendingCount"].(int) > 0 || out["incomplete"] == true || st.Git.StagedCount > 0 {
		expand = append(expand, "status")
	}
	if s.at > after {
		expand = append(expand, "changes")
	}
	if diff.FileCount > 0 || diff.ObjectCount > 0 {
		expand = append(expand, "project-diff")
	}
	if out["changedReferences"].(int) > 0 {
		expand = append(expand, "impact")
	}
	if out["openCount"].(int) > 0 {
		expand = append(expand, "proposal")
	}
	out["expand"] = expand
	return out
}
