package studio

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"story.studio/headless/third_party/docdb"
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
		ensure(at == s.at, "historical reads require a specific target")
		q := ""
		if op == "search" {
			q = need(r, "q")
		}
		offset := integer(r, "offset")
		ensure(offset >= 0, "offset")
		rows := []M{}
		skipped := 0
		for _, id := range s.log.order {
			c := s.log.versions[id][0]
			if space != "both" && space != c.Space || op != "search" && c.Parent != "" || str(r, "kind") != "" && str(r, "kind") != c.Kind || str(r, "root") != "" && str(r, "root") != c.Root {
				continue
			}
			o := s.get(id, at)
			plain := o.plain()
			if q != "" && !strings.Contains(plain, q) && !strings.Contains(id, q) {
				continue
			}
			if skipped < offset {
				skipped++
				continue
			}
			rows = append(rows, M{"id": id, "kind": o.Kind, "root": o.Root, "version": o.Version, "commit": o.Commit, "excerpt": o.excerpt(plain, q)})
			if len(rows) > limit {
				break
			}
		}
		if len(rows) > limit {
			out["nextOffset"] = offset + limit
			rows = rows[:limit]
		}
		out["items"] = rows
		return out
	case "read", "checkout":
		need(r, "target")
		o := s.find(target, at, integer(r, "version"))
		if o == nil {
			fail("NOT_FOUND", target)
		}
		if integer(r, "version") > 0 {
			at = o.Commit
		}
		out := M{"object": o, "hash": o.Hash()}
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
		o := s.get(need(r, "target"), at)
		links := []M{}
		rev := integer(r, "version")
		if rev > 0 {
			o = s.find(target, at, rev)
			if o == nil {
				fail("NOT_FOUND", target)
			}
		}
		offset := integer(r, "offset")
		ensure(offset >= 0, "offset")
		// Exact versioned references retain parallel edge kinds and repeated
		// versions. For historical or partially edited files the current
		// reverse index may omit old edges, so use the accepted revisions.
		candidates := s.log.order
		if at == s.at && len(s.status()) == 0 && len(s.view.Diagnostics()) == 0 {
			candidates = nil
			opts := docdb.PageOptions{Limit: 500}
			for {
				page, err := s.reader.IncomingIDs(target, opts)
				must(err)
				candidates = append(candidates, page.Items...)
				if !page.HasMore {
					break
				}
				opts.Cursor = page.Next
			}
		}
		for _, id := range candidates {
			v := s.revision(id, at, 0)
			if v == nil || space != "both" && v.Space != space {
				continue
			}
			for _, link := range s.get(id, at).Refs {
				if link.Target != target || rev != 0 && link.Version != rev {
					continue
				}
				links = append(links, M{"id": id, "version": v.After, "kind": link.Kind, "usesVersion": link.Version, "at": link.At})
			}
		}
		sort.SliceStable(links, func(i, j int) bool {
			a, b := links[i], links[j]
			if a["id"] == b["id"] {
				return str(a, "kind") < str(b, "kind")
			}
			return str(a, "id") < str(b, "id")
		})
		links = links[min(offset, len(links)):]
		sources := o.Refs
		if sources == nil {
			sources = []Link{}
		}
		data := M{"sources": sources}
		if len(links) > limit {
			links = links[:limit]
			data["nextOffset"] = offset + limit
		}
		data["users"] = links
		return data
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

func (o *Object) plain() string {
	var text []string
	if o.Kind == "asset" || o.Kind == "type" {
		text = append(text, enc(o.Fields["data"]))
	}
	if o.Kind == "shot" {
		text = append(text, visualText(o.Fields))
	}
	for _, k := range []string{"title", "summary", "speaker", "text", "location", "synopsis"} {
		if v := str(o.Fields, k); v != "" {
			text = append(text, v)
		}
	}
	for _, k := range []string{"audio", "subtitles", "cast"} {
		if v, ok := o.Fields[k]; ok {
			text = append(text, enc(v))
		}
	}
	return strings.Join(text, "\n")
}
