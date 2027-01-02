package skill

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func detail(v M, keys bool) (string, string) {
	prefix, extra := "", ""
	if keys {
		name := str(v, "key")
		if refs := optionalStrings(v, "from"); len(refs) > 0 {
			name += "←" + strings.Join(refs, ",")
		}
		prefix = "[" + name + "] "
	}
	if has(v, "extra") {
		extra = " " + encode(v["extra"])
	}
	return prefix, extra
}

func render(ep M, keys, ending bool) string {
	episodeNodes(ep, 1)
	pre, extra := detail(ep, keys)
	var result []string
	if line := pre + str(ep, "title") + extra; line != "" {
		result = append(result, line)
	}
	if has(ep, "summary") {
		result = append(result, str(ep, "summary"))
	}
	scenes := rows(ep, "scenes")
	skip := 0
	if ending {
		for _, s := range scenes {
			skip += len(rows(s, "blocks"))
		}
		skip = max(0, skip-2)
	}
	labels := map[string]string{"action": "△", "dialogue": "", "narration": "【旁白】", "sound": "【音效】", "subtitle": "【字幕】", "transition": "【转场】"}
	for i, scene := range scenes {
		blocks := rows(scene, "blocks")
		if skip >= len(blocks) {
			skip -= len(blocks)
			continue
		}
		pre, extra = detail(scene, keys)
		parts := []string{fmt.Sprint(i + 1)}
		for _, k := range []string{"location", "time", "setting"} {
			if has(scene, k) {
				parts = append(parts, str(scene, k))
			}
		}
		if cast := optionalStrings(scene, "cast"); len(cast) > 0 {
			parts = append(parts, strings.Join(cast, "、"))
		}
		result = append(result, pre+strings.Join(parts, " ")+extra)
		for _, b := range blocks[skip:] {
			pre, extra = detail(b, keys)
			label, who := labels[str(b, "kind")], str(b, "speaker")
			if b["kind"] == "dialogue" && who == "" {
				label = "【对白】"
			}
			if has(b, "delivery") {
				who += "〔" + str(b, "delivery") + "〕"
			}
			if has(b, "tone") {
				who += "（" + str(b, "tone") + "）"
			}
			if who != "" {
				who += "　"
			}
			result = append(result, pre+label+who+str(b, "text")+extra)
		}
		skip = 0
	}
	return strings.Join(result, "\n")
}
func excerpt(book bookInput) string {
	raw := book.product
	_, extra := detail(raw, false)
	lines := []string{str(raw, "title") + extra}
	for _, ch := range rows(raw, "chapters") {
		_, extra = detail(ch, false)
		lines = append(lines, "["+str(ch, "key")+"] "+str(ch, "title")+extra)
		for _, p := range rows(ch, "paragraphs") {
			_, extra = detail(p, false)
			key := str(p, "key")
			label := key
			if n := book.positions[key]; key != fmt.Sprintf("p%d", n) {
				label = fmt.Sprintf("第%d段 %s", n, key)
			}
			lines = append(lines, label+" "+str(p, "text")+extra)
		}
	}
	return strings.Join(lines, "\n")
}

func alerts(ctx, explicit M) []string {
	var out []string
	for _, field := range [][2]string{{"pendingCount", "待同步"}, {"diagnosticCount", "诊断"}, {"openCount", "全库候选"}} {
		if n := num(ctx[field[0]]); n > 0 {
			out = append(out, fmt.Sprint(field[1], n))
		}
	}
	for _, field := range [][2]string{{"candidates", "relatedOpenCount"}, {"humanChanges", "humanChangeCount"}, {"notes", "noteCount"}} {
		k, total := field[0], num(ctx[field[1]])
		if total == 0 {
			continue
		}
		sample := rows(ctx, k)
		sample = slices.Clone(sample[:min(8, len(sample))])
		clipped := false
		if k == "notes" {
			for i, item := range sample {
				row := maps.Clone(item)
				sample[i] = row
				if has(explicit, str(row, "id")) {
					delete(row, "text")
				} else if text := []rune(str(row, "text")); len(text) > 120 {
					row["text"], row["truncated"] = string(text[:120]), true
				}
				clipped = clipped || row["truncated"] == true
			}
			if clipped {
				out = append(out, "相关笔记有摘录，请核对原文，只读用 --reference，采用时选 --note-section、--note-lines 或 --note")
			}
		}
		out = append(out, fmt.Sprintf("%s %d/%d %s", k, len(sample), total, encode(sample)))
		if len(sample) < total {
			out = append(out, k+" 未列完，按 episode-context、changes 和 refs 核对")
		}
	}
	return out
}

func priorEpisode(data M) M {
	if has(data, "product") {
		return one(object(data, "product"), "episodes")
	}
	return object(decode(noteText(data)), "episode")
}
func (m manager) previousDiff(plan M, n int, current M) []string {
	var before M
	if original := obj(plan["previous"]); original != nil {
		data := m.data("checkout", M{"target": original["target"], "at": original["at"]})
		check(eq(data["basis"], original), "请核对上集历史检出")
		before = priorEpisode(data)
	} else if version := obj(plan["inputs"])[draftPath(n-1)]; version != nil {
		before = priorEpisode(m.data("read", M{"target": draftPath(n - 1), "version": version}))
	} else {
		return nil
	}
	after := priorEpisode(current)
	if eq(before, after) {
		return []string{"上集正文相同，请核对来源或版本变化"}
	}
	a, b := render(before, true, false), render(after, true, false)
	if a == b {
		x, _ := json.MarshalIndent(before, "", "  ")
		y, _ := json.MarshalIndent(after, "", "  ")
		a, b = string(x), string(y)
	}
	left, right := strings.Split(a, "\n"), strings.Split(b, "\n")
	// Trim the common prefix and suffix in linear time, keeping every changed
	// line, including edits before the short ending displayed by context.
	start := 0
	for start < len(left) && start < len(right) && left[start] == right[start] {
		start++
	}
	for len(left) > start && len(right) > start && left[len(left)-1] == right[len(right)-1] {
		left = left[:len(left)-1]
		right = right[:len(right)-1]
	}
	lines := []string{"上集正文变更（含节选以外的改动）", "--- 采用时", "+++ 现行"}
	for _, line := range left[start:] {
		lines = append(lines, "-"+line)
	}
	for _, line := range right[start:] {
		lines = append(lines, "+"+line)
	}
	return lines
}

func (m manager) context(o episodeOptions) (string, M) {
	spec := wire(o.spec)
	var supplied M
	if o.book != "" {
		supplied = mustFile(o.book)
		basis := object(object(supplied, "data"), "basis")
		spec["basis"], spec["project"] = basis, basis["project"]
	} else {
		spec["project"] = m.data("brief", M{})["project"]
	}
	book := m.source(spec, supplied)
	in := m.inputs(book, spec, nil)
	ctx, prev, marks, card := in.ctx, in.prev, in.marks, in.card
	spec = object(card, "spec")
	n := o.number
	cur := object(ctx, "current")
	review := obj(cur["draftReview"])
	notes, dropped := texts(spec["notes"]), texts(spec["dropNotes"])
	var prior, old M
	if o.revise > 0 {
		check(num(cur["version"]) == o.revise, "请先 read 核对要修订的草稿版本")
		data := m.note(draftPath(n), ctx["at"])
		prior = savedDraft(data, n, nil, false)
		old = obj(decode(noteText(data))["planning"])
		original := texts(old["notes"])
		for _, path := range dropped {
			check(!slices.Contains(notes, path) && slices.Contains(original, path), "--drop-note 只用于本次不再采用的原稿笔记")
		}
		for _, path := range original {
			check(slices.Contains(notes, path) || slices.Contains(dropped, path), "原稿笔记未核对，请用 --note、--note-lines、--note-section 或 --note-sections 继续跟踪，确认不再使用时显式 --drop-note "+path)
		}
		card["baseHash"] = data["hash"]
	} else {
		check(len(dropped) == 0, "--drop-note 仅用于 --revise")
		check(cur["missing"] == true, fmt.Sprintf("第%d集已有稿，请 read 后按版本修订", n))
	}
	var known M
	if o.seen != "" {
		seen := mustFile(o.seen)
		if prev != nil && !has(prev, "product") && num(seen["number"]) == n-1 && seen["project"] == ctx["project"] && seen["hash"] == prev["hash"] && seen["commit"] == object(prev, "object")["commit"] {
			known = obj(seen["marks"])
		}
	}
	lines := append([]string{fmt.Sprintf("第%d集 @%v", n, ctx["at"])}, alerts(ctx, in.notes)...)
	if known["config"] != marks["config"] {
		lines = append(lines, "配置 "+str(object(ctx, "config"), "text"))
	}
	if prev != nil && known == nil {
		if has(prev, "product") {
			lines = append(lines, fmt.Sprintf("已采用上集 %s @%v", object(prev, "object")["id"], object(prev, "basis")["at"]))
		}
		lines = append(lines, "上集 "+render(priorEpisode(prev), false, true))
		if total := num(object(ctx, "previous")["blockCount"]); total > 2 {
			lines = append(lines, fmt.Sprintf("上集结尾节选 2/%d 块，完整前情请按版本回读", total))
		}
	}
	if o.revise > 0 && prev != nil && (slices.Contains(texts(review["changed"]), str(object(prev, "object"), "id")) || obj(old["previous"])["target"] != spec["previousEpisode"]) {
		lines = append(lines, m.previousDiff(old, n, prev)...)
	}
	for _, path := range o.reading {
		check(strings.HasPrefix(path, "workspace/") && !has(in.notes, path), "只读参考须为未被本集采用的内部笔记")
		data := m.note(path, ctx["at"])
		lines = append(lines, fmt.Sprintf("仅参考 %s v%v %s", path, object(data, "object")["version"], noteText(data)))
	}
	sectionMarks := M{}
	for _, path := range notes {
		data := object(in.notes, path)
		if names := obj(spec["noteSections"])[path]; names != nil {
			titles := texts(names)
			previous := obj(obj(known["noteSections"])[path])
			refsHash := digest(optionalRows(object(data, "object"), "refs"))
			hashes := M{}
			sectionMarks[path] = M{"refsHash": refsHash, "sectionHashes": hashes}
			for i, part := range in.sections[path] {
				// Carry forward every selected section, including those omitted from display.
				title, hash := titles[i], digest(part)
				hashes[title] = hash
				if previous["refsHash"] == refsHash && obj(previous["sectionHashes"])[title] == hash {
					continue
				}
				lines = append(lines, fmt.Sprintf("采用 %s v%v 标题节 %s\n%s", path, object(data, "object")["version"], title, part))
			}
			continue
		}
		limits := obj(spec["noteLines"])[path]
		if limits == nil && obj(known["notes"])[path] == data["hash"] {
			continue
		}
		scope := ""
		if pair := values(limits); len(pair) == 2 {
			scope = fmt.Sprintf(" 第%v至%v行", pair[0], pair[1])
		}
		lines = append(lines, fmt.Sprintf("采用 %s v%v%s %s", path, object(data, "object")["version"], scope, noteSelection(data, limits)))
	}
	if len(sectionMarks) > 0 {
		marks["noteSections"] = sectionMarks
	}
	card["marks"] = marks
	for _, path := range texts(card["wholeInputs"]) {
		if in.sections[path] != nil || has(obj(spec["noteLines"]), path) || slices.Contains(o.reading, path) {
			lines = append(lines, path+" 另有整篇引用，复核仍按完整版本")
		}
	}
	if spec["noPlan"] != true && known != nil && known["plan"] != marks["plan"] {
		lines = append(lines, "规划已更新，请复核本集内容和跨集约束")
	}
	if o.revise > 0 {
		lines = append(lines, noteChangeHints(review)...)
		if has(old, "noteSections") && !eq(old["noteSections"], spec["noteSections"]) {
			lines = append(lines, "原稿标题节 "+encode(old["noteSections"])+"，请核对本次选区变化")
		}
		if spec["noPlan"] == true && has(old, "plan") {
			lines = append(lines, fmt.Sprintf("本次不再自动跟踪原规划 %s v%v，请核对原约束", old["plan"], old["version"]))
		}
		if n > 1 && spec["noPrevious"] == true && (old["previous"] != nil || has(obj(old["inputs"]), draftPath(n-1))) {
			lines = append(lines, "本次不再自动跟踪原上集，请核对前情")
		}
		if len(dropped) > 0 {
			lines = append(lines, "本次不再跟踪 "+strings.Join(dropped, "、"))
		}
		if has(old, "targetMs") {
			lines = append(lines, fmt.Sprintf("原委托目标 %v 毫秒，修订时沿用。请复核新稿再提供试读。", old["targetMs"]))
		}
		if has(old, "scopes") {
			lines = append(lines, "原稿记忆范围 "+encode(old["scopes"]))
		}
		lines = append(lines, fmt.Sprintf("待修订 v%d %s", o.revise, render(prior, true, false)))
	}
	if prev != nil && obj(object(ctx, "previous")["draftReview"])["needsReview"] == true {
		lines = append(lines, fmt.Sprintf("第%d集依据有变化，请核对 episode-context 的 previous.draftReview", n-1))
	}
	if spec["noPrevious"] == true {
		lines = append(lines, "未自动引用上集")
	}
	if spec["noPlan"] == true {
		lines = append(lines, "未采用分集规划")
	} else {
		plan := object(ctx, "plan")
		if pair := values(plan["preambleLines"]); len(pair) == 2 {
			lines = append(lines, fmt.Sprintf("规划第%v至%v行含未纳入本集的总纲，按需回读 %s v%v，跨集依据用 @约束 指定", pair[0], pair[1], plan["id"], plan["version"]))
		}
		if review["preambleChanged"] == true {
			lines = append(lines, "原稿之后总纲有变动，请核对其适用范围")
		}
		lines = append(lines, texts(plan["constraintIssues"])...)
		lines = append(lines, "规划 "+str(plan, "text"))
		lines = append(lines, texts(plan["constraints"])...)
	}
	if book.product != nil {
		lines = append(lines, fmt.Sprintf("本集选取 %d/%d 段", len(book.keys), len(book.positions)))
		if len(book.outside) > 0 {
			lines = append(lines, "原著选区外有变化，仍按原检出读取。示例 "+strings.Join(book.outside, "、"))
		}
		lines = append(lines, "按全书段序对照规划和原句，直引时用段落短名填 from", excerpt(book))
	}
	return strings.Join(lines, "\n"), card
}
