package studio

import (
	"slices"
	"strings"
)

// A backup can evolve independently to the same save number with the same
// visible text but different object IDs, references or protection. The
// original ledger head binds a short key to the exact checkout history.
// Checkouts and ZIP selection receipts carry this guard. Product Basis stays unchanged.
type checkoutBasis struct {
	Basis
	EditHead string `json:"editHead"`
}

func (s *session) editHead(at int) string {
	if at == s.at {
		return s.head
	}
	return s.log.events[at+1].Parent
}

// Every operation reusing a complete checkout verifies its original head.
// Product references persist the ordinary Basis, without the editing guard.
func (s *session) inputBasis(raw any, keyed bool) *Basis {
	b := as[*checkoutBasis](raw)
	if keyed {
		ensure(b != nil && b.Snapshot != "" && b.EditHead != "", "key lookup requires an original checkout with editHead")
	}
	if b == nil {
		return nil
	}
	if b.EditHead != "" && b.Project == s.uid && b.At > 0 && b.At <= s.at && s.editHead(b.At) != b.EditHead {
		fail("INPUT_CHANGED", "checkout belongs to a different save history", b.Target)
	}
	return &b.Basis
}

// Short keys are local to an immutable checkout, never a global lookup.
// Recheck the entire selected tree before resolving an edit, including
// version-only changes, pending files and the parent order of an episode.
func (s *session) checkoutKeys(b *Basis) map[string]*Object {
	idx := s.basisIndex(b, true)
	root := s.get(b.Target, b.At)
	switch root.Kind {
	case "novel", "screenplay", "storyboard":
	case "episode":
		parent := s.get(root.Parent, b.At)
		if s.get(parent.ID, s.at).Version != parent.Version {
			fail("INPUT_CHANGED", "episode order or parent changed", parent.ID)
		}
	default:
		fail("INVALID_REFERENCE", "expected a checkout root or episode")
	}
	return idx
}

// sourceKeys is an explicit novel reading range. It never narrows the
// concurrency checks for a short-key edit, a screenplay or a storyboard.
// Return only the authorized paragraphs to link and record resolution.
func (s *session) sourceIndex(b *Basis, keys []string, current bool) (map[string]*Object, []string) {
	ensure(len(keys) > 0, "sourceKeys require selected paragraphs")
	all := s.basisIndex(b, false)
	root := s.get(b.Target, b.At)
	ensure(root.Kind == "novel", "sourceKeys require a novel checkout")
	chosen := map[string]*Object{}
	parents := map[string]bool{}
	if current {
		s.checkCurrent(root)
	}
	for _, key := range keys {
		ensure(key != "" && chosen[key] == nil, "empty or repeated source key")
		p := lookup(all, key, "paragraph")
		chosen[key] = p
		parents[p.Parent] = true
		if current {
			s.checkCurrent(p)
		}
	}
	var outside []string
	for key, o := range all {
		if chosen[key] != nil {
			continue
		}
		if parents[o.ID] {
			if current {
				s.checkCurrent(o)
			}
		} else if current && (s.dirty(o.ID) || o.Version != len(s.log.versions[o.ID])) {
			outside = append(outside, key)
		}
	}
	slices.Sort(outside)
	return chosen, outside
}

func (s *session) locate(r M) M {
	b := s.inputBasis(r["basis"], true)
	keys := as[[]string](r["keys"])
	reading := r["sourceKeys"] != nil
	if reading {
		ensure(r["keys"] == nil, "use either keys or sourceKeys")
		keys = as[[]string](r["sourceKeys"])
	}
	ensure(len(keys) > 0 && len(keys) <= 1000, "supply 1..1000 keys")
	var idx map[string]*Object
	out := M{"project": s.uid, "at": b.At, "target": b.Target}
	if reading {
		var outside []string
		idx, outside = s.sourceIndex(b, keys, true)
		if len(outside) > 0 {
			sampleRows(out, "otherChanges", "otherChangeCount", outside, 8)
		}
	} else {
		idx = s.checkoutKeys(b)
	}
	rows := make([]M, 0, len(keys))
	seen := map[string]bool{}
	for _, key := range keys {
		ensure(key != "" && !seen[key], "empty or duplicate key")
		seen[key] = true
		o := lookup(idx, key, "")
		rows = append(rows, M{"key": key, "target": o.ID, "kind": o.Kind, "root": o.Root,
			"parent": o.Parent, "base": o.Version, "baseHash": o.Hash(), "protected": o.Protected})
	}
	out["items"] = rows
	return out
}

// Resolve against the checked-out revision, never today's version by name.
// Keep the original request unchanged for idempotency and candidate adoption.
func (s *session) resolveEditKeys(r M, edits []M, trial bool) {
	keyed := false
	for _, edit := range edits {
		if _, ok := edit["key"]; ok {
			keyed = true
		}
	}
	if r["sourceKeys"] != nil {
		ensure(!keyed && !trial && str(r, "mode") == "edit", "sourceKeys are only for direct internal notes or a screenplay")
		for _, e := range edits {
			path := need(e, "target")
			ensure(strings.HasPrefix(path, "workspace/") && notePath(path), "sourceKeys cannot be used for creative edits")
		}
		s.sourceIndex(s.inputBasis(r["basis"], true), as[[]string](r["sourceKeys"]), true)
		return
	}
	if r["basis"] == nil && !keyed {
		return
	}
	b := s.inputBasis(r["basis"], keyed)
	policy := str(r, "inputPolicy")
	ensure(policy == "" || policy == "current" || policy == "pinned", "inputPolicy")
	if !keyed {
		s.basisIndex(b, !trial && policy != "pinned")
		return
	}
	ensure(policy != "pinned", "key edits require current inputs")
	idx := s.checkoutKeys(b)
	for _, edit := range edits {
		if o := idx[str(edit, "key")]; o != nil && o.Kind == "shot" && edit["order"] != nil {
			fail("INVALID_REQUEST", shotOrderHint)
		}
		for _, name := range []string{"target", "base", "baseHash", "order"} {
			_, supplied := edit[name]
			ensure(!supplied, "key edits cannot mix explicit targets, versions or order")
		}
		o := lookup(idx, need(edit, "key"), "")
		edit["target"], edit["base"], edit["baseHash"] = o.ID, o.Version, o.Hash()
	}
}
