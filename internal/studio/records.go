package studio

import "strings"

// A pending disk change is invisible to the saved object's version and hash.
// Check all three against the same view as the write.
func (s *session) checkedMaterial(pin M) *Object {
	obj := s.get(need(pin, "target"), s.at)
	if s.dirty(obj.ID) || obj.Version != integer(pin, "version") || obj.Hash() != need(pin, "hash") {
		fail("INPUT_CHANGED", "referenced material has changed", obj.ID)
	}
	return obj
}

// A product can carry private notes. Local source/output keys are resolved
// inside the same transaction as the product, never via preview-time IDs.
// Only append new documents here. Revisions to existing notes use edit.
func (s *session) attachRecords(r M, root *Object, input, output map[string]*Object) []M {
	out := []M{}
	for _, record := range as[[]M](r["records"]) {
		for field := range record {
			switch field {
			case "path", "text", "sources", "outputs", "uses":
			default:
				fail("INVALID_REQUEST", "unknown record field: "+field)
			}
		}
		path := need(record, "path")
		ensure(notePath(path) && strings.HasPrefix(path, "workspace/") && strings.HasSuffix(path, ".md"), "records require workspace/*.md")
		if s.find(path, s.seq, 0) != nil {
			fail("VERSION_CONFLICT", "record already exists; use a new path or edit the note with its baseHash", path)
		}
		note := &Object{ID: path, Root: path, Kind: "note", Fields: M{"text": need(record, "text")}}
		note.link("about", root, s.seq)
		if b := root.Basis; b != nil {
			note.link("basis", s.get(b.Target, b.At), b.At)
		}
		for _, k := range as[[]string](record["sources"]) {
			if root.Basis == nil {
				fail("INVALID_REFERENCE", "record source needs a basis")
			}
			note.link("source", lookup(input, k, ""), root.Basis.At)
		}
		for _, k := range as[[]string](record["outputs"]) {
			note.link("about", lookup(output, k, ""), s.seq)
		}
		// Claims about prior work must point to the actual version read.
		for _, u := range as[[]M](record["uses"]) {
			obj := s.checkedMaterial(u)
			note.link("uses", obj, s.at)
		}
		s.save(note, "create")
		out = append(out, M{"id": path, "version": note.Version})
	}
	return out
}
