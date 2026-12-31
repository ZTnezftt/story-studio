package studio

import (
	"fmt"
	"sort"
	"strings"
)

// noteRefRows describes the workspace Markdown notes an object explicitly
// cites, at the pinned version. Only cited notes are ever surfaced this
// way; unreferenced workspace notes stay private.
func (s *session) noteRefRows(o *Object, at int) []M {
	rows := []M{}
	for _, l := range o.Refs {
		if !isWorkspaceNote(l.Target) {
			continue
		}
		if row := s.noteRefRow(o.ID, l, at); row != nil {
			rows = append(rows, row)
		}
	}
	return rows
}

func (s *session) noteRefRow(id string, l Link, at int) M {
	pinned := s.find(l.Target, at, l.Version)
	if pinned == nil {
		return nil
	}
	// Currentness is relative to the selected save. Files on disk only
	// describe the live view and cannot rewrite a historical checklist.
	cur := s.find(l.Target, at, 0)
	row := M{"path": l.Target, "kind": l.Kind, "from": id, "version": l.Version,
		"hash": pinned.Hash(), "text": str(pinned.Fields, "text"), "pending": at == s.at && s.dirty(l.Target)}
	if cur != nil {
		row["currentVersion"] = cur.Version
		row["currentHash"] = cur.Hash()
		row["stale"] = cur.Version != l.Version
	}
	return row
}

// collectNoteRefs gathers cited notes from the given roots (including
// descendants), deduplicated by path+version.
func (s *session) collectNoteRefs(roots []*Object, at int) []M {
	seen := map[string]bool{}
	rows := []M{}
	var visit func(o *Object)
	visit = func(o *Object) {
		for _, row := range s.noteRefRows(o, at) {
			key := fmt.Sprintf("%s@%d", row["path"], row["version"])
			if !seen[key] {
				seen[key] = true
				rows = append(rows, row)
			}
		}
		for _, cid := range o.Children {
			if c := s.find(cid, at, 0); c != nil {
				visit(c)
			}
		}
	}
	for _, root := range roots {
		if root != nil {
			visit(root)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return str(rows[i], "path") < str(rows[j], "path") })
	return rows
}

// Count extra public asset citations without opening those notes unless
// requested. An identical path and revision in the selected works wins.
func (s *session) withAssetNotes(rows []M, at int, include bool) ([]M, int) {
	seen := map[string]bool{}
	for _, row := range rows {
		seen[fmt.Sprintf("%s@%d", row["path"], row["version"])] = true
	}
	selected := len(rows)
	for _, id := range s.log.order {
		if s.log.versions[id][0].Kind != "asset" {
			continue
		}
		asset := s.find(id, at, 0)
		if asset == nil {
			continue
		}
		for _, link := range asset.Refs {
			key := fmt.Sprintf("%s@%d", link.Target, link.Version)
			if !isWorkspaceNote(link.Target) || seen[key] {
				continue
			}
			seen[key] = true
			if include {
				if row := s.noteRefRow(id, link, at); row != nil {
					rows = append(rows, row)
				}
			}
		}
	}
	return rows, len(seen) - selected
}

// A formal read exposes only what this version cited. Even metadata from
// newer internal drafts must not drift into the historical response.
func pinnedNotesOnly(rows []M) {
	for _, row := range rows {
		delete(row, "pending")
		delete(row, "currentVersion")
		delete(row, "currentHash")
		delete(row, "stale")
	}
}

func noteRefWarnings(rows []M) []string {
	warnings := []string{}
	for _, row := range rows {
		var changes []string
		if row["stale"] == true {
			changes = append(changes, fmt.Sprintf("已更新到第 %d 版", row["currentVersion"]))
		}
		if row["pending"] == true {
			changes = append(changes, "有未同步的外部修改")
		}
		if len(changes) > 0 {
			warnings = append(warnings, fmt.Sprintf("引用笔记 %s %s，本稿仍采用第 %d 版。", row["path"], strings.Join(changes, "，"), row["version"]))
		}
	}
	return warnings
}

func appendNoteRefs(text string, rows []M) string {
	if len(rows) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteString("\n")
	}
	b.WriteString("\n## 引用笔记\n")
	for _, row := range rows {
		fmt.Fprintf(&b, "\n### %s（第 %d 版）\n\n%s\n", row["path"], row["version"], row["text"])
	}
	return b.String()
}
