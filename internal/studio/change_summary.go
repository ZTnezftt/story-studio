package studio

import (
	"maps"
	"slices"
)

// This is only a discovery aid. Neither matching actions nor an uninterrupted
// series of saves proves that the author intended a single editing round.
func boardAction(e *event) string {
	action := ""
	for _, c := range e.Changes {
		if c.After == 0 {
			continue
		}
		if c.Kind == "storyboard" {
			return c.Action
		}
		if c.Kind == "shot" {
			action = c.Action
		}
	}
	return action
}

func (s *session) recentBoards() M {
	end := s.at
	for end > 0 && boardAction(s.log.events[end]) == "" {
		end--
	}
	if end == 0 {
		return nil
	}
	last := s.log.events[end]
	action := boardAction(last)
	boards, shots := map[string]bool{}, map[string]bool{}
	after := end
	for after > 0 {
		e := s.log.events[after]
		if e.Actor != last.Actor || e.Op != last.Op || boardAction(e) != action {
			break
		}
		for _, c := range e.Changes {
			if c.After > 0 && (c.Kind == "storyboard" || c.Kind == "shot") {
				boards[c.Root] = true
				if c.Kind == "shot" {
					shots[c.ID] = true
				}
			}
		}
		after--
	}
	hint := M{"after": after, "through": end, "op": last.Op, "action": action, "actor": last.Actor,
		"boardCount": len(boards), "shotCount": len(shots), "commits": end - after}
	if after > 0 {
		e := s.log.events[after]
		hint["preceding"] = M{"commit": after, "op": e.Op, "boardAction": boardAction(e)}
	}
	return hint
}

// Changes are classified by evidence, never by the verb on a save. In
// particular, an edit can update only a pinned version, or only its read time.
func shotChange(old, cur *Object) string {
	switch {
	case old == nil:
		return "created"
	case enc(old.Fields) != enc(cur.Fields):
		return "content"
	case !slices.Equal(old.Refs, cur.Refs):
		if slices.EqualFunc(old.Refs, cur.Refs, func(a, b Link) bool {
			return a.Kind == b.Kind && a.Target == b.Target && a.Version == b.Version
		}) {
			return "pinOnly"
		}
		return "refsOnly"
	default:
		return "metadataOnly"
	}
}

// Parentage is immutable. Scope and episode identity follow ownership, not
// arbitrary reference edges or a short key reused under another screenplay.
func (s *session) ancestor(id, kind string, at int) string {
	for id != "" {
		v := s.revision(id, at, 0)
		if v == nil {
			break
		}
		if v.Kind == kind {
			return id
		}
		id = v.Parent
	}
	return ""
}

func (s *session) episodeLocation(id string, at int) M {
	ep := s.get(id, at)
	return M{"episode": id, "episodeNumber": position(s.get(ep.Parent, at), id), "screenplay": ep.Parent}
}

func (s *session) summarizeSave(e *event, changes []change) M {
	actions, kinds := map[string]int{}, map[string]int{}
	boards, episodes := map[string]M{}, map[string]M{}
	row := M{"commit": e.Seq, "op": e.Op, "actor": e.Actor, "time": e.Time, "requestId": e.RequestID,
		"changes": len(changes), "actions": actions, "kinds": kinds}
	for _, c := range changes {
		actions[c.Action]++
		if c.After == 0 {
			continue
		}
		kinds[c.Kind]++
		switch c.Kind {
		case "storyboard", "shot":
			loc := boards[c.Root]
			if loc == nil {
				b := s.get(c.Root, e.Seq)
				loc = s.episodeLocation(b.Basis.Target, e.Seq)
				loc["board"], loc["version"], loc["basisAt"] = b.ID, b.Version, b.Basis.At
				loc["shots"] = map[string][]string{}
				boards[c.Root] = loc
			}
			if c.Kind == "storyboard" {
				loc["action"] = c.Action
				if old := s.find(c.ID, e.Seq-1, 0); old != nil {
					loc["previousBasisAt"] = old.Basis.At
					if !slices.Equal(old.Children, s.get(c.ID, e.Seq).Children) {
						loc["orderChanged"] = true
					}
				}
			} else {
				cur := s.get(c.ID, e.Seq)
				change := shotChange(s.find(c.ID, e.Seq-1, 0), cur)
				shots := loc["shots"].(map[string][]string)
				shots[change] = append(shots[change], cur.Key)
			}
		case "episode", "scene", "block":
			id := s.ancestor(c.ID, "episode", e.Seq)
			if episodes[id] == nil {
				episodes[id] = s.episodeLocation(id, e.Seq)
			}
			episodes[id]["changes"] = integer(episodes[id], "changes") + 1
		}
	}
	for field, locations := range map[string]map[string]M{"boards": boards, "episodes": episodes} {
		if len(locations) > 0 {
			list := []M{}
			for _, id := range slices.Sorted(maps.Keys(locations)) {
				list = append(list, locations[id])
			}
			row[field] = list
		}
	}
	return row
}

// Page in whole saves, newest first. This endpoint deliberately does not
// supply a changes cursor. It cannot acknowledge unread individual objects.
func (s *session) changeSummary(r M, space string, limit int) M {
	after, through, offset := integer(r, "after"), s.at, integer(r, "offset")
	if r["through"] != nil {
		through = integer(r, "through")
	}
	if after < 0 || through < after || through > s.at || offset < 0 {
		fail("CURSOR_INVALID", "outside history")
	}
	target := str(r, "target")
	var root *revision
	if r["target"] != nil {
		root = s.revision(need(r, "target"), through, 0)
		if root == nil || space != "both" && space != root.Space {
			fail("NOT_FOUND", "unknown content")
		}
	}
	out := M{"after": after, "through": through, "workspace": space}
	rows := []M{}
	skipped := 0
	for j := through; j > after; j-- {
		e := s.log.events[j]
		if actor := str(r, "actor"); actor != "" && actor != e.Actor {
			continue
		}
		selected := []change{}
		for _, c := range e.Changes {
			if space != "both" && space != c.Space {
				continue
			}
			if root != nil && c.ID != target && s.ancestor(c.ID, root.Kind, j) != target {
				continue
			}
			selected = append(selected, c)
		}
		if len(selected) == 0 {
			continue
		}
		if skipped < offset {
			skipped++
			continue
		}
		if len(rows) == limit {
			next := maps.Clone(r)
			delete(next, "requestId")
			next["through"], next["offset"], next["limit"] = through, offset+limit, limit
			out["next"] = next
			break
		}
		rows = append(rows, s.summarizeSave(e, selected))
	}
	out["items"] = rows
	return out
}
