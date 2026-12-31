package studio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"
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
	if r["editHead"] != nil && need(r, "editHead") != s.editHead(at) {
		fail("INPUT_CHANGED", "选稿预览来自不同的保存历史。请在本作品中重新预览并核对分镜。")
	}
	var ids []string
	for _, id := range s.log.order {
		c := s.log.versions[id][0]
		if c.seq <= at && (c.Kind == "novel" || c.Kind == "screenplay" || c.Kind == "storyboard") {
			ids = append(ids, id)
		}
	}
	var novel, script *Object
	novels := map[string]*Object{}
	var scripts, novelChoices []M
	boards := map[string][]*Object{}
	target := str(r, "target")
	for _, id := range ids {
		o := s.get(id, at)
		switch o.Kind {
		case "novel":
			novels[id] = o
			novelChoices = append(novelChoices, M{"id": id, "title": o.Fields["title"]})
		case "screenplay":
			if target != "" && target != id {
				continue
			}
			scripts = append(scripts, M{"id": o.ID, "title": o.Fields["title"], "episodes": len(o.Children)})
			script = o
		case "storyboard":
			if o.Basis != nil {
				boards[o.Basis.Target] = append(boards[o.Basis.Target], o)
			}
		}
	}
	if len(scripts) > 1 {
		fail("AMBIGUOUS", "项目有多份剧本，请指定要导出的剧本。", M{"at": at, "scripts": scripts})
	}
	// A screenplay's source describes its provenance. It never authorizes
	// including the complete original in a delivery.
	if script != nil {
		if r["novelId"] != nil {
			novel = novels[need(r, "novelId")]
			if novel == nil {
				fail("INVALID_REFERENCE", "所选保存点没有这份小说。请从 novelChoices 选择。")
			}
		}
	} else {
		ensure(r["novelId"] == nil, "novelId attaches a novel to a screenplay. To export the novel alone use target")
		if target != "" {
			novel = novels[target]
			if novel == nil {
				fail("NOT_FOUND", "找不到指定剧本或小说。")
			}
		} else if len(novels) > 1 {
			fail("AMBIGUOUS", "项目有多份小说，请用 target 选择归档的小说。", M{"at": at, "novels": novelChoices})
		} else if len(novels) == 1 {
			novel = novels[str(novelChoices[0], "id")]
		}
	}
	if script == nil && novel == nil {
		fail("NO_CONTENT", "还没有可导出的小说或剧本。")
	}

	selected := selectBoards(script, boards, at, as[map[string]string](r["boardByEpisode"]))
	picks := map[string]string{}
	roots := []*Object{novel, script}
	var names, contents []string
	var issues []M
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
		if script != nil && script.Basis != nil && script.Basis.Target != novel.ID {
			warnings = append(warnings, "本次附带的小说与剧本登记的原著不同，请核对交付范围。")
		}
	}
	table := newShotTable()
	count := 0
	index := []M{}
	if script != nil {
		add("剧本", "fountain", s.fountain(script, at))
		warnings = append(warnings, s.scriptWarnings(script, at, true)...)
		count = len(script.Children)
		for i, epID := range script.Children {
			board := selected[epID]
			var row M
			if r["episodeIndex"] == true {
				ep := s.get(epID, at)
				row = M{"number": i + 1, "episode": epID, "episodeVersion": ep.Version, "shots": 0, "missingBoard": board == nil}
				index = append(index, row)
			}
			if board == nil {
				warnings = append(warnings, fmt.Sprintf("第 %d 集尚无分镜。", i+1))
				continue
			}
			picks[epID] = board.ID
			roots = append(roots, board)
			cut := s.boardReviewAt(board, at)
			alerts, review := s.boardReview(board, at, i+1, true, cut)
			warnings = append(warnings, alerts...)
			issues = append(issues, review...)
			s.addShots(table, board, cut, i+1)
			if row != nil {
				row["board"], row["boardVersion"], row["basisAt"] = board.ID, board.Version, board.Basis.At
				maps.Copy(row, cut.timing)
				row["boardWarnings"], row["reviewCount"] = len(alerts), len(review)
			}
		}
		if table.shots > 0 {
			add("分镜", "csv", table.finish())
		}
	}
	notes := s.collectNoteRefs(roots, at)
	selectedNotes := len(notes)
	includeAssets := r["includeAssetNotes"] == true
	notes, available := s.withAssetNotes(notes, at, includeAssets)
	if at != s.at {
		pinnedNotesOnly(notes)
	}
	noteWarnings := noteRefWarnings(notes)
	// Keep note paths, object IDs and private review data out of this file.
	if r["checklist"] == true {
		text := fmt.Sprintf("交付核对清单\n%d 集，%d 镜\n", count, table.shots)
		if len(warnings) == 0 && len(noteWarnings) == 0 {
			text += "没有待核对提示。\n"
		} else {
			// Only the first sentence is for recipients. Follow-up details
			// such as the two internal save positions stay in the receipt.
			for _, warning := range warnings {
				summary, _, _ := strings.Cut(warning, "。")
				text += summary + "。\n"
			}
			if len(noteWarnings) > 0 {
				text += fmt.Sprintf("有 %d 份引用笔记已更新或有未同步修改，附件沿用引用时的版本。\n", len(noteWarnings))
			}
		}
		add("核对清单", "txt", text)
	}
	warnings = append(warnings, noteWarnings...)
	for _, row := range notes {
		label := strings.TrimSuffix(strings.TrimPrefix(str(row, "path"), "workspace/"), ".md")
		label = strings.ReplaceAll(label, "/", "-")
		add("引用笔记-"+label, "md", str(row, "text"))
	}
	out := M{"title": s.title, "at": at, "format": "zip", "files": names, "warnings": warnings, "episodes": count, "shots": table.shots}
	out["includeAssetNotes"] = includeAssets
	out["noteCounts"] = M{"selected": selectedNotes, "assetAvailable": available, "assetIncluded": len(notes) - selectedNotes}
	if novel != nil {
		out["novelId"] = novel.ID
		out["novelTitle"] = novel.Fields["title"]
	}
	maps.Copy(out, TimingSummary(table.shots, table.timed, table.ms, table.voiced))
	if len(picks) != count {
		// The available boards are timed, but a missing episode has no runtime.
		delete(out, "durationMs")
	}
	if len(issues) > 0 {
		out["review"] = issues
	}
	if script != nil {
		out["target"] = script.ID
		out["screenplayTitle"] = script.Fields["title"]
		out["boardByEpisode"] = picks
		if script.Basis != nil {
			out["sourceNovelId"] = script.Basis.Target
		}
		if r["preview"] == true && len(novelChoices) > 0 {
			out["novelChoices"] = novelChoices
		}
	} else {
		out["target"] = novel.ID
	}
	if r["preview"] == true {
		if r["episodeIndex"] == true {
			ensure(script != nil, "episodeIndex requires a screenplay")
			out["episodeIndex"] = index
			out["editHead"], out["checklist"] = s.editHead(at), r["checklist"] == true
			selection := M{}
			for _, key := range []string{"format", "at", "editHead", "target", "boardByEpisode", "checklist", "includeAssetNotes", "novelId"} {
				if value, ok := out[key]; ok {
					selection[key] = value
				}
			}
			out["selection"] = selection
		}
		return out
	}
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for i, name := range names {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)})
		must(err)
		_, err = w.Write([]byte(contents[i]))
		must(err)
	}
	must(z.Close())
	out["content"] = buffer.Bytes()
	return out
}
