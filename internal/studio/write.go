package studio

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

func (s *session) write(op string, r M) M {
	// An internal edit can depend on several other reads, e.g. the plan
	// and preceding episode. Recheck them during submit as well as preview.
	// Unlike refs, these preconditions must never publish private links.
	for _, k := range []string{"order", "insert", "boardBasis"} {
		if _, set := r[k]; set {
			ensure(str(r, "mode") == "rebind" && r[k] != nil && op == "submit", "top-level "+k+" requires mode=rebind and a non-null value")
		}
	}
	if r["sourceKeys"] != nil {
		ensure((r["edits"] != nil || r["product"] != nil) && str(r, "mode") != "rebind", "sourceKeys require a draft or product")
		ensure(r["inputPolicy"] == nil || str(r, "inputPolicy") == "current", "sourceKeys require current inputs")
	}
	if r["requires"] != nil {
		ensure(op == "submit" && str(r, "mode") == "edit", "requires is only for direct edits")
		pins := as[[]M](r["requires"])
		ensure(len(pins) > 0, "requires must contain read versions and hashes")
		for _, pin := range pins {
			s.checkedMaterial(pin)
		}
	}
	switch op {
	case "release":
		return s.export(r, true)
	case "adopt", "reject":
		cid := need(r, "candidate")
		state := s.proposalState(cid, s.at)
		request := as[M](s.log.proposals[cid].Proposal.Request)
		ensure(state == "open", "proposal already resolved")
		result := M{"candidate": cid}
		if op == "adopt" {
			ensure(r["confirm"] == true, "adoption requires explicit confirm")
			if str(request, "mode") == "rebind" {
				result = s.rebind(request, true)
			} else if _, ok := request["edits"]; ok {
				result = s.edit(request, true, false)
			} else {
				result = s.create(request)
			}
			result["candidate"] = cid
		}
		s.change(cid, "creative", op, 0, 0)
		return result
	case "import":
		return s.create(r)
	}
	mode := str(r, "mode")
	if v, ok := r["asCandidate"]; ok {
		ensure(mode == "rebind" && (v == true || v == false), "asCandidate must be a boolean for rebind")
	}
	if r["records"] != nil || r["sourceBasis"] != nil {
		ensure(r["product"] != nil && (mode == "" || mode == "create" || mode == "candidate"), "records require a product")
	}
	_, edits := r["edits"]
	if edits {
		ensure(r["product"] == nil && r["novelText"] == nil, "edits and product are exclusive")
	}
	switch mode {
	case "rebind":
		ensure(r["product"] == nil && r["novelText"] == nil, "cannot combine rebind and product")
		if r["asCandidate"] == true {
			ensure(r["confirm"] == nil || r["confirm"] == false, "submit a rebind candidate without confirm, then explicitly adopt it")
			return s.recordCandidate(r, s.rebind(r, true))
		}
		return s.rebind(r, false)
	case "candidate":
		// Validate a candidate against its recorded inputs without changing the adopted view.

		var plan M
		if edits {
			plan = s.edit(r, false, true)
		} else {
			copy := as[M](r)
			copy["inputPolicy"] = "pinned"
			plan = s.create(copy)
		}
		return s.recordCandidate(r, plan)
	case "edit":
		ensure(edits, "missing edits")
		return s.edit(r, false, false)
	case "create", "":
		ensure(!edits, "set mode edit")
		return s.create(r)
	default:
		fail("INVALID_REQUEST", "unsupported mode")
	}
	return nil
}
func isDoc(kind string) bool { return kind == "note" || kind == "comment" }

// isWorkspaceNote is the one internal target a creative object may cite:
// a Markdown note under workspace/. Referencing it publishes exactly that
// note; every other internal object stays private.
func isWorkspaceNote(id string) bool {
	return strings.HasPrefix(id, "workspace/") && strings.HasSuffix(id, ".md") && notePath(id)
}
func notePath(target string) bool {
	return (strings.HasPrefix(target, "workspace/") || strings.HasPrefix(target, "comments/")) && path.Clean(target) == target &&
		(strings.HasSuffix(target, ".md") || strings.HasSuffix(target, ".json")) && !strings.Contains(target, "\\")
}
func (s *session) canEdit(o *Object) bool {
	if !o.Protected {
		return true
	}
	if !strings.HasPrefix(s.actor, "human/") {
		return false
	}
	owner, _ := s.protection(o)
	return owner == s.actor
}

func (s *session) protection(o *Object) (owner, reason string) {
	for j := o.Version - 1; j >= 0; j-- {
		rev := s.log.versions[o.ID][j]
		event := s.log.events[rev.seq]
		if strings.HasPrefix(event.Actor, "human/") {
			return event.Actor, "humanEdit"
		}
		if event.Op == "sync" {
			// The agent acknowledged external work without claiming its authorship.
			return "human/files", "externalFile"
		}
	}
	return "", "protected"
}

func (s *session) protectionRow(o *Object) M {
	owner, reason := s.protection(o)
	return M{"id": o.ID, "key": o.Key, "kind": o.Kind, "version": o.Version, "owner": owner, "reason": reason}
}

// Reorder only an exact permutation of the original members. Insertions
// are then anchored in that reviewed order and assigned fresh identities.
func applyOrder(obj *Object, v any) {
	ensure(shape[obj.Kind] != "", "not an ordered container")
	ids := as[[]string](v)
	ensure(len(ids) == len(obj.Children) && len(ids) > 0, "order must be a permutation")
	exists := map[string]bool{}
	for _, cid := range obj.Children {
		exists[cid] = true
	}
	for _, cid := range ids {
		ensure(exists[cid], "unknown or duplicate child")
		delete(exists, cid)
	}
	obj.Children = ids
}

func (s *session) edit(r M, adopt, trial bool) M {
	edits := as[[]M](r["edits"])
	ensure(len(edits) > 0, "empty edits")
	s.resolveEditKeys(r, edits, trial)
	// An implicit reference inside a batch follows the result of that edit,
	// regardless of the order of the entries. Explicit versions stay pinned.
	planned := map[string]int{}
	for _, edit := range edits {
		planned[need(edit, "target")] = integer(edit, "base") + 1
	}
	seen := map[string]bool{}
	type hashPin struct {
		target  string
		version int
		hash    string
	}
	var hashPins []hashPin
	var written []M
	// A batch may edit thousands of shots. All shots on a board use its
	// single saved (or newly staged) basis for this transaction only.
	inputs := map[string]shotInput{}
	for editIndex, edit := range edits {
		target := need(edit, "target")
		ensure(!seen[target], "duplicate target")
		seen[target] = true
		_, hasBase := edit["base"]
		ensure(hasBase && edit["base"] != nil, "missing base")
		base := integer(edit, "base")
		ensure(base >= 0, "invalid base")
		obj := s.find(target, s.at, 0)
		if obj == nil {
			kind, _ := typedID(target)
			if (!notePath(target) && kind == "") || base != 0 {
				fail("NOT_FOUND", target)
			}
			obj = &Object{ID: target, Root: target, Kind: "note", Fields: M{}}
			if kind != "" {
				obj.Kind = kind
			}
			if strings.HasPrefix(target, "comments/") {
				obj.Kind = "comment"
			}
		}
		if obj.Version != base {
			if trial && base > 0 {
				obj = s.find(target, s.at, base)
				if obj == nil {
					fail("NOT_FOUND", target)
				}
			} else {
				fail("VERSION_CONFLICT", target, M{"expected": base, "actual": obj.Version})
			}
		}
		if trial && isDoc(obj.Kind) {
			fail("INVALID_REQUEST", "keep internal notes out of creative proposals")
		}
		if !trial && !adopt && !s.canEdit(obj) {
			fail("PROTECTED", "原作者可以续改手改内容。其他人请提交候选，审阅后明确采用。", s.protectionRow(obj))
		}
		digest := obj.Hash()
		if base > 0 && (edit["baseHash"] != nil || str(r, "op") == "submit" && !adopt) && str(edit, "baseHash") != digest {
			if edit["baseHash"] == nil {
				fail("BASE_REQUIRED", "supply baseHash from read or catalog", target)
			}
			fail("VERSION_CONFLICT", "object content differs at this version", target)
		}
		if edit["refs"] == nil {
			// A pinned note is an input like a basis: editing the citing
			// object after the note moved on requires an explicit repin
			// (supply refs) instead of silently riding the old version.
			for _, l := range obj.Refs {
				if !isWorkspaceNote(l.Target) {
					continue
				}
				cur := s.find(l.Target, s.at, 0)
				if s.dirty(l.Target) || cur == nil || cur.Version != l.Version {
					actual := 0
					if cur != nil {
						actual = cur.Version
					}
					fail("INPUT_CHANGED", "referenced note changed: "+l.Target, M{"expected": l.Version, "actual": actual})
				}
			}
		}
		before := as[M](obj.Fields)
		oldOrder, oldRefs := slices.Clone(obj.Children), obj.Refs
		set := as[M](edit["set"])
		path := fmt.Sprintf("/edits/%d/set", editIndex)
		if r["op"] == "save" || r["saveBatch"] == true {
			path = fmt.Sprintf("/ops/%d/set", editIndex)
		}
		if obj.Kind == "shot" {
			storeDuration(set, path)
			_, order := set["order"]
			_, swap := set["swap"]
			ensure(!order && !swap && edit["order"] == nil, shotOrderHint)
		}
		if _, swap := edit["swap"]; swap {
			fail("INVALID_REQUEST", shotOrderHint)
		}
		ensure(len(set) > 0 || edit["refs"] != nil || edit["order"] != nil, "empty edit")
		if v, ok := edit["order"]; ok {
			applyOrder(obj, v)
		}
		if p, ok := set["blocks"]; ok && obj.Kind == "scene" {
			s.insertBlocks(obj, p)
			delete(set, "blocks")
		}
		var inserted []*Object
		if obj.Kind == "storyboard" {
			if p, ok := set["insert"]; ok {
				ensure(set["scenes"] == nil, "insert separately from changing scene boundaries")
				inserted = s.insertShots(obj, p, path+"/insert")
				delete(set, "insert")
			}
			if _, ok := set["scenes"]; ok {
				set["scenes"] = s.checkedScenes(obj, set["scenes"], path+"/scenes")
			}
		}
		for k, v := range set {
			ensure(k != "key" && k != "format" && k != shape[obj.Kind], "use a dedicated operation for key, format or membership")
			if v == nil {
				delete(obj.Fields, k)
			} else {
				obj.Fields[k] = v
			}
		}

		if v, ok := edit["refs"]; ok {
			ensure(obj.Kind != "shot", "shot links are bound to their input")
			var basisLink *Link
			if obj.Basis != nil {
				// Product links stay bound to their input; a basis object
				// may only gain or drop note references, basis is preserved.
				for i, l := range oldRefs {
					if l.Kind == "basis" && l.Target == obj.Basis.Target && l.At == obj.Basis.At {
						ensure(basisLink == nil, "duplicate product basis")
						basisLink = &oldRefs[i]
					}
				}
				ensure(basisLink != nil, "product links are bound to their input")
			}
			obj.Refs = nil
			if basisLink != nil {
				obj.Refs = append(obj.Refs, *basisLink)
			}
			for refIndex, l := range as[[]M](v) {
				linkTarget := need(l, "target")
				if basisLink != nil && linkTarget == basisLink.Target && str(l, "kind") == "basis" {
					continue
				}
				if isWorkspaceNote(linkTarget) && str(l, "kind") == "basis" {
					fail("INVALID_REFERENCE", "basis is reserved for product inputs")
				}
				if basisLink != nil && !isWorkspaceNote(linkTarget) {
					fail("INVALID_REFERENCE", "product links are bound to their input; only note references may be added")
				}
				if next, ok := planned[linkTarget]; ok && l["version"] == nil {
					if obj.space() == "creative" && strings.HasPrefix(linkTarget, "workspace/") && !isWorkspaceNote(linkTarget) {
						fail("INVALID_REFERENCE", "private reference")
					}
					obj.link(need(l, "kind"), &Object{ID: linkTarget, Version: next}, s.seq)
					if h := str(l, "hash"); h != "" {
						hashPins = append(hashPins, hashPin{linkTarget, next, h})
					}
					continue
				}
				t := s.find(linkTarget, s.at, integer(l, "version"))
				if l["version"] == nil && s.dirty(linkTarget) {
					fail("INPUT_CHANGED", "pending file edit: "+linkTarget)
				}
				if t == nil || obj.space() == "creative" && t.space() == "internal" && !(isWorkspaceNote(t.ID) && t.Kind == "note") {
					failAt("INVALID_REFERENCE", fmt.Sprintf("/edits/%d/refs/%d/target", editIndex, refIndex), "missing or private reference")
				}
				obj.link(need(l, "kind"), t, t.Commit)
				if h := str(l, "hash"); h != "" {
					hashPins = append(hashPins, hashPin{linkTarget, t.Version, h})
				}
			}
		}
		if obj.Kind == "shot" {
			checkPatch(obj.Kind, set, path)
			reconcileAudioLinks(obj.Fields, before, set)
		}
		s.validateEditAt(obj, path, inputs)
		if trial {
			obj.Version++
		} else {
			s.save(obj, "edit")
		}
		item := M{"id": target, "version": obj.Version, "protected": obj.Protected}
		if len(inserted) > 0 {
			item["inserted"] = s.numberedShots(obj, inserted)
		}
		if obj.Kind == "shot" && pictureChanged(before, obj.Fields) {
			old, _ := before["extra"].(M)
			cur, _ := obj.Fields["extra"].(M)
			if old["continuity"] != nil && enc(old["continuity"]) == enc(cur["continuity"]) {
				item["warning"] = "画面已改，接戏记录未变，请核对是否沿用。"
			}
		}
		if str(r, "op") == "preview" {
			item["baseHash"] = digest
			item["before"] = before
			after := as[M](obj.Fields)
			contentChanged := enc(before) != enc(after) || enc(oldOrder) != enc(obj.Children)
			previewChanges(item, contentChanged, enc(oldRefs) != enc(obj.Refs))
			if enc(oldOrder) != enc(obj.Children) {
				before["order"] = oldOrder
				after["order"] = obj.Children
			}
			if enc(oldRefs) != enc(obj.Refs) {
				before["refs"] = oldRefs
				after["refs"] = obj.Refs
			}
			item["after"] = after
		}
		written = append(written, item)
	}
	for _, pin := range hashPins {
		t := s.staged[pin.target]
		if t == nil || t.Version != pin.version {
			t = s.find(pin.target, s.at, pin.version)
		}
		if t == nil || t.Hash() != pin.hash {
			fail("INPUT_CHANGED", "referenced material has changed", pin.target)
		}
	}
	return M{"written": written}
}

// An unchanged edit still has a traceable revision if explicitly saved.
func previewChanges(item M, content, references bool) {
	item["contentChanged"] = content
	item["referencesChanged"] = references
	item["metadataOnly"] = !content && !references
}

type shotInput struct {
	at     int
	blocks map[string]*Object
}

func (s *session) validateEdit(obj *Object) { s.validateEditAt(obj, "", nil) }
func (s *session) validateEditAt(obj *Object, path string, inputs map[string]shotInput) {
	// A raw external edit may belong to a person even when a later Agent
	// performs the sync. Keep the actual operator on the event.
	if !isDoc(obj.Kind) && (strings.HasPrefix(s.actor, "human/") || len(s.inputs) > 0) {
		obj.Protected = true
	}
	if obj.Kind == "asset" || obj.Kind == "type" {
		s.validateTyped(obj)
	} else if isDoc(obj.Kind) {
		need(obj.Fields, "text")
		for key := range obj.Fields {
			ensure(key == "text", "note fields use text")
		}
		if strings.HasSuffix(obj.ID, ".json") {
			asJSON(str(obj.Fields, "text"))
		}
	} else {
		validateAt(obj.Kind, s.assemble(obj, s.seq, nil), path)
		if obj.Kind == "storyboard" {
			obj.sceneLinks(s.basisIndex(obj.Basis, false), obj.Basis.At)
		}
		if obj.Kind == "shot" {
			// A rebind stages the board first so edits validate against its new input.
			input, ok := inputs[obj.Root]
			if !ok {
				root := s.get(obj.Root, s.seq)
				input = shotInput{at: root.Basis.At, blocks: s.basisIndex(root.Basis, false)}
				if inputs != nil {
					inputs[obj.Root] = input
				}
			}
			obj.shotLinks(input.blocks, input.at, path)
		}
	}
}
