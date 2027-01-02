package studio

import (
	"errors"
	"maps"
	"story.studio/headless/third_party/docdb"
	"strings"
)

func pages(r M) docdb.PageOptions {
	return docdb.PageOptions{Limit: integer(r, "limit"), Cursor: str(r, "cursor"), MaxBytes: integer(r, "maxBytes")}
}
func dbResult[T any](v T, err error) M {
	if err != nil && !errors.Is(err, docdb.ErrNotFound) && !errors.Is(err, docdb.ErrInvalidCursor) && !errors.Is(err, docdb.ErrConflict) {
		fail("DOCDB_ERROR", err.Error())
	}
	must(err)
	return as[M](v)
}
func (s *session) scoped(r M) *docdb.Reader {
	space := str(r, "workspace")
	ensure(space == "" || space == "creative" || space == "both" || space == "internal", "workspace")
	v := str(r, "version")
	if space == "both" {
		if v == "" || v == "work" {
			return s.reader
		}
		reader, e := s.db.AdminAt(v)
		must(e)
		return reader
	}
	scope := "public"
	if space == "internal" {
		scope = space
	}
	if v == "" || v == "work" {
		return s.approvedReader(scope)
	}
	view, err := s.db.WorktreeAt(v)
	must(err)
	// Never apply today's permissions to yesterday's sources. Bare or foreign
	// snapshots without a matching ledger carry no cross-scope grants.
	if _, err := view.Read(pointer); err != nil {
		return view.Reader(scope)
	}
	old := &session{view: view, actual: view.Revisions()}
	old.load()
	if old.uid != s.uid {
		return view.Reader(scope)
	}
	return old.approvedReader(scope)
}

func (s *session) approvedReader(scope string) *docdb.Reader {
	return s.view.ReaderWithApprovedRefs(func(path string, l docdb.Link) bool {
		return s.approvedPin(path, l, s.at, true)
	}, scope)
}
func (s *session) approvedPin(path string, l docdb.Link, at int, work bool) bool {
	if !isWorkspaceNote(l.To) {
		return false
	}
	src := s.revision(l.From, at, 0)
	if src == nil || src.Space != "creative" || src.Path != path || work && s.actual[path] != s.log.paths[path].Now {
		return false
	}
	for _, v := range s.log.versions[l.To] {
		if v.seq <= at && v.Kind == "note" && v.Path == l.To && v.Evidence == l.Basis {
			return true
		}
	}
	return false
}

// Impact reports only directly stale edges. Use graph for reachability in
// either direction. Neither operation changes other objects or accepts them.
// Measure page-level fields together with the first mapped row. Moving
// these keys from one nonempty JSON object to another preserves the exact
// size while DocDB retains control of the page boundary and cursor.
func impactPage(rd *docdb.Reader, q docdb.Query, key string, summary M, project func(M) (M, error)) M {
	if len(summary) == 0 {
		return dbResult(rd.FindMapped(q, key, project))
	}
	first := true
	page, err := rd.FindMapped(q, key, func(item M) (M, error) {
		row, err := project(item)
		if err == nil && first {
			first = false
			row = maps.Clone(row)
			maps.Copy(row, summary)
		}
		return row, err
	})
	if len(page.Items) > 0 {
		for name := range summary {
			delete(page.Items[0], name)
		}
	}
	result := dbResult(page, err)
	maps.Copy(result, summary)
	return result
}

func (s *session) impact(r M) M {
	rd := s.scoped(r)
	q := docdb.Query{Collection: str(r, "collection"), Filter: M{"$refsChanged": true}, Limit: integer(r, "limit"), MaxBytes: integer(r, "maxBytes"), Cursor: str(r, "cursor"), CountOnly: r["countOnly"] == true}
	version := str(r, "version")
	if version == "work" {
		version = ""
	}
	// Only pending files in the requested scope can affect this projection.
	deps := map[string]string{}
	if version == "" && !q.CountOnly {
		for _, f := range s.status() {
			internal := strings.HasPrefix(f.Path, "workspace/") || strings.HasPrefix(f.Path, "studio/files/")
			space := str(r, "workspace")
			if space == "both" || internal == (space == "internal") {
				deps[f.Path] = f.Was
			}
		}
	}
	key := "impact/v2/" + version + "/" + sum([]byte(enc(deps)))
	locator := impactLocator{reader: rd, boards: map[string]*impactBoard{}}
	if r["groupBy"] == "episode" {
		return locator.episodes(q, key)
	}
	if r["locate"] == true {
		key += "/locations"
	}
	summary := M{}
	if version == "" && (r["workspace"] == "both" || r["workspace"] == "internal") && q.Collection == "" && !q.CountOnly && q.Cursor == "" && r["locate"] != true {
		if drafts := s.draftProgress(40); drafts != nil {
			summary["draftProgress"] = drafts
		}
	}
	return impactPage(rd, q, key, summary, func(item docdb.Doc) (docdb.Doc, error) {
		doc, err := rd.Get(str(item, "id"))
		must(err)
		data := doc["data"].(M)
		item["kind"] = data["kind"]
		item["version"] = data["version"]
		payload, _ := data["data"].(M)
		if name := str(payload, "name"); name != "" {
			item["name"] = name
		}
		reasons := []docdb.Link{}
		pending := []string{}
		seen := map[string]bool{}
		for _, l := range as[[]docdb.Link](doc["references"]) {
			if l.Status == "changed" {
				reasons = append(reasons, l)
				if version == "" && !seen[l.To] && s.dirty(l.To) {
					seen[l.To] = true
					if current, err := s.reader.Get(l.To); err == nil && enc(current["data"]) != enc(s.linked(s.get(l.To, s.at), nil)) {
						pending = append(pending, l.To)
					}
				}
			}
		}
		item["changed"] = reasons
		if r["locate"] == true {
			if loc := locator.location(doc); loc != nil {
				item["location"] = loc
			}
		}
		if len(pending) > 0 {
			item["pendingTargets"] = pending
		}
		return item, nil
	})
}
func (s *session) manage(op string, r M) M {
	switch op {
	case "live":
		return dbResult(s.scoped(r).Get(need(r, "target")))
	case "graph":
		return dbResult(s.scoped(r).Refs(need(r, "target"), docdb.RefQuery{Limit: integer(r, "limit"), MaxBytes: integer(r, "maxBytes"), Cursor: str(r, "cursor"), Depth: integer(r, "depth"), Direction: str(r, "direction"), Kinds: as[[]string](r["kinds"])}))
	case "impact":
		return s.impact(r)
	case "evidence":
		return dbResult(s.scoped(r).Basis(need(r, "target"), need(r, "source"), str(r, "kind")))
	case "tree-history":
		return dbResult(s.db.SubtreeHistoryPage(need(r, "target"), pages(r)))
	case "versions":
		return dbResult(s.db.VersionsPage(pages(r)))
	case "project-diff":
		opts := as[docdb.DiffOptions](r)
		if target := str(r, "target"); target != "" {
			opts.ID = target
		}
		if space, ok := r["workspace"]; ok && space != "both" {
			ensure(space == "creative" || space == "internal", "workspace")
			ensure(opts.ReviewToken == "", "reviewToken requires the full project diff")
			scope := "public"
			if space == "internal" {
				scope = "internal"
			}
			return dbResult(s.db.ScopedDiff(opts, scope))
		}
		return dbResult(s.db.Diff(opts))
	case "check", "rebuild":
		if op == "rebuild" {
			if dest := str(r, "destination"); dest != "" {
				return s.backup(dest)
			}
			must(s.db.Rebuild())
			now, e := s.db.Worktree()
			must(e)
			if now.Fingerprint() != s.view.Fingerprint() {
				fail("VERSION_CONFLICT", "worktree changed during rebuild")
			}
		}
		return s.verify()
	case "backup":
		return s.backup(need(r, "destination"))
	case "track", "status":
		out := M{"storage": engine, "project": s.uid, "head": s.head, "archive": true, "lock": s.currentLease().info(), "files": s.status(),
			"changedReferences": s.impactCount(), "diagnostics": s.view.Diagnostics()}
		if op == "status" {
			st, e := s.db.FullStatus()
			must(e)
			out["git"] = st.Git
			out["uncommittedFiles"] = st.ChangeCount
			if n := integer(r, "limit"); n < 0 || n > 1000 {
				fail("INVALID_REQUEST", "limit 1..1000")
			}
		}
		return out
	case "review", "snapshot":
		return s.formal(op, r)
	}
	fail("INVALID_REQUEST", "unknown management operation")
	return nil
}
func (s *session) formal(op string, r M) M {
	if dirty := s.status(); len(dirty) > 0 {
		fail("FILE_CONFLICT", "review and sync pending files first", dirty)
	}
	// Review the same sealed revisions and links that a verified backup
	// would read, not just JSON syntax or a clean working-file list.
	s.verify()
	status, e := s.db.Status()
	must(e)
	if status.ChangeCount == 0 {
		if op == "snapshot" && str(r, "reviewToken") != "" {
			fail("PREVIEW_CHANGED", "reviewed work is no longer pending")
		}
		return M{"created": false, "version": status.Git.Version, "git": status.Git.Head, "changedReferences": s.impactCount(),
			"after": s.at, "through": s.at, "fileCount": 0}
	}
	if op == "review" {
		review, e := s.db.Review()
		must(e)
		latest, e := s.db.Worktree()
		must(e)
		if latest.Fingerprint() != s.view.Fingerprint() {
			fail("PREVIEW_CHANGED", "changes arrived while reviewing")
		}
		out := as[M](review)
		out["changedReferences"] = s.impactCount()
		out["base"] = status.Git.Version
		out["after"], out["through"] = s.reviewBase(status.Git.Version), s.at
		out["fileCount"] = review.Added + review.Modified + review.Deleted
		// Review is a summary. Even hasMore=false does not consume page one.
		out["expand"] = []string{"project-diff", "impact"}
		return out
	}
	if str(r, "reviewToken") == "" || r["confirm"] != true {
		fail("PREVIEW_REQUIRED", "review the diff and references first, then pass reviewToken and confirm=true")
	}
	res, e := s.db.CommitInSession(s.token, str(r, "reviewToken"), need(r, "message"))
	if errors.Is(e, docdb.ErrConflict) {
		fail("PREVIEW_CHANGED", "review changed; inspect again")
	}
	must(e)
	out := M{"created": true, "version": res.Name, "git": res.Commit, "head": s.head, "changedReferences": s.impactCount()}
	if res.Warning != "" {
		out["warning"] = res.Warning
	}
	return out
}

// A Git version is not a business save number. Verify its project head
// belongs to the same history before suggesting a change-summary range.
func (s *session) reviewBase(version string) int {
	if version == "" {
		return 0
	}
	view, err := s.db.WorktreeAt(version)
	must(err)
	raw, err := view.Read(pointer)
	must(err)
	h := parseProjectHead(raw)
	if h.UID != s.uid || h.Seq > s.at || h.Head != s.editHead(h.Seq) {
		fail("VERSION_CONFLICT", "formal baseline differs from saved history")
	}
	return h.Seq
}

// Rebuild uses only DocDB files. Verify all object revisions and the
// content-addressed links, including references to intentionally old versions.
func (s *session) verify() M {
	if dirty := s.status(); len(dirty) > 0 {
		fail("FILE_CONFLICT", "pending files", dirty)
	}
	if d := s.view.Diagnostics(); len(d) > 0 {
		fail("INVALID_PROJECT", "DocDB diagnostics", d)
	}
	st, e := s.reader.Stats()
	must(e)
	refs, versions := 0, 0
	media := mediaAudit{originals: map[string]bool{}}
	for _, id := range s.log.order {
		for _, v := range s.log.versions[id] {
			versions++
			o := s.get(id, v.seq)
			ev, err := s.view.PrepareEvidence(id, collection(o), native(o))
			must(err)
			key := ev.Digest()
			checkArchive(key == v.Evidence, "object and revision evidence disagree: "+id)
			for _, l := range o.Refs {
				checkArchive(l.At <= v.seq && l.Version > 0 && s.revision(l.Target, l.At, l.Version) != nil, "invalid stored edge: "+id)
			}
			current := v.After == len(s.log.versions[id])
			if o.Kind == mediaCandidate || o.Kind == mediaSelection {
				media.verify(s, o, current)
			}
			if current {
				refs += len(o.Refs)
				doc, e := s.reader.Get(id)
				must(e)
				checkArchive(str(doc, "path") == v.Path && enc(doc["data"]) == enc(s.linked(o, nil)), "live object and revision disagree: "+id)
				if o.Kind == "file" {
					checkArchive(s.actual[id] == str(o.Fields, "digest"), "file digest mismatch: "+id)
				}
			}
		}
	}
	checkArchive(len(s.log.order) == st.Objects && refs == st.References, "unexpected objects or references")
	formalCount := 0
	for _, events := range s.log.formals {
		for _, e := range events {
			s.verifyFormal(e)
			formalCount++
		}
	}
	snapshots := 0
	for p := range s.actual {
		if strings.HasPrefix(p, ".docdb/snapshots/") {
			snapshots++
		}
	}
	out := M{"storage": engine, "verified": true, "formalVersions": formalCount, "project": s.uid, "head": s.head, "saves": s.at, "objects": st.Objects, "objectVersions": versions,
		"references": st.References, "snapshots": snapshots, "changedReferences": s.impactCount(), "files": len(s.actual), "diagnostics": []any{}}
	if media.candidates > 0 {
		out["media"] = media.counts()
	}
	return out
}
