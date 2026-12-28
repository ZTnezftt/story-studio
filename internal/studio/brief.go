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
