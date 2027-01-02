package skill

import (
	"fmt"
	"slices"
	"strings"
)

func noteChangeHints(basis M) []string {
	changes := obj(basis["noteChanges"])
	var hints []string
	for _, path := range texts(basis["changed"]) {
		change := obj(changes[path])
		if change == nil {
			continue
		}
		label := "修改或删除了已有内容"
		switch change["kind"] {
		case "appendedOnly":
			label = "仅末尾追加了正文，请核对新增设定"
		case "unchangedText":
			label = "正文相同，版本已变化"
		}
		if names := texts(change["changedSections"]); len(names) > 0 {
			label += "，待核标题节 " + strings.Join(names, "、")
		} else if change["selectionChanged"] == false {
			label += "，选区正文未变"
		} else if change["selectionChanged"] == true {
			label += "，选区正文已变"
		}
		if change["refsChanged"] == true {
			label += "，引用关系已变"
		}
		if change["wholeInput"] == true {
			label += "，另有整篇引用"
		}
		hints = append(hints, fmt.Sprintf("%s v%v → v%v %s", path, change["fromVersion"], change["toVersion"], label))
	}
	return hints
}

func timingSummary(stats M) string {
	var parts []string
	if has(stats, "voicedShots") {
		parts = append(parts, fmt.Sprintf("发声 %v 字", stats["spokenChars"]), fmt.Sprintf("含台词 %v 镜", stats["voicedShots"]))
	} else {
		parts = append(parts, fmt.Sprintf("对白 %v 字", stats["dialogueChars"]), fmt.Sprintf("旁白 %v 字", stats["narrationChars"]))
	}
	label := "整集试读"
	switch stats["trialScope"] {
	case "speech":
		label = "纯发声试读"
	case "performance":
		label = "完整排演"
	}
	for _, field := range [][2]string{{"targetMs", "目标"}, {"trialMs", label}, {"durationMs", "分镜"}} {
		if v := stats[field[0]]; v != nil {
			parts = append(parts, fmt.Sprintf("%s %v 毫秒", field[1], v))
		}
	}
	for _, k := range []string{"trialDifferenceMs", "differenceMs"} {
		if has(stats, k) {
			parts = append(parts, fmt.Sprintf("与目标相差 %+d 毫秒", num(stats[k])))
		}
	}
	if has(stats, "trialMs") && !has(stats, "trialScope") {
		parts = append(parts, "计时范围未标明")
	}
	if b := obj(stats["budget"]); b != nil {
		label := "场次预算"
		if !has(b, "durationMs") {
			label = "已填预算"
		}
		parts = append(parts, fmt.Sprintf("%s %v 毫秒", label, b["knownMs"]))
		if has(b, "differenceMs") {
			parts = append(parts, fmt.Sprintf("预算与目标相差 %+d 毫秒", num(b["differenceMs"])))
		}
		if has(b, "reviewHint") {
			parts = append(parts, str(b, "reviewHint"))
		}
	}
	if has(stats, "spokenBlocks") && !has(stats, "trialMs") {
		parts = append(parts, "尚无试读时长，按表演节奏连读并核对停顿、动作和留白")
	}
	if has(stats, "pauseHint") {
		parts = append(parts, str(stats, "pauseHint"))
	}
	for _, row := range optionalRows(stats, "timeline") {
		if !has(row, "shotTrialMs") || num(row["shotTrialDifferenceMs"]) > 0 {
			continue
		}
		verdict := "镜长未填"
		if has(row, "shotTrialDifferenceMs") {
			verdict = fmt.Sprintf("与镜长相差 %+d 毫秒", num(row["shotTrialDifferenceMs"]))
		}
		parts = append(parts, fmt.Sprintf("%s 含停顿试读 %v 毫秒，%s", row["key"], row["shotTrialMs"], verdict))
	}
	if has(stats, "reviewHint") {
		parts = append(parts, str(stats, "reviewHint"))
	}
	return strings.Join(append(parts, texts(stats["warnings"])...), "，")
}

func (m manager) window(first, n int, at any) M {
	check(first >= 1 && first <= n, "--review-from 需要在本集或之前的正集号")
	sizes := map[int]int{}
	episodes := map[int]episodePace{}
	for start := first; start <= n; start += 100 {
		index := map[string]int{}
		var ids []string
		for i := start; i <= min(n, start+99); i++ {
			id := draftPath(i)
			index[id] = i
			ids = append(ids, id)
		}
		query := M{"at": at, "workspace": "internal", "collection": "notesJSON", "where": M{"id": M{"in": ids}}, "select": []string{"id", "text"}, "limit": 100, "maxBytes": 1048576}
		for {
			page := m.data("find", query)
			for _, row := range rows(page, "items") {
				number := index[str(row, "id")]
				if v, ok := paceInDraft(number, str(row, "text")); ok {
					sizes[number] = v.SpokenChars
					episodes[number] = v
				}
			}
			if page["next"] == nil {
				break
			}
			query["cursor"] = page["next"]
		}
	}
	out := paceWindow(sizes, first, n)
	if has(out, "meanChars") {
		ordered := make([]episodePace, 0, len(episodes))
		for i := first; i <= n; i++ {
			ordered = append(ordered, episodes[i])
		}
		attachEpisodes(out, ordered)
	}
	out["at"] = at
	return out
}

func (m manager) review(o episodeOptions) string {
	check(o.board == "" || o.targetID != "", "--board 请配合 --target 指定已采用单集和分镜 ID")
	check(len(o.shots) == 0 || o.board != "", "--shot-trial-ms 请用 --target 和 --board 明确本次试读的分镜稿")
	args := M{"number": o.number}
	if o.targetID != "" {
		args = M{"target": o.targetID}
	}
	if o.sources {
		args["limit"] = 100
		args["textLimit"] = 160
	}
	ctx := m.data("episode-context", args)
	cur := object(ctx, "current")
	check(cur["missing"] != true, "没有已保存的单集")
	var ep, data, body M
	if o.targetID != "" {
		data = m.data("checkout", M{"target": o.targetID, "at": ctx["at"]})
		ep = one(object(data, "product"), "episodes")
	} else {
		data = m.note(draftPath(o.number), ctx["at"])
		body = decode(noteText(data))
		ep = object(body, "episode")
	}
	lines := append([]string{fmt.Sprintf("已保存 v%v@%v", cur["version"], cur["commit"])}, alerts(ctx, nil)...)
	review := obj(cur["draftReview"])
	changed := texts(review["changed"])
	if review["needsReview"] == true {
		lines = append(lines, "依据已变，请重核 "+strings.Join(changed, "、"))
	}
	if review["preambleChanged"] == true {
		lines = append(lines, "规划总纲有变化，尚未登记为全局依据，请核对适用范围")
	}
	if review["untracked"] == true {
		lines = append(lines, "未登记规划依据，汇总前按当前版本核对并修订")
	}
	plan := obj(body["planning"])
	if o.number > 1 && review["needsReview"] == true {
		id, op := draftPath(o.number-1), "read"
		if prev := obj(plan["previous"]); prev != nil {
			id, op = str(prev, "target"), "checkout"
		}
		if slices.Contains(changed, id) {
			current := m.data(op, M{"target": id, "at": ctx["at"]})
			lines = append(lines, m.previousDiff(plan, o.number, current)...)
		}
	}
	if o.keys && len(texts(plan["notes"])) > 0 {
		lines = append(lines, "原稿笔记 "+strings.Join(texts(plan["notes"]), "、"))
	}
	if o.keys && has(body, "selection") {
		lines = append(lines, "原选区 "+encode(body["selection"]))
	}
	basis := obj(cur["creativeBasis"])
	lines = append(lines, noteChangeHints(basis)...)
	explicit, recorded := o.target > 0, o.trial == 0
	lines = append(lines, o.restore(ep, basis["targetMs"], obj(basis["draftTrial"]), obj(basis["draftBudget"]))...)
	if recorded && o.trial > 0 {
		label := fmt.Sprintf("试读来自第%v集草稿 v%v", basis["number"], basis["draftVersion"])
		if explicit {
			label += "，按本次目标对照"
		}
		lines = append(lines, label)
	}
	if basis != nil && (o.sources || o.keys || basis["needsReview"] == true) {
		lines = append(lines, "创作依据 "+encode(basis))
	}
	flags := M{}
	for k, v := range cur {
		if v == true {
			flags[k] = v
		}
	}
	if len(flags) > 0 {
		lines = append(lines, encode(flags))
	}
	sources := optionalRows(ctx, "sources")
	if num(ctx["sourceCount"]) > len(sources) || slices.ContainsFunc(sources, func(s M) bool { return s["pending"] == true || s["stale"] == true || s["truncated"] == true }) {
		lines = append(lines, "取材有变化或未展开，请查 episode-context 和 impact")
	}
	script := o.timing
	script.shots = nil
	lines[0] += " 剧本 " + timingSummary(script.scriptStats(ep))
	check(o.number > 0 || o.review == 0, "--review-from 只用于已存草稿 --number")
	if o.number > 0 && (o.review > 0 || o.short) {
		window := m.window(max(1, o.review), o.number, ctx["at"])
		lines = append(lines, windowSummary(window))
		if episodes, ok := window["episodes"].([]episodePace); ok && o.keys {
			lines = append(lines, "逐集出场表（按场次登记，缺名不代表缺席）")
			for _, row := range episodes {
				cast := strings.Join(row.Cast, "、")
				if cast == "" {
					cast = "未列人物"
				}
				if len(row.MissingCast) > 0 {
					cast += "（第" + numbers(row.MissingCast) + "场未填）"
				}
				lines = append(lines, fmt.Sprintf("第%d集 %s", row.Number, cast))
			}
		}
	}
	if o.targetID != "" && o.board == "" && num(ctx["boardCount"]) > 0 {
		ids := []string{}
		for _, b := range rows(ctx, "boards") {
			ids = append(ids, required(b, "id"))
		}
		if num(ctx["boardCount"]) == 1 && len(ids) == 1 {
			o.board = ids[0]
		} else {
			lines = append(lines, fmt.Sprintf("有 %v 份分镜，请用 --board 指定复盘稿 %s", ctx["boardCount"], strings.Join(ids, " ")))
		}
	}
	if o.board != "" {
		selected := m.data("checkout", M{"target": o.board, "at": ctx["at"]})
		root := object(selected, "object")
		b := obj(root["basis"])
		check(root["kind"] == "storyboard" && b["target"] == o.targetID, "请提供本集的分镜 ID")
		if b["snapshot"] != object(data, "basis")["snapshot"] {
			lines = append(lines, fmt.Sprintf("分镜沿用旧依据 @%v，按分镜实际对白复核", b["at"]))
		}
		stats := o.boardStats(str(ep, "key"), boardShots(object(selected, "product")), nil)
		lines = append(lines, o.board+" "+timingSummary(stats))
	}
	lines = append(lines, render(ep, o.keys || o.sources, false))
	if o.sources && basis != nil {
		paths := texts(basis["notes"])
		if basis["noPlan"] != true {
			paths = append([]string{required(basis, "plan")}, paths...)
		}
		for _, path := range paths[:min(20, len(paths))] {
			v := obj(basis["inputs"])[path]
			if path == basis["plan"] {
				v = basis["planVersion"]
			}
			data := m.data("read", M{"target": path, "version": v})
			if names := obj(basis["noteSections"])[path]; names != nil {
				titles := texts(names)
				for i, part := range noteSections(data, names) {
					lines = append(lines, fmt.Sprintf("%s v%v 标题节 %s\n%s", path, v, titles[i], noteExcerpt(part)))
				}
				continue
			}
			text := noteSelection(data, obj(basis["noteLines"])[path])
			if path == basis["plan"] {
				all := strings.Split(text, "\n")
				text = withoutConstraints(noteSelection(data, basis["lines"]))
				for _, val := range values(basis["constraintLines"]) {
					j := num(val) - 1
					check(j >= 0 && j < len(all), "约束行号无效")
					text += "\n" + all[j]
				}
			}
			lines = append(lines, fmt.Sprintf("%s v%v %s", path, v, noteExcerpt(text)))
		}
		if len(paths) > 20 {
			lines = append(lines, fmt.Sprintf("已列 20/%d 份创作依据，余项按路径和版本回读", len(paths)))
		}
	}
	if o.sources && num(ctx["sourceCount"]) > 0 {
		lines = append(lines, fmt.Sprintf("原依据摘录 %d/%v 段，按首次引用列出", len(sources), ctx["sourceCount"]))
		for _, src := range sources {
			line := fmt.Sprintf("%v v%v ← %v %v", src["key"], src["version"], src["via"], src["text"])
			labels := []string{}
			for _, k := range []string{"pending", "stale", "truncated", "viaStale"} {
				if src[k] == true {
					labels = append(labels, k)
				}
			}
			if len(labels) > 0 {
				line += " [" + strings.Join(labels, ",") + "]"
			}
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func noteExcerpt(text string) string {
	if chars := []rune(text); len(chars) > 240 {
		return string(chars[:240]) + "…（节选）"
	}
	return text
}
