package studio

import (
	"errors"
	"maps"
	"strconv"
	"strings"

	"story.studio/headless/third_party/docdb"
)

// A logical query always names a single view. The business commit in the
// outer envelope can be newer than the content selected by at.
func languageOperation(r M) bool {
	switch str(r, "op") {
	case "find", "get", "context", "describe", "basis", "aggregate":
		return true
	case "refs":
		// target selects Studio's exact, versioned edge report.
		_, exact := r["target"]
		return !exact
	}
	return false
}

// publicQuery is the shared operation allowlist for HTTP. Only saved
// creative views are public. No client chooses a scope, host or worktree.
func publicQuery(r M) bool {
	if !languageOperation(r) {
		return false
	}
	for _, k := range []string{"workspace", "session", "actor", "requestId"} {
		if _, provided := r[k]; provided {
			return false
		}
	}
	_, strAt := r["at"].(string)
	return !strAt
}

// QueryPublic never grants the local CLI's cross-workspace privileges,
// including one-hop access to cited internal notes.
func (st *Store) QueryPublic(r M) M {
	if !publicQuery(r) {
		return errorReply(Failure{Code: "INVALID_REQUEST", Message: "expected a saved public query"})
	}
	return st.run(r, true)
}

func queryPoint(s *session, r M) any {
	op := str(r, "op")
	v, version := r["version"]
	f, formal := r["formalVersion"]
	a, at := r["at"]
	if version || formal {
		ensure(!at && !(version && formal), "choose only one of at, version and formalVersion")
		target := str(r, "id")
		if formal && (op == "find" || op == "aggregate") {
			target = str(r, "parent")
		} else {
			ensure(op == "get" || op == "context", "version selectors require get, context or a formal parent")
		}
		ensure(target != "", "missing id or parent")
		if formal {
			ensure(f != nil && integer(r, "formalVersion") > 0, "formalVersion must be positive")
			return s.selectFormal(target, integer(r, "formalVersion")).Finalization.At
		}
		ensure(v != nil && integer(r, "version") > 0, "version must be positive")
		rev := s.revision(target, s.at, integer(r, "version"))
		if rev == nil || rev.Space == "internal" && str(r, "workspace") != "internal" && str(r, "workspace") != "both" {
			fail("NOT_FOUND", "unknown object revision")
		}
		return rev.seq
	}
	if !at {
		return s.at
	}
	ensure(a != nil, "at must be a business commit, work or vN")
	if label, ok := a.(string); ok {
		if label != "work" {
			n, err := strconv.Atoi(strings.TrimPrefix(label, "v"))
			ensure(err == nil && n > 0 && label == "v"+strconv.Itoa(n), "at must be a business commit, work or vN")
		}
		return label
	}
	return readAt(r, s.at)
}

// Reconstruct the complete accepted record set, never overlay old values
// onto an untrusted working directory. An object born later cannot appear
// in a historical search, count, field catalog or graph.
func (s *session) savedReader(at int, space string) *docdb.Reader {
	if at == s.at && len(s.status()) == 0 {
		if space == "public" {
			return s.view.Reader("public")
		}
		return s.scoped(M{"workspace": space})
	}
	// A child's edit rewrites the whole chapter or episode without bumping
	// the anchor's version. Verify file history as well as the scan digest
	// before reusing any bytes, even for the same anchor revision.
	changed := map[string]bool{}
	for _, e := range s.log.events[at+1:] {
		for _, f := range e.Files {
			changed[f.Path] = true
		}
	}
	files := map[string][]byte{}
	for p, file := range s.log.paths {
		v := s.revision(file.Anchor, at, 0)
		if v == nil || v.Path != p {
			continue
		}
		if !changed[p] && s.actual[p] == file.Now {
			b, err := s.view.Read(p)
			must(err)
			files[p] = b
		} else {
			files[p] = s.viewData(s.get(file.Anchor, at), at, nil)
		}
	}
	view, err := s.view.WithRecords(files)
	must(err)
	switch space {
	case "public":
		return view.Reader("public")
	case "both":
		return view.Admin()
	case "internal":
		return view.Reader("internal")
	}
	return view.ReaderWithApprovedRefs(func(path string, l docdb.Link) bool {
		return s.approvedPin(path, l, at, false)
	}, "public")
}

// Immutable projected readers are cached only for the last scan and request
// scope. Never keep a session, a token, or a writable view in the cache.
type queryCache struct {
	key    string
	reader *docdb.Reader
}

func (st *Store) queryReader(s *session, point any, space string) *docdb.Reader {
	modelKey := enc([]any{"studio/1", s.uid, space, point})
	cacheKey := s.view.Fingerprint() + modelKey
	// A tag can be created or moved independently of the current file scan.
	_, saved := point.(int)
	cacheable := saved || point == "work"
	if cacheable && st.queries.key == cacheKey {
		return st.queries.reader
	}
	var rd *docdb.Reader
	switch at := point.(type) {
	case int:
		rd = s.savedReader(at, space)
	case string:
		rd = s.scoped(M{"workspace": space, "version": at})
	}
	schemas := maps.Clone(logicalSchemas())
	if space != "internal" {
		schemas["assets"] = assetFields(rd)
	}
	projected, err := rd.WithModel(docdb.ReadModel{
		Key: modelKey, Schemas: schemas, ChildrenField: "children", PositionField: "position", Project: logicalObject,
		Header:  M{"api": 1, "commit": s.at, "at": point},
		PageRow: logicalRow, ExcerptFields: []string{"text", "visual", "action", "start", "title", "location", "summary"},
	})
	must(err)
	if cacheable {
		st.queries = queryCache{cacheKey, projected}
	}
	return projected
}

func (st *Store) language(s *session, r M, public bool) M {
	op := str(r, "op")
	space := "creative"
	if _, given := r["workspace"]; given {
		space = need(r, "workspace")
		ensure(space == "creative" || space == "internal" || space == "both", "unknown workspace")
	}
	if public {
		space = "public"
	}
	point := queryPoint(s, r)
	for _, k := range []string{"api", "workspace", "actor", "requestId", "at", "version", "formalVersion"} {
		delete(r, k)
	}
	rd := st.queryReader(s, point, space)
	result, err := rd.Execute(r)
	if err != nil {
		if err == docdb.ErrNotFound && r["collection"] != nil && (op == "find" || op == "aggregate" || op == "describe") {
			failAt("NOT_FOUND", "/collection", err.Error())
		}
		if errors.Is(err, docdb.ErrPageTooSmall) {
			fail("PAGE_TOO_SMALL", err.Error())
		}
		must(err)
	}
	data := result["data"].(M)
	switch op {
	case "describe":
		if r["collection"] == nil {
			data["defaults"].(M)["at"] = "latest saved commit"
			data["selectors"] = M{"at": []string{"business commit", "work", "vN"}, "version": []string{"get", "context"}, "formalVersion": []string{"get", "context", "find by parent", "aggregate by parent"}}
			data["language"] = "studio/1"
			params := saveParameters
			if !public {
				params = localSaveParameters
			}
			data["operations"].(M)["save"] = strings.Fields(params)
			data["save"] = M{"create": []string{"id", "set", "refs"}, "update": []string{"id", "ifMatch", "set", "refs", "order"}, "ifMatch": "get the latest saved object before editing", "preview": true}
			if public {
				data["selectors"].(M)["at"] = []string{"business commit"}
			}
		}
	case "get":
		if point == s.at {
			o := s.get(need(r, "id"), s.at)
			if !s.dirty(o.ID) && o.Kind != "type" && o.Kind != "file" {
				data["ifMatch"] = matchToken(o)
			}
		}
	case "basis":
		src := data["data"].(M)
		data["data"] = logicalObject(collection(&Object{ID: str(src, "id"), Kind: str(src, "kind")}), src, 0)
	}
	return result
}
