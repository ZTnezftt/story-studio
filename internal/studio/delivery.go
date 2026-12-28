package studio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// An original TXT and a structured novel have different provenance. Never
// silently relabel a flattened work copy as the bytes the author supplied.
type sourceNovel struct {
	Format   string
	Title    string
	Chapters []struct {
		Title      string
		Paragraphs []struct{ Text string }
	}
}

func (src sourceNovel) matches(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	rest := string(raw)
	count := 0
	for _, c := range src.Chapters {
		for _, p := range c.Paragraphs {
			_, tail, ok := strings.Cut(rest, p.Text)
			if !ok {
				return false
			}
			rest = tail
			count++
		}
	}
	return count > 0
}

func (s *session) originalNovel(n *Object, unique bool, at int) (string, string) {
	body, ok := s.log.originals[n.ID]
	if !ok {
		first := s.find(n.ID, at, 1)
		body = enc(s.product(first, first.Commit))
	}
	var src sourceNovel
	if json.Unmarshal([]byte(body), &src) != nil || src.Format != "novel/1" {
		return body, "原文"
	}
	// Older structured projects can also carry the original in this one
	// reserved location. No client-selected path or metadata path is read.
	if unique {
		const path = "source/原著.txt"
		f := s.find(path, at, 0)
		if f != nil {
			b, readErr := s.view.Read(path)
			if readErr != nil || str(f.Fields, "digest") != sum(b) {
				fail("FILE_CONFLICT", "与导出版本对应的小说原件缺失或发生变化，请核对原件。")
			}
			if !src.matches(b) {
				fail("FILE_CONFLICT", "原著.txt 与导入的小说段落不符，请核对原件。")
			}
			return string(b), "原文"
		}
	}
	return src.body(), "正文（结构化导入版）"
}

func (src sourceNovel) body() string {
	var b strings.Builder
	b.WriteString(src.Title + "\n")
	for _, c := range src.Chapters {
		if c.Title != "" {
			b.WriteString("\n" + c.Title + "\n")
		}
		for _, p := range c.Paragraphs {
			b.WriteString("\n" + p.Text + "\n")
		}
	}
	return b.String()
}

func (s *session) delivery(r M, at int) M {
	var ids []string
	for _, id := range s.log.order {
		c := s.log.versions[id][0]
		if c.seq <= at && (c.Kind == "novel" || c.Kind == "screenplay" || c.Kind == "storyboard") {
			ids = append(ids, id)
		}
	}
	var novel, script *Object
	novels := map[string]*Object{}
	boards := map[string][]*Object{}
	target := str(r, "target")
	for _, id := range ids {
		o := s.get(id, at)
		switch o.Kind {
		case "novel":
			novels[id] = o
		case "screenplay":
			if target != "" && target != id {
				continue
			}
			if script != nil {
				fail("AMBIGUOUS", "项目有多份剧本，请指定要导出的剧本。")
			}
			script = o
		case "storyboard":
			if o.Basis != nil {
				boards[o.Basis.Target] = append(boards[o.Basis.Target], o)
			}
		}
	}
	if target != "" && script == nil {
		fail("NOT_FOUND", "找不到指定剧本。")
	}
	if script != nil && script.Basis != nil {
		novel = novels[script.Basis.Target]
		if novel == nil {
			fail("INVALID_REFERENCE", "找不到剧本关联的小说。")
		}
	} else if len(novels) == 1 {
		for _, n := range novels {
			novel = n
		}
	} else if len(novels) > 1 {
		fail("AMBIGUOUS", "项目有多份小说，无法确定当前剧本的原著。")
	}
	if script == nil && novel == nil {
		fail("NO_CONTENT", "还没有可导出的小说或剧本。")
	}

	var names, contents []string
	warnings := []string{}
	add := func(label, ext, text string) {
		names = append(names, fmt.Sprintf("%02d-%s.%s", len(names)+1, label, ext))
		contents = append(contents, text)
	}
	if novel != nil {
		text, label := s.originalNovel(novel, len(novels) == 1, at)
		add("小说"+label, "txt", text)
		if label != "原文" {
			warnings = append(warnings, "没有原始 TXT。小说按首次导入的章节和段落排版，已在文件名中标明。")
		}
	} else {
		warnings = append(warnings, "项目未导入小说，此次只导出已有稿件。")
	}
	table := newShotTable()
	count := 0
	if script != nil {
		add("剧本", "fountain", s.fountain(script, at))
		count = len(script.Children)
		for i, epID := range script.Children {
			choices := boards[epID]
			if len(choices) == 0 {
				warnings = append(warnings, fmt.Sprintf("第 %d 集尚无分镜。", i+1))
				continue
			}
			if len(choices) > 1 {
				fail("AMBIGUOUS", fmt.Sprintf("第 %d 集存在多份独立分镜，无法自动确定采用稿。", i+1))
			}
			board := choices[0]
			if board.Basis.At < at {
				ep := s.get(epID, at)
				old := board.Basis.Snapshot
				if old == "" {
					prev := s.get(epID, board.Basis.At)
					old = s.fingerprint(prev, s.assemble(prev, board.Basis.At, nil), board.Basis.At)
				}
				if old != s.fingerprint(ep, s.assemble(ep, at, nil), at) {
					warnings = append(warnings, fmt.Sprintf("第 %d 集剧本已改动，分镜仍按原依据呈现。", i+1))
				}
			}
			s.addShots(table, board, at, i+1)
		}
		if table.shots > 0 {
			add("分镜", "csv", table.finish())
		}
		if table.fallback > 0 {
			warnings = append(warnings, fmt.Sprintf("%d 镜未单独标明起落幅，完整画面已保留在动作列。", table.fallback))
		}
	} else {
		warnings = append(warnings, "剧本和分镜尚未入库。")
	}
	// Explicitly cited workspace notes travel with the delivery at their
	// pinned version; unreferenced notes never enter the ZIP.
	roots := []*Object{novel, script}
	for _, choices := range boards {
		for _, board := range choices {
			roots = append(roots, board)
		}
	}
	for _, row := range s.collectNoteRefs(roots, at, true) {
		label := strings.TrimSuffix(strings.TrimPrefix(str(row, "path"), "workspace/"), ".md")
		label = strings.ReplaceAll(label, "/", "-")
		add("引用笔记-"+label, "md", str(row, "text"))
		warnings = append(warnings, noteRefWarnings([]M{row})...)
	}
	out := M{"title": s.title, "at": at, "format": "zip", "files": names, "warnings": warnings, "episodes": count, "shots": table.shots, "durationMs": table.ms}
	if r["preview"] == true {
		return out
	}
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for i, name := range names {
		w, err := z.Create(name)
		must(err)
		_, err = w.Write([]byte(contents[i]))
		must(err)
	}
	must(z.Close())
	out["content"] = buffer.Bytes()
	return out
}
