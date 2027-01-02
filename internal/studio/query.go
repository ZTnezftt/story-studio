package studio

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

func asJSON(t string) { ensure(json.Valid([]byte(t)), "expected JSON note text") }
func readAt(r M, max int) int {
	if r["at"] == nil || str(r, "at") == "current" {
		return max
	}
	n := integer(r, "at")
	ensure(n >= 0 && n <= max, "invalid at")
	return n
}
func (s *session) query(op string, r M) M {
	target := str(r, "target")
	space := str(r, "workspace")
	if space == "" {
		space = "creative"
	}
	ensure(space == "both" || space == "creative" || space == "internal", "workspace")
	limit := integer(r, "limit")
	if limit == 0 {
		limit = 40
		// Detailed search includes locations and possibly linked shot
		// samples. Keep the first page small without discarding matches.
		if op == "search" && r["summaryOnly"] != true && r["duplicates"] != true && r["groupBy"] == nil {
			limit = 8
		}
		if op == "handoff" {
			limit = 3
		}
		if op == "episode-context" {
			limit = 8
		}
	}
	ensure(limit > 0 && limit <= 1000, "limit 1..1000")
	if r["formalVersion"] != nil && op != "export" {
		s.formalSelector(r, op)
	}
	at := readAt(r, s.at)
	switch op {
	case "media-list":
		return s.mediaList(r, at, limit)
	case "media-read":
		return s.mediaRead(r, at)
	case "media-check":
		return s.mediaCheck(r, at)
	case "formal-versions":
		return s.formalVersions(r, at, limit)
	case "formal-diff":
		return s.formalDiff(r, at, limit)
	case "brief":
		ensure(at == s.at, "brief is current only")
		return s.brief(limit)
	case "handoff":
		ensure(at == s.at && (r["workspace"] == nil || space == "both"), "handoff is current and covers both workspaces")
		return s.handoff(r, limit)
	case "episode-context":
		ensure(at == s.at && (r["workspace"] == nil || space == "both"), "episode-context is current and covers both workspaces")
		return s.episodeBrief(r, limit)
	case "catalog":
		return s.catalog(r, at, limit)
	case "locate":
		ensure(r["at"] == nil && r["version"] == nil, "locate uses the checkout basis")
		return s.locate(r)
	case "history":
		return s.history(r, space, at, limit)
	case "assets", "types":
		ensure(at == s.at, "list current assets only")
		return s.assets(r, limit)
	case "init", "overview", "list", "search":
		out := M{"title": s.title, "project": s.uid}
		if op == "list" && target != "" {
			parent := s.get(target, at)
			offset := integer(r, "offset")
			ensure(offset >= 0, "offset")
			rows := []M{}
			for i := offset; i < len(parent.Children); i++ {
				if len(rows) == limit {
					out["nextOffset"] = i
					break
				}
				o := s.get(parent.Children[i], at)
				if space != "both" && space != o.space() || str(r, "kind") != "" && str(r, "kind") != o.Kind {
					continue
				}
				label := ""
				for _, field := range []string{"title", "text", "visual", "location"} {
					label = str(o.Fields, field)
					if field == "visual" && o.Kind == "shot" {
						label = visualText(o.Fields)
					}
					if label != "" {
						break
					}
				}
				if chars := []rune(label); len(chars) > 120 {
					label = string(chars[:120])
				}
				rows = append(rows, M{"id": o.ID, "key": o.Key, "kind": o.Kind, "root": o.Root, "version": o.Version, "commit": o.Commit, "excerpt": label, "position": i + 1})
			}
			out["items"] = rows
			return out
		}
		ensure(op == "search" || at == s.at, "historical reads require a specific target")
		offset := integer(r, "offset")
		ensure(offset >= 0, "offset")
		q := ""
		countOnly, summary := r["countOnly"] == true, r["summaryOnly"] == true
		var locations *searchLocations
		if op == "search" {
			out["at"] = at
			locations = &searchLocations{s: s, at: at, parents: map[string]*Object{}, paragraphs: map[string]int{}, layouts: map[string]layout{}}
			if r["groupBy"] == "board" {
				summary = true
			}
			if r["duplicates"] == true {
				ensure(!summary && !countOnly, "duplicates cannot be combined with summaryOnly or countOnly")
				return locations.duplicates(r, out, space, offset, limit)
			}
			ensure(!countOnly || !summary && r["offset"] == nil && r["limit"] == nil, "countOnly cannot be combined with summaryOnly, offset or limit")
			q = need(r, "q")
		}
		rows := []M{}
		var matches []*Object
		skipped := 0
		for _, id := range s.log.order {
			c := s.log.versions[id][0]
			if c.seq > at || space != "both" && space != c.Space || op != "search" && c.Parent != "" || str(r, "kind") != "" && str(r, "kind") != c.Kind || str(r, "root") != "" && str(r, "root") != c.Root {
				continue
			}
			if countOnly && strings.Contains(id, q) {
				skipped++
				continue
			}
			o := s.get(id, at)
			parts := o.searchValues()
			if q != "" && !strings.Contains(id, q) && !slices.ContainsFunc(parts, func(s string) bool { return strings.Contains(s, q) }) {
				continue
			}
			if countOnly || skipped < offset {
				skipped++
				continue
			}
			row := M{"id": id, "kind": o.Kind, "root": o.Root, "version": o.Version}
			if !summary {
				row["commit"], row["excerpt"] = o.Commit, o.excerpt(strings.Join(parts, "\n"), q)
			}
			rows = append(rows, row)
			matches = append(matches, o)
			if len(rows) > limit {
				break
			}
		}
		if countOnly {
			out["count"] = skipped
			return out
		}
		if len(rows) > limit {
			out["nextOffset"] = offset + limit
			rows = rows[:limit]
		}
		if r["groupBy"] == "board" && locations != nil {
			out["groupBy"], out["items"] = "board", locations.boards(matches[:len(rows)])
			return out
		}
		if locations != nil {
			for i, row := range rows {
				if loc := locations.locate(matches[i]); len(loc) > 0 {
					if summary {
						for _, key := range []string{"board", "episode", "scene", "sceneKey", "screenplay"} {
							delete(loc, key)
						}
					}
					row["location"] = loc
				}
			}
			if !summary {
				locations.linkShots(rows)
			}
		}
		out["items"] = rows
		return out
	case "read", "checkout":
		need(r, "target")
		o := s.find(target, at, integer(r, "version"))
		if o == nil {
			failAt("NOT_FOUND", "/target", target)
		}
		if integer(r, "version") > 0 {
			at = o.Commit
		}
		out := M{"object": o, "hash": o.Hash()}
		if n := draftNumber(o.ID); n > 0 && at == s.at && r["formalVersion"] == nil {
			out["draftReview"] = s.draftReview(o, n)
		}
		if r["formalVersion"] != nil {
			out["formalVersion"], out["at"] = r["formalVersion"], at
			if shape[o.Kind] != "" {
				out["tree"] = s.assemble(o, at, nil)
			}
		}
		if rows := s.noteRefRows(o, at); len(rows) > 0 {
			if r["formalVersion"] != nil {
				pinnedNotesOnly(rows)
			}
			out["referencedNotes"] = rows
		}
		if name := str(r, "as"); name != "" || op == "checkout" && !isDoc(o.Kind) {
			p := s.product(o, at)
			ensure(str(p, "format") != "" && (name == "" || name == str(p, "format")), "expected document root or episode and matching format")
			out["product"] = p
			contents := p
			if o.Kind == "episode" {
				contents = as[[]M](p["episodes"])[0]
			}
			out["basis"] = checkoutBasis{
				Basis:    Basis{Project: s.uid, Target: target, At: at, Snapshot: s.fingerprint(o, contents, at)},
				EditHead: s.editHead(at),
			}
		}
		return out
	case "diff":
		old := s.find(target, at, integer(r, "from"))
		n := s.find(target, at, integer(r, "to"))
		if old == nil || n == nil {
			fail("NOT_FOUND", target)
		}
		return M{"before": old, "after": n}
	case "changes":
		after := integer(r, "after")
		through := s.at
		if r["through"] != nil {
			through = integer(r, "through")
		}
		if after < 0 || after > through || through > s.at {
			fail("CURSOR_INVALID", "outside history")
		}
		pos := integer(r, "offset")
		ensure(pos >= 0, "cursor offset")
		actor := str(r, "actor")
		var rows = []M{}
		skipped := 0
		for j := after + 1; j <= through && len(rows) <= limit; j++ {
			e := s.log.events[j]
			if actor != "" && e.Actor != actor {
				continue
			}
			for n, c := range e.Changes {
				if space != "both" && space != c.Space || target != "" && target != c.ID {
					continue
				}
				if skipped < pos {
					skipped++
					continue
				}
				row := eventRow(e, n)
				row["requestId"] = e.RequestID
				row["reason"] = e.Reason
				rows = append(rows, row)
				if len(rows) > limit {
					break
				}
			}
		}
		out := M{"through": through}
		if len(rows) > limit {
			out["next"] = M{"op": "changes", "after": after, "offset": pos + limit, "through": through, "limit": limit, "workspace": space, "actor": actor, "target": target}
			rows = rows[:limit]
		}
		out["items"] = rows
		return out
	case "refs":
		return s.exactRefs(r, space, at, limit)
	case "batch-refs":
		return s.batchRefs(r, space, at, limit)
	case "change-summary":
		return s.changeSummary(r, space, limit)
	case "shot-context":
		return s.shotContext(r, at, limit)
	case "export":
		return s.export(r, false)
	case "original", "receipt", "proposal", "released":
		if op != "receipt" {
			ensure(strings.TrimSpace(target) != "", "target is required for "+op+" (use the "+map[string]string{"original": "novel", "proposal": "candidate", "released": "release"}[op]+" ID)")
		}
		if op != "proposal" && op != "original" && at != s.at {
			fail("INVALID_REQUEST", "historical at is unsupported for this operation")
		}
		switch op {
		case "original":
			if text, ok := s.log.originals[target]; ok && s.revision(target, at, 0) != nil {
				return M{"content": text}
			}
		case "receipt":
			if e := s.log.byRequest[need(r, "requestId")]; e != nil {
				return M{"record": as[M](e.Receipt), "state": ""}
			}
		case "proposal":
			return s.reviewProposal(target, at, space)
		case "released":
			if e := s.log.releases[target]; e != nil {
				return M{"content": e.Content, "manifest": as[M](e.Manifest)}
			}
			fail("NOT_FOUND", "unknown release ID, use the id returned by release", target)
		}
		fail("NOT_FOUND", target)
	default:
		fail("INVALID_REQUEST", fmt.Sprintf("unknown operation %q", strings.TrimSpace(op)))
	}
	return nil
}

// Keep the matching characters in view without splitting a Unicode rune.
func excerptAround(text, q string) string {
	const size = 120
	chars := []rune(text)
	if len(chars) <= size {
		return text
	}
	start := 0
	if i := strings.Index(text, q); i > 0 {
		start = max(0, utf8.RuneCountInString(text[:i])-max(0, size-utf8.RuneCountInString(q))/2)
	}
	start = min(start, len(chars)-size)
	return string(chars[start : start+size])
}

func (o *Object) excerpt(plain, q string) string {
	if q != "" && strings.HasPrefix(o.ID, "workspace/drafts/剧本/") {
		if d := readContextDraft(o); d != nil {
			for _, scene := range d.Episode.Scenes {
				for _, block := range scene.Blocks {
					if line := str(block, "text"); strings.Contains(line, q) {
						return excerptAround(line, q)
					}
				}
			}
		}
	}
	if q != "" && !strings.Contains(plain, q) {
		return excerptAround(o.ID, q)
	}
	return excerptAround(plain, q)
}

// Search actual values, not the spelling of JSON keys, delimiters or
// escapes. Keep fields separate so matches cannot span unrelated values.
// Stable traversal makes excerpts reproducible for nested asset data.
func appendSearchValues(values []string, v any) []string {
	switch x := v.(type) {
	case string:
		if x != "" {
			values = append(values, x)
		}
	case json.Number, bool:
		values = append(values, fmt.Sprint(x))
	case []any:
		for _, child := range x {
			values = appendSearchValues(values, child)
		}
	case M:
		for _, key := range slices.Sorted(maps.Keys(x)) {
			values = appendSearchValues(values, x[key])
		}
	}
	return values
}

func (o *Object) searchValues() []string {
	var text []string
	switch o.Kind {
	case "asset", "type":
		return appendSearchValues(text, o.Fields["data"])
	case "shot":
		text = append(text, nonempty(o.Fields, "start", "action", "end", "size", "angle", "move", "notes", "sound")...)
	case "storyboard":
		for _, sc := range as[[]M](o.Fields["scenes"]) {
			text = append(text, str(sc, "scene"))
		}
	}
	text = append(text, nonempty(o.Fields, "title", "summary", "speaker", "text", "location", "synopsis")...)
	text = appendSearchValues(text, o.Fields["audio"])
	return appendSearchValues(text, o.Fields["cast"])
}
