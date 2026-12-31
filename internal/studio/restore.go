package studio

import (
	"regexp"
	"slices"
	"strings"
)

var productFieldName = regexp.MustCompile("^[A-Za-z_][A-Za-z_0-9]{0,79}$")

func (s *session) previewKey(op string, data any) string {
	return sum([]byte(enc([]any{s.uid, s.at, s.head, op, data})))
}
func checkPreview(r M, actual string) {
	if str(r, "previewId") == "" {
		fail("PREVIEW_REQUIRED", "preview first and send previewId")
	}
	if str(r, "previewId") != actual {
		if r["op"] == "sync" {
			fail("PREVIEW_CHANGED", "同步范围或内容已变化。用确认时相同的文件子集重新预览 sync，核对后使用新 previewId。")
		}
		fail("PREVIEW_CHANGED", "preview is stale. Inspect a new preview")
	}
}

// Restoring creates a revision. A prior cut cannot implicitly delete, add,
// or reparent members, change other products or bypass hand-edit protection.
func (s *session) restoreVersion(r M, dry bool) M {
	target := need(r, "target")
	if r["formalVersion"] != nil {
		ensure(r["field"] == nil, "restore a formal version as a whole")
		s.formalSelector(r, "restore")
	}
	scope := str(r, "scope")
	if scope == "" {
		scope = "object"
	}
	ensure(scope == "object" || scope == "tree", "scope must be object or tree")
	ensure((r["at"] != nil) != (r["version"] != nil), "choose either at or version")
	at := readAt(r, s.at)
	version := integer(r, "version")
	if r["version"] != nil {
		ensure(version > 0, "invalid version")
	}
	oldRoot := s.find(target, at, version)
	if oldRoot == nil {
		fail("NOT_FOUND", target)
	}
	if version > 0 {
		at = oldRoot.Commit
	}
	if oldRoot.Kind == "type" || oldRoot.Kind == "file" {
		fail("UNSUPPORTED_RESTORE", "schema and media bytes are not editable revisions")
	}
	field := str(r, "field")
	if _, ok := r["field"]; ok {
		need(r, "field")
	}
	if _, ok := r["scope"]; ok {
		need(r, "scope")
	}
	if field != "" {
		ensure(scope == "object", "field cannot be combined with tree")
	}
	// Bind confirmation to the complete selected versions, including relations.
	type revision struct{ Before, After *Object }
	var revisions []revision
	var collect func(*Object)
	collect = func(old *Object) {
		current := s.get(old.ID, s.at)
		if old.ID == target && r["base"] != nil && integer(r, "base") != current.Version {
			fail("VERSION_CONFLICT", target)
		}
		if field != "" {
			var patch M
			if current.Kind == "asset" {
				data := as[M](current.Fields["data"])
				val, exists := as[M](old.Fields["data"])[field]
				if exists {
					data[field] = val
				} else {
					delete(data, field)
				}
				patch = M{"data": data}
			} else {
				ensure(productFieldName.MatchString(field) && field != "format" && field != "key" && field != shape[old.Kind], "invalid field")
				patch = M{field: old.Fields[field]}
			}
			next := as[*Object](current)
			for name, v := range patch {
				if v == nil {
					delete(next.Fields, name)
				} else {
					next.Fields[name] = v
				}
			}
			if enc(next.Fields) == enc(current.Fields) {
				return
			}
			// Use the normal validators and rebuild native shot links from
			// the currently selected episode when only a field is restored.
			if next.Kind == "shot" {
				reconcileAudioLinks(next.Fields, current.Fields, patch)
			}
			s.validateEdit(next)
			old = next
		} else {
			left, right := slices.Clone(old.Children), slices.Clone(current.Children)
			slices.Sort(left)
			slices.Sort(right)
			if !slices.Equal(left, right) {
				fail("MEMBERSHIP_CHANGED", "cannot restore across added or removed children", old.ID)
			}
			if old.Kind == "storyboard" && scope != "tree" && enc(old.Basis) != enc(current.Basis) {
				fail("INPUT_CHANGED", "restore the storyboard tree to switch its input")
			}
			if old.Kind == "shot" && target == old.ID {
				a, b := s.get(old.Root, at), s.get(old.Root, s.at)
				if enc(a.Basis) != enc(b.Basis) {
					fail("INPUT_CHANGED", "restore the storyboard tree to switch its input")
				}
			}
			if scope == "tree" {
				for _, id := range old.Children {
					collect(s.get(id, at))
				}
			}
			if enc(current.Fields) == enc(old.Fields) && slices.Equal(current.Children, old.Children) && enc(current.Refs) == enc(old.Refs) && enc(current.Basis) == enc(old.Basis) {
				return
			}
		}
		if !s.canEdit(current) {
			fail("PROTECTED", "恢复受保护手改需要原作者处理。代同步的外部手改归 human/files，请先核对授权。", s.protectionRow(current))
		}
		revisions = append(revisions, revision{current, old})
	}
	collect(oldRoot)
	digest := s.previewKey("restore", []any{target, scope, version, at, field, r["formalVersion"], revisions})
	if !dry {
		checkPreview(r, digest)
	}
	if len(revisions) == 0 {
		fail("NO_CONTENT_CHANGE", "selected content already matches")
	}
	items := []M{}
	for _, v := range revisions {
		current, old := v.Before, v.After
		item := M{"id": current.ID, "beforeVersion": current.Version, "version": current.Version + 1}
		if dry {
			item["before"] = current
			item["source"] = old
			previewChanges(item, enc(current.Fields) != enc(old.Fields) || !slices.Equal(current.Children, old.Children),
				enc(current.Basis) != enc(old.Basis) || !slices.Equal(current.Refs, old.Refs))
		}
		// Keep the source revision in the plan intact. Stage the same new
		// revision for validation and receipt calculation in both paths.
		next := *old
		next.Version = current.Version
		next.Protected = current.Protected || old.Protected || strings.HasPrefix(s.actor, "human/") && !isDoc(old.Kind)
		s.save(&next, "restore")
		items = append(items, item)
	}
	result := M{"target": target, "at": at, "scope": scope, "written": items}
	if r["formalVersion"] != nil {
		result["formalVersion"] = r["formalVersion"]
		if oldRoot.Kind == "episode" && enc(s.episodeContext(oldRoot, at)) != enc(s.episodeContext(oldRoot, s.at)) {
			result["preservedParentContext"] = true
		}
	}
	if dry {
		result["previewId"] = digest
	}
	return result
}
