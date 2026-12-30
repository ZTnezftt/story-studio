package studio

import (
	"slices"
	"sort"

	"story.studio/headless/third_party/docdb"
)

// A clean head has a reverse index. For a historical cut or pending disk
// edits, read the saved revisions once for the whole batch, never per target.
func (s *session) incomingRefs(targets map[string][]M, space string, at int) {
	if len(targets) == 0 {
		return
	}
	candidates := s.log.order
	if at == s.at && len(s.status()) == 0 && len(s.view.Diagnostics()) == 0 {
		candidates = nil
		seen := map[string]bool{}
		for target := range targets {
			opts := docdb.PageOptions{Limit: 500}
			for {
				page, err := s.reader.IncomingIDs(target, opts)
				must(err)
				for _, id := range page.Items {
					if !seen[id] {
						candidates = append(candidates, id)
						seen[id] = true
					}
				}
				if !page.HasMore {
					break
				}
				opts.Cursor = page.Next
			}
		}
	}
	for _, id := range candidates {
		v := s.revision(id, at, 0)
		if v == nil || space != "both" && v.Space != space {
			continue
		}
		for _, link := range s.get(id, at).Refs {
			if _, ok := targets[link.Target]; ok {
				targets[link.Target] = append(targets[link.Target], M{"id": id, "version": v.After, "kind": link.Kind, "usesVersion": link.Version, "at": link.At})
			}
		}
	}
	for _, links := range targets {
		sort.SliceStable(links, func(i, j int) bool {
			if links[i]["id"] == links[j]["id"] {
				return str(links[i], "kind") < str(links[j], "kind")
			}
			return str(links[i], "id") < str(links[j], "id")
		})
	}
}

func userPage(data M, links []M, version, offset, limit int) {
	users := []M{}
	skipped := 0
	for _, link := range links {
		if version != 0 && link["usesVersion"] != version {
			continue
		}
		if skipped < offset {
			skipped++
			continue
		}
		if len(users) == limit {
			data["nextOffset"] = offset + limit
			break
		}
		users = append(users, link)
	}
	data["users"] = users
}

func (s *session) exactRefs(r M, space string, at, limit int) M {
	target, version, offset := need(r, "target"), integer(r, "version"), integer(r, "offset")
	ensure(offset >= 0, "offset")
	o := s.find(target, at, version)
	if o == nil {
		failAt("NOT_FOUND", "/target", target)
	}
	incoming := map[string][]M{target: nil}
	s.incomingRefs(incoming, space, at)
	data := M{"sources": append([]Link{}, o.Refs...)}
	userPage(data, incoming[target], version, offset, limit)
	return data
}

// The input order is the result order. Each missing selection is recoverable
// on its own. Invalid syntax rejects the request before scanning the graph.
func (s *session) batchRefs(r M, space string, at, limit int) M {
	direction := str(r, "direction")
	if r["direction"] == nil {
		direction = "both"
	}
	ensure(slices.Contains([]string{"in", "out", "both"}, direction), "direction must be in, out or both")
	entries := as[[]any](r["targets"])
	ensure(len(entries) > 0 && len(entries) <= 500, "targets requires 1..500 IDs or {target,version,offset} objects")
	incoming := map[string][]M{}
	rows := []M{}
	missing := 0
	for _, entry := range entries {
		spec, _ := entry.(M)
		if id, ok := entry.(string); ok {
			spec = M{"target": id}
		}
		for key, v := range spec {
			ensure(v != nil && (key == "target" || key == "version" || key == "offset"), "invalid targets field: "+key)
		}
		target, version, offset := need(spec, "target"), integer(spec, "version"), integer(spec, "offset")
		ensure(version >= 0 && offset >= 0 && (direction != "out" || spec["offset"] == nil), "use nonnegative version and offset; offset is only for users")
		row := M{"target": target}
		if version > 0 {
			row["version"] = version
		}
		if offset > 0 {
			row["offset"] = offset
		}
		rows = append(rows, row)
		o := s.find(target, at, version)
		if o == nil || space != "both" && space != o.space() {
			row["error"] = "NOT_FOUND"
			missing++
			continue
		}
		row["resolvedVersion"] = o.Version
		if direction != "in" {
			sources := []Link{}
			for _, link := range o.Refs {
				if v := s.revision(link.Target, at, link.Version); v != nil && (space == "both" || space == v.Space) {
					sources = append(sources, link)
				}
			}
			row["sources"] = sources
		}
		if direction != "out" {
			incoming[target] = nil
		}
	}
	s.incomingRefs(incoming, space, at)
	for _, row := range rows {
		if row["error"] == nil && direction != "out" {
			userPage(row, incoming[str(row, "target")], integer(row, "version"), integer(row, "offset"), limit)
		}
	}
	return M{"at": at, "workspace": space, "direction": direction, "items": rows, "missingCount": missing}
}
