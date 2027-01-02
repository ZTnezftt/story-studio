package studio

import (
	"sort"
	"strings"
	"unicode/utf8"

	"story.studio/headless/third_party/docdb"
)

var roots = []string{"types", "assets", "creative", "workspace", "comments", "source", "media", "exports"}

type fileState struct {
	Path   string `json:"path"`
	Anchor string `json:"anchor,omitempty"`
	Was    string `json:"base,omitempty"`
	Now    string `json:"digest,omitempty"`
}

func sidecar(p string) bool {
	return strings.HasPrefix(p, "source/") || strings.HasPrefix(p, "media/") || strings.HasPrefix(p, "exports/")
}
func (s *session) status() []fileState {
	out := []fileState{}
	for p, f := range s.log.paths {
		if now := s.actual[p]; now != f.Now {
			out = append(out, fileState{p, f.Anchor, f.Now, now})
		}
	}
	for p, rev := range s.actual {
		if _, exists := s.log.paths[p]; exists {
			continue
		}
		dir, _, _ := strings.Cut(p, "/")
		for _, root := range roots {
			if dir == root {
				out = append(out, fileState{Path: p, Anchor: p, Now: rev})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func (s *session) register(path, key, digest string) {
	s.event.Files = append(s.event.Files, fileState{Path: path, Anchor: key, Now: digest})
}
func (s *session) dirty(id string) bool {
	v := s.revision(id, s.at, 0)
	return v != nil && s.actual[v.Path] != s.log.paths[v.Path].Now
}

var collections = map[string]string{"novel": "novels", "chapter": "chapters", "paragraph": "paragraphs", "screenplay": "screenplays", "episode": "episodes", "scene": "scenes", "block": "blocks", "storyboard": "boards", "shot": "shots", "type": "types", "asset": "assets", "note": "notes", "comment": "comments", "file": "files"}

func collection(o *Object) string {
	if o.fileRecord() {
		return collections["file"]
	}
	if isDoc(o.Kind) && strings.HasSuffix(o.ID, ".json") {
		return collections[o.Kind] + "JSON"
	}
	return collections[o.Kind]
}
func config() docdb.Config {
	c := docdb.Config{Version: 1, Collections: map[string]docdb.Collection{}, Attachments: []string{"studio/meta/**", "source/**", "media/**", "exports/**"}}
	for k, name := range collections {
		v := docdb.Collection{}
		switch k {
		case "type":
			v.Files = "types/*.json"
		case "asset":
			v.Files = "assets/*/*.json"
		case "file":
			v.Files = "studio/files/*.json"
			v.Scope = "internal"
		case "note", "comment":
			folder := "comments"
			if k == "note" {
				folder = "workspace"
				v.Scope = "internal"
			}
			v.Files = folder + "/**/*.json"
			c.Collections[name+"JSON"] = v
			v.Files = folder + "/**/*.md"
			if k == "note" {
				// A workspace Markdown note stays private until a creative
				// object explicitly references it; that reference publishes
				// exactly that note (persona/world/style docs), nothing else.
				v.ExposeOnRef = true
			}
		default:
			v.Files = "creative/*/*.json"
			v.Path = "$[*]"
			v.ParentField = "parent"
			v.Match = M{"kind": k}
		}
		c.Collections[name] = v
	}
	return c
}
func pathFor(o *Object) string {
	switch o.Kind {
	case "note", "comment", "type", "asset":
		return o.ID
	case "file", mediaCandidate, mediaSelection:
		return "studio/files/" + sum([]byte(o.ID)) + ".json"
	default:
		return "creative/" + o.Kind + "/" + o.ID + ".json"
	}
}
func (s *session) anchor(o *Object) *Object {
	switch o.Kind {
	case "block":
		return s.get(s.get(o.Parent, s.seq).Parent, s.seq)
	case "paragraph", "scene", "shot":
		return s.get(o.Parent, s.seq)
	default:
		return o
	}
}

// Use the existing native group sizes. DocDB indexes every member by ID and
// explicit parent. Notes keep their free body, assets expose structured data.
func native(o *Object) M {
	m := as[M](o)
	switch o.Kind {
	case "note", "comment":
		m["text"] = str(o.Fields, "text")
		delete(m, "fields")
	case "type", "asset":
		_, m["type"] = typedID(o.ID)
		m["data"] = o.Fields["data"]
		delete(m, "fields")
	}
	return m
}
func (s *session) linked(o *Object, refs map[string]string) M {
	m := native(o)
	if len(o.Refs) > 0 {
		rows := m["refs"].([]any)
		for j, l := range o.Refs {
			var key string
			if n := s.staged[l.Target]; n != nil && n.Version == l.Version && l.At == s.seq {
				key = refs[l.Target]
			} else if rev := s.revision(l.Target, l.At, l.Version); rev != nil {
				key = rev.Evidence
			}
			if key == "" {
				fail("INVALID_REFERENCE", "missing revision for "+l.Target)
			}
			rows[j].(M)["basis"] = key
		}
	}
	return m
}
func (s *session) viewData(o *Object, at int, refs map[string]string) []byte {
	switch o.Kind {
	case "note", "comment":
		m := s.linked(o, refs)
		if strings.HasSuffix(o.ID, ".json") {
			return pretty(m)
		}
		text := str(m, "text")
		delete(m, "text")
		return []byte("<!-- docdb " + enc(m) + " -->\n" + text)
	case "asset", "type", "file", mediaCandidate, mediaSelection:
		return pretty(s.linked(o, refs))
	}
	list := []M{}
	var visit func(*Object)
	visit = func(n *Object) {
		list = append(list, s.linked(n, refs))
		if n.Kind != "novel" && n.Kind != "screenplay" {
			for _, id := range n.Children {
				visit(s.get(id, at))
			}
		}
	}
	visit(o)
	return pretty(list)
}

// Capture each revision once. All references, including earlier versions,
// point to the same immutable bytes used for restore and historical reads.
func (s *session) publish() docdb.Receipt {
	var evidence []docdb.PreparedEvidence
	refs := map[string]string{}
	groups := map[string]*Object{}
	for j := range s.event.Changes {
		c := &s.event.Changes[j]
		if c.After == 0 {
			continue
		}
		n := s.staged[c.ID]
		ev, err := s.view.PrepareEvidence(n.ID, collection(n), native(n))
		must(err)
		evidence = append(evidence, ev)
		h := ev.Digest()
		refs[c.ID] = h
		c.Evidence = h
		a := s.anchor(n)
		c.Path = pathFor(a)
		groups[c.Path] = a
	}
	for p, a := range groups {
		was := s.log.paths[p].Now
		if input, ok := s.inputs[p]; ok {
			was = input
		}
		if s.actual[p] != was {
			fail("FILE_CONFLICT", "pending edit: "+p)
		}
		b := s.viewData(a, s.seq, refs)
		s.put(p, b)
		s.register(p, a.ID, sum(b))
	}
	sort.Slice(s.event.Files, func(i, j int) bool { return s.event.Files[i].Path < s.event.Files[j].Path })
	s.encodeEvent()
	batch := docdb.FileBatch{Files: s.writes, Evidence: evidence}
	receipt, err := s.db.SaveFilesInSession(s.token, s.view, batch)
	if err != nil {
		if isConflict(err) {
			fail("VERSION_CONFLICT", "project changed during save; reload and compare inputs")
		}
		must(err)
	}
	return receipt
}

func changedFields(before, after M) M {
	patch := M{}
	for k := range before {
		if _, ok := after[k]; !ok {
			patch[k] = nil
		}
	}
	for k, v := range after {
		if enc(before[k]) != enc(v) {
			patch[k] = v
		}
	}
	return patch
}
func (s *session) fileEdits(f fileState) []M {
	if f.Now == "" {
		fail("FILE_CONFLICT", "missing file: "+f.Path)
	}
	b, err := s.view.Read(f.Path)
	must(err)
	if hash(b) != f.Now {
		fail("FILE_CONFLICT", f.Path)
	}
	s.inputs[f.Path] = f.Now
	o := s.find(f.Anchor, s.at, 0)
	base := 0
	if o != nil {
		base = o.Version
	}
	if notePath(f.Path) {
		ensure(utf8.Valid(b), "invalid UTF-8")
		text := string(b)
		if strings.HasSuffix(f.Path, ".md") && strings.HasPrefix(text, "<!-- docdb ") {
			header, body, ok := strings.Cut(text, "\n")
			ensure(ok && o != nil, "invalid Markdown metadata")
			expected, _, _ := strings.Cut(string(s.viewData(o, s.at, nil)), "\n")
			if header != expected {
				fail("VERSION_CONFLICT", "note metadata changed: "+f.Path)
			}
			text = body
		} else if strings.HasSuffix(f.Path, ".json") && o != nil {
			var m M
			if docdb.Decode(b, &m) != nil || m == nil {
				fail("INVALID_FORMAT", f.Path)
			}
			orig := s.linked(o, nil)
			text = need(m, "text")
			delete(m, "text")
			delete(orig, "text")
			if enc(m) != enc(orig) {
				fail("VERSION_CONFLICT", "note metadata changed: "+f.Path)
			}
		}
		if o != nil && strings.HasSuffix(f.Path, ".json") && text == str(o.Fields, "text") {
			return nil
		}
		return []M{{"target": f.Path, "base": base, "set": M{"text": text}}}
	}
	if k, _ := typedID(f.Path); k != "" {
		var m M
		if docdb.Decode(b, &m) != nil || m == nil {
			fail("INVALID_FORMAT", f.Path)
		}
		ensure(m["version"] != nil && m["data"] != nil, "file requires version and data")
		if integer(m, "version") != base {
			fail("VERSION_CONFLICT", f.Path)
		}
		if len(m) > 2 {
			ensure(o != nil, "new assets require version and data only")
			orig := s.linked(o, nil)
			if enc(m) == enc(orig) {
				return nil
			}
			orig["data"] = m["data"]
			if enc(m) != enc(orig) {
				fail("VERSION_CONFLICT", "asset metadata changed: "+f.Path)
			}
		}
		return []M{{"target": f.Path, "base": base, "set": M{"data": m["data"]}}}
	}
	ensure(o != nil && !o.fileRecord() && pathFor(o) == f.Path, "use import for new creative products")
	var a, z []M
	must(decodeNumbers(s.viewData(o, s.at, nil), &a))
	if docdb.Decode(b, &z) != nil || len(z) != len(a) {
		fail("INVALID_FORMAT", "invalid member list: "+f.Path)
	}
	var out []M
	for j, v := range a {
		from, to := as[M](v["fields"]), as[M](z[j]["fields"])
		ensure(to != nil, "expected object fields")
		patch := changedFields(from, to)
		delete(v, "fields")
		delete(z[j], "fields")
		e := M{"target": v["id"], "base": v["version"], "set": patch}
		if enc(v["children"]) != enc(z[j]["children"]) {
			e["order"] = z[j]["children"]
			delete(v, "children")
			delete(z[j], "children")
		}
		if enc(v) != enc(z[j]) {
			fail("VERSION_CONFLICT", "identity, version or refs changed: "+f.Path)
		}
		if len(patch) > 0 || e["order"] != nil {
			out = append(out, e)
		}
	}
	return out
}

func (s *session) syncFiles(r M) M {
	s.inputs = map[string]string{}
	var edits []M
	paths := as[[]string](r["paths"])
	selected := map[string]bool{}
	for _, p := range paths {
		selected[p] = true
	}
	list := s.status()
	// A spec and its first instance may be added together.
	sort.SliceStable(list, func(i, j int) bool {
		return strings.HasPrefix(list[i].Path, "types/") && !strings.HasPrefix(list[j].Path, "types/")
	})
	relevant := make([]fileState, 0, len(list))
	for _, f := range list {
		if len(paths) == 0 || selected[f.Path] {
			relevant = append(relevant, f)
		}
	}
	proof := s.previewKey("sync", []any{paths, relevant})
	if r["confirm"] == true {
		checkPreview(r, proof)
	}
	var invalid []M
	changed, formatting := []string{}, []string{}
	for _, f := range relevant {
		delete(selected, f.Path)
		changed = append(changed, f.Path)
		if sidecar(f.Path) {
			if strings.HasPrefix(f.Path, originalPrefix) {
				fail("FILE_CONFLICT", "managed media originals are immutable; restore the same bytes with media-upload or select another candidate", f.Path)
			}
			if f.Now == "" {
				fail("FILE_CONFLICT", "missing file: "+f.Path)
			}
			if s.actual[f.Path] != f.Now {
				fail("FILE_CONFLICT", f.Path)
			}
			o := s.find(f.Path, s.at, 0)
			if o == nil {
				o = &Object{Kind: "file", ID: f.Path, Root: f.Path}
			}
			o.Fields = M{"digest": f.Now, "previous": f.Was}
			s.save(o, "file")
			s.register(f.Path, f.Path, f.Now)
			continue
		}
		func() {
			defer func() {
				if x := recover(); x != nil {
					if e, ok := x.(Failure); ok && len(relevant) > 1 {
						invalid = append(invalid, M{"path": f.Path, "error": e})
					} else {
						panic(x)
					}
				}
			}()
			patch := s.fileEdits(f)
			if len(patch) == 0 {
				// Keep external whitespace and key order. Record its file hash,
				// without creating a revision for an unchanged creative object.
				formatting = append(formatting, f.Path)
				s.register(f.Path, f.Anchor, f.Now)
				s.change(f.Anchor, "internal", "format", 0, 0)
			}
			edits = append(edits, patch...)
		}()
	}
	ensure(len(selected) == 0, "no pending edit at requested path")
	if len(invalid) > 0 {
		fail("INVALID_BATCH", "inspect errors and preview a selection with paths", invalid)
	}
	result := M{"paths": changed}
	if len(formatting) > 0 {
		result["formatOnly"] = formatting
	}
	if r["confirm"] != true {
		result["previewId"] = proof
		result["files"] = relevant
	}
	if len(edits) > 0 {
		s.prepareSyncEdits(edits, changed)
		result["plan"] = s.edit(M{"op": r["op"], "edits": edits}, false, false)
	}
	return result
}

// A selected file is the smallest unit of sync. Never offer to apply the
// unprotected edits in a file containing a protected edit.
func (s *session) prepareSyncEdits(edits []M, paths []string) {
	blocked := map[string]bool{}
	var first M
	for _, edit := range edits {
		o := s.find(str(edit, "target"), s.at, 0)
		if o == nil {
			continue
		}
		// The synchronized file and its saved base are bound by previewId.
		// Supply the same object precondition as a normal edit.
		edit["baseHash"] = o.Hash()
		if s.canEdit(o) {
			continue
		}
		path := s.revision(o.ID, s.at, 0).Path
		blocked[path] = true
		if first == nil {
			first = s.protectionRow(o)
			first["path"] = path
		}
	}
	if first == nil {
		return
	}
	protected, other := []string{}, []string{}
	for _, path := range paths {
		if blocked[path] {
			protected = append(protected, path)
		} else {
			other = append(other, path)
		}
	}
	sampleRows(first, "protectedPaths", "protectedPathCount", protected, 10)
	sampleRows(first, "otherPaths", "otherPathCount", other, 10)
	fail("PROTECTED", "受保护的手改需原作者复核。同一文件不能拆开同步。可用 paths 选择其他文件重新预览，核对后带相同 paths 和新的 previewId 确认。", first)
}
