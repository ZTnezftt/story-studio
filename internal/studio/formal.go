package studio

import (
	"sort"
	"strings"
)

// A formal version seals an existing cut of the ledger. At is the last
// accepted commit before approval, not the root's (often much older) commit.
// The ordered manifest is reproducible from that cut, including every edge.
// Only its digest is stored; the objects and their evidence already exist.
type finalization struct {
	Target            string `json:"target"`
	Number            int    `json:"number"`
	At                int    `json:"at"`
	Scope             string `json:"scope"`
	Revision          int    `json:"revision"`
	RevisionCommit    int    `json:"revisionCommit"`
	Evidence          string `json:"evidence"`
	ObjectHash        string `json:"objectHash"`
	Members           int    `json:"members"`
	References        int    `json:"references"`
	ManifestHash      string `json:"manifestHash"`
	ContentHash       string `json:"contentHash"`
	DraftDependencies int    `json:"draftDependencies,omitempty"`
}

func formalScope(kind string) string {
	if shape[kind] != "" {
		return "tree"
	}
	switch kind {
	case "asset", "paragraph", "block", "shot":
		return "object"
	}
	return ""
}

func canFinalize(actor string) bool {
	return (strings.HasPrefix(actor, "human/") && strings.TrimSpace(strings.TrimPrefix(actor, "human/")) != "") || actor == "agent/manager"
}

func (l *ledger) addFormal(e *event) {
	f := e.Finalization
	list := l.formals[f.Target]
	revs := l.versions[f.Target]
	checkArchive(len(revs) > 0 && f.At == e.Seq-1 && f.Number == len(list)+1 && f.Revision == len(revs) &&
		canFinalize(e.Actor) && strings.TrimSpace(e.Reason) != "" && len(e.Files) == 0 && e.Release == nil && e.Proposal == nil && len(e.Originals) == 0 &&
		len(e.Changes) == 1 && e.Changes[0] == (change{ID: f.Target, Space: "creative", Action: "finalize"}), "invalid formal event")
	last := revs[len(revs)-1]
	checkArchive(f.Scope != "" && f.Scope == formalScope(last.Kind) && f.Evidence == last.Evidence && f.RevisionCommit == last.seq &&
		validDigest(f.ManifestHash) && validDigest(f.ContentHash) && validDigest(f.ObjectHash) && f.Members > 0 &&
		(len(list) == 0 || list[len(list)-1].Finalization.ContentHash != f.ContentHash), "invalid formal boundary")
	l.formals[f.Target] = append(list, e)
}

func (l *ledger) formalAt(target string, at int) []*event {
	list := l.formals[target]
	return list[:sort.Search(len(list), func(j int) bool { return list[j].Seq > at })]
}

// A pinned asset revision may have been approved after it was first cited.
// This checks availability at review, without changing the original link.
func (l *ledger) approvedAsset(target string, version, at int) bool {
	list := l.formalAt(target, at)
	j := sort.Search(len(list), func(j int) bool { return list[j].Finalization.Revision >= version })
	return j < len(list) && list[j].Finalization.Revision == version
}

// These parent values participate in the single-episode exports. Other
// episodes and unrelated parent metadata must not invalidate the review.
func (s *session) episodeContext(o *Object, at int) M {
	parent := s.get(o.Parent, at)
	return M{"title": str(parent.Fields, "title"), "synopsis": str(parent.Fields, "synopsis"), "position": position(parent, o.ID)}
}

func formalContent(o *Object) []any {
	return []any{o.ID, o.Kind, o.Key, o.Parent, o.Fields, o.Children, o.Refs, o.Basis}
}

type cutPurpose int

const (
	compareCut cutPurpose = iota
	approveCut
	releaseCut
)

// Walk ownership only. Refs are frozen at their own recorded versions, never
// followed as ownership links or used to grant access to other private data.
func (s *session) formalCut(target string, at int, purpose cutPurpose) (finalization, []M) {
	review := purpose == approveCut
	root := s.find(target, at, 0)
	if root == nil || formalScope(root.Kind) == "" {
		fail("NOT_FOUND", "unknown creative object")
	}
	f := finalization{Target: target, At: at, Scope: formalScope(root.Kind), Revision: root.Version,
		RevisionCommit: root.Commit, Evidence: s.revision(target, at, 0).Evidence, ObjectHash: root.Hash()}
	warnings := []M{}
	var manifest, content []any
	seen := map[string]bool{}
	checkFile := func(id string) {
		if review && s.dirty(id) {
			fail("FILE_CONFLICT", "pending edit in selected content", id)
		}
	}
	if root.Kind == "episode" {
		checkFile(root.Parent)
		context := s.episodeContext(root, at)
		manifest = append(manifest, context)
		content = append(content, context)
	}
	var visit func(*Object)
	visit = func(o *Object) {
		checkArchive(!seen[o.ID] && o.space() == "creative", "invalid formal membership")
		seen[o.ID] = true
		checkFile(o.ID)
		rev := s.revision(o.ID, at, 0)
		if review {
			ev, err := s.view.PrepareEvidence(o.ID, collection(o), native(o))
			must(err)
			checkArchive(ev.Digest() == rev.Evidence, "revision does not match evidence")
			doc, err := s.reader.Get(o.ID)
			if err != nil || str(doc, "path") != rev.Path || enc(doc["data"]) != enc(s.linked(o, nil)) {
				fail("INVALID_PROJECT", "ambiguous or inconsistent object", o.ID)
			}
			if o.Kind == "asset" {
				_, typ := typedID(o.ID)
				checkFile("types/" + typ + ".json")
				s.validateTyped(o)
			}
		}
		f.Members++
		manifest = append(manifest, []any{o.ID, rev.After, rev.seq, rev.Evidence})
		// Exclude local save/protection metadata while retaining exact pins,
		// source basis, stable identities, membership and ordering.
		content = append(content, formalContent(o))
		for _, link := range o.Refs {
			dep := s.revision(link.Target, link.At, link.Version)
			checkArchive(link.Version > 0 && link.At <= o.Commit && dep != nil &&
				(dep.Space == "creative" || dep.Kind == "note" && isWorkspaceNote(link.Target) && link.Kind != "basis"), "invalid formal dependency")
			if review {
				_, err := s.view.ReadEvidence(dep.Evidence)
				checkArchive(err == nil, "invalid reference evidence")
			}
			f.References++
			manifest = append(manifest, []any{o.ID, link, dep.Evidence})
			draft := dep.Kind == "asset" && (link.Kind == "variant_of" || link.Kind == "component") &&
				!s.log.approvedAsset(link.Target, link.Version, at)
			if draft {
				f.DraftDependencies++
			}
			if purpose != compareCut && (draft || review && s.dirty(link.Target) || s.revision(link.Target, at, 0).After != link.Version) {
				warning := M{"from": o.ID, "kind": link.Kind, "version": link.Version, "draftDependency": draft,
					"pending": review && s.dirty(link.Target), "currentRevision": s.revision(link.Target, at, 0).After}
				if dep.Space == "creative" {
					warning["target"] = link.Target
				}
				warnings = append(warnings, warning)
			}
		}
		for _, id := range o.Children {
			c := s.get(id, at)
			checkArchive(c.Parent == o.ID && c.Kind == child[o.Kind], "unexpected child in formal version")
			visit(c)
		}
	}
	visit(root)
	if purpose != compareCut {
		// An open edit is a review hint, never part of the sealed content.
		// Keep a deterministic order for the preview proof.
		for _, id := range s.openEdits(seen, at) {
			warnings = append(warnings, M{"openCandidate": id})
		}
	}
	f.ManifestHash = sum([]byte(enc(manifest)))
	f.ContentHash = sum([]byte(enc(content)))
	return f, warnings
}

func (s *session) verifyFormal(e *event) {
	f := e.Finalization
	actual, _ := s.formalCut(f.Target, f.At, compareCut)
	actual.Number = f.Number
	checkArchive(*f == actual, "formal version does not match its saved evidence")
}

func (s *session) selectFormal(target string, number int) *event {
	list := s.log.formals[target]
	if number < 1 || number > len(list) {
		fail("NOT_FOUND", "unknown formalVersion for this target. Check formal-versions on the object that was finalized", M{"target": target, "latestFormalVersion": len(list)})
	}
	e := list[number-1]
	s.verifyFormal(e)
	return e
}

func (s *session) finalize(r M, dry bool) M {
	for k := range r {
		switch k {
		case "op", "api", "target", "base", "baseHash", "expectedFormalVersion", "requestId", "actor", "previewId", "confirm", "reason", "allowDraftDependencies":
		default:
			fail("INVALID_REQUEST", "unexpected finalize field: "+k)
		}
	}
	if !dry && !canFinalize(s.actor) {
		fail("APPROVAL_REQUIRED", "a human or agent/manager must approve")
	}
	target := need(r, "target")
	f, warnings := s.formalCut(target, s.at, approveCut)
	list := s.log.formals[target]
	f.Number = len(list) + 1
	if (r["base"] != nil && integer(r, "base") != f.Revision) ||
		(r["baseHash"] != nil && str(r, "baseHash") != f.ObjectHash) ||
		(r["expectedFormalVersion"] != nil && integer(r, "expectedFormalVersion") != len(list)) {
		fail("VERSION_CONFLICT", "target or last approval changed")
	}
	if !dry {
		ensure(r["base"] != nil && r["baseHash"] != nil && r["expectedFormalVersion"] != nil, "send base, baseHash and expectedFormalVersion from preview")
		need(r, "reason")
	}
	// Bind to the selected material and review decisions. An unrelated save
	// may move the project head without invalidating this approval.
	allow := r["allowDraftDependencies"] == true
	proof := sum([]byte(enc([]any{"finalize/1", s.uid, target, f.Number, f.ManifestHash, f.ContentHash, warnings, allow})))
	if !dry {
		checkPreview(r, proof)
	}
	unchanged := len(list) > 0 && list[len(list)-1].Finalization.ContentHash == f.ContentHash
	if unchanged {
		s.verifyFormal(list[len(list)-1])
		if !dry {
			return M{"target": target, "created": false, "formalVersion": len(list), "revision": list[len(list)-1].Finalization.Revision}
		}
		f.Number = len(list)
	}
	if dry {
		blockers := []string{}
		if !unchanged && f.DraftDependencies > 0 && !allow {
			blockers = append(blockers, "DRAFT_DEPENDENCY")
		}
		if !unchanged {
			s.n++
		}
		return M{"previewId": proof, "target": target, "scope": f.Scope, "base": f.Revision, "baseHash": f.ObjectHash,
			// Only carry the reviewed cut. Approval, reason and the new
			// request identity must still come from the authorized caller.
			"confirmInput": M{"target": target, "base": f.Revision, "baseHash": f.ObjectHash,
				"expectedFormalVersion": len(list), "previewId": proof, "allowDraftDependencies": allow},
			"confirmFields":         []string{"base", "baseHash", "expectedFormalVersion"},
			"expectedFormalVersion": len(list), "nextFormalVersion": f.Number, "unchanged": unchanged,
			"members": f.Members, "references": f.References, "manifestHash": f.ManifestHash, "warnings": warnings, "blockers": blockers}
	}
	if f.DraftDependencies > 0 && !allow {
		fail("DRAFT_DEPENDENCY", "review unapproved components and variants before overriding")
	}
	s.event.Finalization = &f
	s.change(target, "creative", "finalize", 0, 0)
	return M{"target": target, "created": true, "formalVersion": f.Number, "revision": f.Revision, "scope": f.Scope,
		"at": f.At, "manifestHash": f.ManifestHash, "draftDependencies": f.DraftDependencies}
}
