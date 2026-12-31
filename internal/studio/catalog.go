package studio

import (
	"maps"
	"strings"
)

// A page describes one committed state. The envelope's commit can be newer.
func (s *session) page(at, offset, limit int, items []M) M {
	out := M{"project": s.uid, "title": s.title, "at": at}
	if len(items) > limit {
		out["nextOffset"] = offset + limit
		items = items[:limit]
	}
	out["items"] = items
	return out
}

// Catalog is a read model, independent of file paths and UI layout.
// A parent query uses that version's order, not object creation order.
func (s *session) catalog(r M, at, limit int) M {
	offset := integer(r, "offset")
	target, parent, kind, typ := str(r, "target"), str(r, "parent"), str(r, "kind"), str(r, "type")
	ensure(offset >= 0, "invalid offset")
	var fields map[string]bool
	if raw, ok := r["fields"]; ok {
		fields = map[string]bool{}
		for _, name := range as[[]string](raw) {
			switch name {
			case "id", "root", "parent", "kind", "type", "key", "version", "commit", "hash",
				"protected", "childCount", "children", "position", "data", "refs", "refPins", "title":
				fields[name] = true
			default:
				fail("INVALID_REQUEST", "unknown catalog field "+name)
			}
		}
		ensure(len(fields) > 0, "choose at least one catalog field")
	}
	ensure(str(r, "workspace") == "" || str(r, "workspace") == "creative", "catalog is public")
	ensure(r["version"] == nil || (target != "" && integer(r, "version") > 0 && r["at"] == nil), "version requires a target and cannot be combined with at")
	if target != "" || parent != "" {
		ensure((target == "") != (parent == "") && kind == "" && typ == "", "use target, parent or filters separately")
	}
	// Keep the usual short-drama episode and board indexes in one page.
	// A caller's explicit page size and all other collection defaults stand.
	if r["limit"] == nil && (kind == "episode" || kind == "storyboard") {
		limit = 100
	}
	objects := []*Object{}
	switch {
	case target != "":
		ensure(offset == 0, "offset not allowed with target")
		o := s.find(target, at, integer(r, "version"))
		if o == nil || o.space() != "creative" || o.Kind == "type" {
			failAt("NOT_FOUND", "/target", "unknown content")
		}
		if r["version"] != nil {
			at = o.Commit
		}
		objects = append(objects, o)
	case parent != "":
		o := s.find(parent, at, 0)
		if o == nil || o.space() != "creative" || o.Kind == "type" {
			failAt("NOT_FOUND", "/parent", "unknown parent")
		}
		if r["limit"] == nil && o.Kind == "screenplay" {
			limit = 100
		}
		if offset < len(o.Children) {
			ids := o.Children[offset:min(len(o.Children), offset+limit+1)]
			for _, id := range ids {
				objects = append(objects, s.get(id, at))
			}
			ensure(len(objects) == len(ids), "missing child in snapshot")
		}
	default:
		// A kind selector searches all levels, otherwise list only roots.
		if typ != "" {
			ensure(slug.MatchString(typ) && (kind == "" || kind == "asset"), "type is for custom assets")
			kind = "asset"
		}
		skipped := 0
		for _, id := range s.log.order {
			c := s.log.versions[id][0]
			if c.seq > at || c.Space != "creative" || c.Kind == "type" || kind == "" && c.Parent != "" || kind != "" && kind != c.Kind || typ != "" && !strings.HasPrefix(id, "assets/"+typ+"/") {
				continue
			}
			if skipped < offset {
				skipped++
				continue
			}
			objects = append(objects, s.get(id, at))
			if len(objects) > limit {
				break
			}
		}
	}
	// A revision identifies one immutable target at one version. A page of
	// usage records often points to the same cards thousands of times.
	hashes := map[*revision]string{}
	items := make([]M, 0, len(objects))
	for i, o := range objects {
		t := o.Kind
		var data any = o.Fields
		if o.Kind == "asset" {
			_, t = typedID(o.ID)
			data = o.Fields["data"]
		}
		row := M{"id": o.ID, "root": o.Root, "parent": o.Parent, "kind": o.Kind, "type": t, "key": o.Key,
			"version": o.Version, "commit": o.Commit, "protected": o.Protected, "childCount": len(o.Children), "data": data}
		if fields["children"] {
			row["children"] = append([]string{}, o.Children...)
		}
		if full := fields == nil || fields["refs"]; full || fields["refPins"] {
			refs := make([]M, 0, len(o.Refs))
			pins := make([]M, 0, len(o.Refs))
			for _, l := range o.Refs {
				version := s.revision(l.Target, at, l.Version)
				observed := s.revision(l.Target, at, 0)
				checkArchive(version != nil && observed != nil, "invalid reference in "+o.ID)
				ref := M{"target": l.Target, "kind": l.Kind, "version": l.Version, "at": l.At, "observedVersion": observed.After}
				if full {
					if _, ok := hashes[version]; !ok {
						hashes[version] = s.find(l.Target, at, l.Version).Hash()
					}
					ref["hash"] = hashes[version]
					refs = append(refs, ref)
				}
				if fields["refPins"] {
					if full {
						ref = maps.Clone(ref)
						delete(ref, "hash")
					}
					pins = append(pins, ref)
				}
			}
			if full {
				row["refs"] = refs
			}
			if fields["refPins"] {
				row["refPins"] = pins
			}
		}
		if fields == nil || fields["hash"] {
			row["hash"] = o.Hash()
		}
		if fields["title"] {
			row["title"] = str(o.Fields, "title")
		}
		if parent != "" {
			row["position"] = offset + i + 1
		}
		if fields != nil {
			for k := range row {
				if !fields[k] {
					delete(row, k)
				}
			}
		}
		if r["includeFormal"] == true && formalScope(o.Kind) != "" {
			summaryAt := at
			// Include the approval itself when reading that named version.
			if r["formalVersion"] != nil && target != "" {
				summaryAt = at + 1
			}
			row["formal"] = s.formalSummary(o, summaryAt)
		}
		items = append(items, row)
	}
	return s.page(at, offset, limit, items)
}

// History shows object revisions only. Candidate and release events belong
// to changes. Parent membership is immutable in this schema. A version's
// sequence bound also excludes descendants inserted after the chosen commit.
func (s *session) history(r M, space string, at, limit int) M {
	target := need(r, "target")
	offset, after := integer(r, "offset"), integer(r, "after")
	ensure(offset >= 0 && after >= 0 && after <= at, "invalid history range")
	scope := str(r, "scope")
	if scope == "" {
		scope = "object"
	}
	ensure(scope == "object" || scope == "tree", "scope must be object or tree")
	root := s.find(target, at, 0)
	if root == nil || space != "both" && root.space() != space {
		fail("NOT_FOUND", "unknown content")
	}
	include := map[string]bool{}
	var visit func(*Object)
	visit = func(o *Object) {
		if include[o.ID] {
			return
		}
		include[o.ID] = true
		if scope == "tree" {
			for _, id := range o.Children {
				visit(s.get(id, at))
			}
		}
	}
	visit(root)
	changes := []M{}
	skipped := 0
	for j := at; j > after && len(changes) <= limit; j-- {
		e := s.log.events[j]
		for n := len(e.Changes) - 1; n >= 0 && len(changes) <= limit; n-- {
			c := e.Changes[n]
			if !include[c.ID] || c.After == 0 || c.Space != root.space() {
				continue
			}
			if skipped < offset {
				skipped++
				continue
			}
			changes = append(changes, M{"id": c.ID, "version": c.After, "commit": e.Seq, "action": c.Action, "actor": e.Actor, "time": e.Time})
		}
	}
	out := s.page(at, offset, limit, changes)
	out["target"] = target
	out["scope"] = scope
	return out
}

func objectID(id string) bool {
	return len(id) == 24 && strings.Trim(id, "0123456789abcdef") == ""
}

// PublicID accepts only identifiers issued by build and public edits.
func PublicID(id string) bool {
	kind, _ := typedID(id)
	return kind == "asset" || kind == "type" || objectID(id) ||
		strings.HasPrefix(id, "comments/") && notePath(id)
}
