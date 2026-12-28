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
		pinned := s.find(l.Target, at, l.Version)
		if pinned == nil {
			continue
		}
		cur := s.find(l.Target, s.at, 0)
		row := M{"path": l.Target, "kind": l.Kind, "from": o.ID, "version": l.Version,
			"hash": pinned.Hash(), "text": str(pinned.Fields, "text"), "pending": s.dirty(l.Target)}
		if cur != nil {
			row["currentVersion"] = cur.Version
			row["currentHash"] = cur.Hash()
			row["stale"] = cur.Version != l.Version
		}
		rows = append(rows, row)
	}
	return rows
}

// collectNoteRefs gathers cited notes from the given roots (including
// descendants) plus every current asset, deduplicated by path+version.
func (s *session) collectNoteRefs(roots []*Object, at int, includeAssets bool) []M {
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
	for _, id := range s.log.order {
		if includeAssets && s.log.versions[id][0].Kind == "asset" {
			if o := s.find(id, at, 0); o != nil {
				visit(o)
			}
		}
	}
	sort.Slice(rows, func(i, j int) bool { return str(rows[i], "path") < str(rows[j], "path") })
	return rows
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
		if row["pending"] == true {
			warnings = append(warnings, fmt.Sprintf("引用笔记 %s 有未同步的外部修改，导出仍按 pin 的第 %d 版。", row["path"], row["version"]))
		} else if row["stale"] == true {
			warnings = append(warnings, fmt.Sprintf("引用笔记 %s 已更新到第 %d 版，导出仍按 pin 的第 %d 版。", row["path"], row["currentVersion"], row["version"]))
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
