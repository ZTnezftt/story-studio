package studio

import (
	"fmt"
	"strings"
)

// Unversioned links follow the result of a same-batch edit, independent
// of order. Every other link is resolved against the approved read view.
// Only hashes of forward links need to wait for the final staged objects.
type referenceBatch struct {
	planned map[string]int
	forward []referenceHash
}

type referenceHash struct {
	target  string
	version int
	hash    string
}

func referenceList(value any, path string, product bool) []M {
	if value == nil {
		failAt("INVALID_ARGUMENT", path, "expected an array of references")
	}
	links := as[[]M](value)
	fields := "kind target version hash"
	if product {
		fields += " owner"
	}
	for j, link := range links {
		pos := fmt.Sprintf("%s/%d", path, j)
		argumentKeys(link, pos, fields)
		need(link, "kind")
		need(link, "target")
		if link["version"] != nil && integer(link, "version") <= 0 {
			failAt("INVALID_ARGUMENT", pos+"/version", "expected positive reference version")
		}
		if link["hash"] != nil && !validDigest(str(link, "hash")) {
			failAt("INVALID_ARGUMENT", pos+"/hash", "invalid reference hash")
		}
		if _, supplied := link["owner"]; supplied {
			if _, ok := link["owner"].(string); !ok {
				failAt("INVALID_ARGUMENT", pos+"/owner", "expected a product key")
			}
		}
	}
	return links
}

func (o *Object) isBasis(link M) bool {
	return o != nil && o.Basis != nil && link["kind"] == "basis" && link["target"] == o.Basis.Target
}

func (s *session) bindReference(owner *Object, link M, path string, batch *referenceBatch) {
	id, kind := str(link, "target"), str(link, "kind")
	version, hash := integer(link, "version"), str(link, "hash")
	if isWorkspaceNote(id) && kind == "basis" {
		failAt("INVALID_REFERENCE", path+"/kind", "basis is reserved for product inputs")
	}
	if version == 0 {
		if batch != nil && batch.planned[id] != 0 {
			if owner.space() == "creative" && strings.HasPrefix(id, "workspace/") && !isWorkspaceNote(id) {
				failAt("INVALID_REFERENCE", path+"/target", "private reference")
			}
			next := batch.planned[id]
			owner.link(kind, &Object{ID: id, Version: next}, s.seq)
			if hash != "" {
				batch.forward = append(batch.forward, referenceHash{id, next, hash})
			}
			return
		}
		if s.dirty(id) {
			fail("INPUT_CHANGED", "pending file edit: "+id)
		}
	}
	t := s.find(id, s.at, version)
	if t == nil || owner.space() == "creative" && t.space() == "internal" && !(isWorkspaceNote(id) && t.Kind == "note") {
		failAt("INVALID_REFERENCE", path+"/target", "missing or private reference")
	}
	if hash != "" && t.Hash() != hash {
		fail("INPUT_CHANGED", "referenced material has changed", id)
	}
	owner.link(kind, t, t.Commit)
}

func (b *referenceBatch) verify(staged map[string]*Object) {
	for _, pin := range b.forward {
		t := staged[pin.target]
		if t == nil || t.Version != pin.version || t.Hash() != pin.hash {
			fail("INPUT_CHANGED", "referenced material has changed", pin.target)
		}
	}
}
