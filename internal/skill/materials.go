package skill

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"story.studio/headless/internal/studio"
)

type bookInput struct {
	receipt M
	selection
	ids     M
	outside []string
}

func (m manager) book(basis, supplied M) M {
	book := m.reply("checkout", M{"target": required(basis, "target"), "at": basis["at"]})
	data := object(book, "data")
	check(nonempty(str(basis, "editHead")) && eq(data["basis"], basis) && object(data, "object")["kind"] == "novel", "小说检出依据与项目不符")
	if supplied != nil {
		check(supplied["ok"] == true, "本地检出与库内原件不符")
		for _, k := range []string{"basis", "product", "hash", "object"} {
			check(eq(data[k], object(supplied, "data")[k]), "本地检出与库内原件不符，请重新检出")
		}
	}
	return book
}

func (m manager) locateSources(basis M, keys []string) (M, []string) {
	ids := M{}
	var outside []string
	for page := range slices.Chunk(keys, 1000) {
		result := m.data("locate", M{"basis": basis, "sourceKeys": page})
		items := rows(result, "items")
		check(len(items) == len(page), "原著选段与对象不符")
		for i, item := range items {
			check(item["key"] == page[i] && item["kind"] == "paragraph" && item["root"] == basis["target"], "原著选段与对象不符")
			ids[page[i]] = item["target"]
		}
		if num(result["otherChangeCount"]) > 0 {
			outside = texts(result["otherChanges"])
		}
	}
	check(len(ids) > 0 && len(ids) == len(keys), "没有有效的取材段落")
	return ids, outside
}

func (m manager) source(spec, supplied M) bookInput {
	o := draftOptions{format: scriptFormat, chapters: str(spec, "chapters"), paragraphs: str(spec, "paragraphs")}
	if spec["basis"] == nil {
		check(o.chapters == "" && o.paragraphs == "", "选取章段需要原著检出文件")
		return bookInput{selection: extract(nil, o)}
	}
	check((o.chapters == "") != (o.paragraphs == ""), "请指定有效的章节或段落范围")
	book := m.book(object(spec, "basis"), supplied)
	s := extract(book, o)
	ids, outside := m.locateSources(s.basis, s.keys)
	return bookInput{book, s, ids, outside}
}

func references(root M) []M {
	if root == nil {
		return []M{}
	}
	return []M{{"kind": "about", "target": root["id"], "version": root["version"], "at": root["commit"]}}
}

func (m manager) previous(n int, basis, source M) (M, []M) {
	if source == nil {
		source = m.data("checkout", M{"target": basis["target"], "at": basis["at"]})
	}
	root := object(source, "object")
	check(nonempty(str(basis, "editHead")) && eq(source["basis"], basis) && root["kind"] == "episode", "上集检出凭据与原稿不符")
	parent := m.data("read", M{"target": root["parent"], "at": basis["at"]})
	check(n > 1 && slices.Index(texts(object(parent, "object")["children"]), str(basis, "target")) == n-2, fmt.Sprintf("请选择剧本中的第%d集作为前情", n-1))
	ep := one(object(source, "product"), "episodes")
	pins := []M{pin(parent)}
	var keys []string
	for _, v := range episodeNodes(ep, n-1) {
		keys = append(keys, required(v.item, "key"))
	}
	for page := range slices.Chunk(keys, 1000) {
		items := rows(m.data("locate", M{"basis": basis, "keys": page}), "items")
		check(len(items) == len(page), "前情定位不完整")
		for i, r := range items {
			check(r["key"] == page[i], "前情短名不符")
			pins = append(pins, M{"target": r["target"], "version": r["base"], "hash": r["baseHash"]})
		}
	}
	return source, pins
}

func noteSelection(data M, limits any) string {
	text := noteText(data)
	if limits == nil {
		return text
	}
	lines := strings.Split(text, "\n")
	pair := values(limits)
	label := str(object(data, "object"), "id")
	check(len(pair) == 2, label+" 笔记行号无效")
	lo, hi := num(pair[0]), num(pair[1])
	check(lo > 0 && lo <= hi && hi <= len(lines), label+" 笔记行号已失效，请重新定位")
	selected := strings.Join(lines[lo-1:hi], "\n")
	check(nonempty(selected), label+" 所选行为空")
	return selected
}

// Keep each selected section separate in the guard. Joining the display
// strings first would lose the boundary between two selections.
func noteSections(data M, selectors any) []string {
	parts, err := studio.SelectNoteSections(noteText(data), texts(selectors))
	if err != nil {
		check(false, str(object(data, "object"), "id")+" "+err.Error())
	}
	return parts
}

func withoutConstraints(text string) string {
	lines := strings.Split(text, "\n")
	return strings.Join(slices.DeleteFunc(lines, func(s string) bool { return strings.HasPrefix(strings.TrimSpace(s), "@约束") }), "\n")
}

type materials struct {
	ctx, notes, prev, marks, card M
	sections                      map[string][]string
}

// Recompute all guards from the Store both before and after a save. Only
// selected note lines or sections may survive changes elsewhere in that same note.
func (m manager) inputs(book bookInput, spec M, keys []string) materials {
	spec = maps.Clone(spec)
	n := num(spec["number"])
	target := draftPath(n)
	args := M{"number": n, "after": spec["after"], "planLines": spec["lines"], "config": spec["config"], "plan": spec["plan"], "previousEpisode": spec["previousEpisode"], "textLimit": 10000, "limit": 100}
	for _, key := range []string{"noPlan", "noPrevious"} {
		if spec[key] == true {
			args[key] = true
		}
	}
	if keys != nil {
		args["draftKeys"] = keys
	}
	ctx := m.data("episode-context", args)
	if conflicts := values(ctx["keyConflicts"]); len(conflicts) > 0 {
		v := obj(conflicts[0])
		other := num(v["number"])
		check(false, fmt.Sprintf("重复 key %s，第%d集 %s 与第%d集 %s 冲突，请核对后指定短名", v["key"], n, target, other, draftPath(other)))
	}
	current := object(ctx, "current")
	check(ctx["project"] == spec["project"] && current["id"] == target && (book.basis == nil || book.basis["project"] == ctx["project"]), "项目或草稿目标不符")
	check(num(ctx["diagnosticCount"]) == 0 && current["pending"] != true, "请先查 status 核对诊断或未同步草稿")
	if ctx["planningChoices"] != nil {
		check(ctx["config"] != nil, "有多套创作配置，请按 handoff 的 planningChoices 指定 --config")
		check(false, "本配置有多份分集规划，请按 handoff 的 planningChoices 指定 --plan")
	}
	config, plan := object(ctx, "config"), obj(ctx["plan"])
	spec["config"], spec["plan"] = config["id"], plan["id"]
	notes, lines := texts(spec["notes"]), obj(spec["noteLines"])
	check(spec["config"] != spec["plan"], "配置与规划须分开")
	for path := range lines {
		check(slices.Contains(notes, path), "笔记行号与输入不符")
	}
	sections := obj(spec["noteSections"])
	for path := range sections {
		check(slices.Contains(notes, path) && strings.HasSuffix(path, ".md") && !has(lines, path), "笔记标题节与输入不符")
	}
	pins := map[string]M{}
	order := []string{}
	add := func(path string, p M) {
		if pins[path] == nil {
			order = append(order, path)
		}
		pins[path] = p
	}
	cited := map[string]bool{}
	material := func(path string) M {
		data := m.note(path, ctx["at"])
		add(path, pin(data))
		for _, ref := range optionalRows(data, "referencedNotes") {
			other := required(ref, "path")
			check(ref["pending"] != true && ref["stale"] != true, path+" 的引用 "+other+" 有变化，请先核对原依据")
			cited[other] = true
			add(other, M{"target": other, "version": ref["version"], "hash": ref["hash"]})
		}
		return data
	}
	planRefs := []M{}
	for _, k := range []string{"config", "plan"} {
		if k == "plan" && spec["noPlan"] == true {
			continue
		}
		row := object(ctx, k)
		path := required(row, "id")
		check(row["missing"] != true && row["pending"] != true, path+" 尚未保存或有外部修改")
		check(!nonempty(str(row, "issue")), str(row, "issue"))
		saved := material(path)
		if k == "plan" {
			if has(object(saved, "object"), "refs") {
				planRefs = rows(object(saved, "object"), "refs")
			}
			if row["constraintsTruncated"] == true {
				all := strings.Split(noteText(saved), "\n")
				nums := values(row["constraintLines"])
				const message = "无法按原版本回读全部约束，请核对规划与行号"
				check(object(saved, "object")["version"] == row["version"] && len(nums) == num(row["constraintCount"]), message)
				selected := []string{}
				for _, v := range nums {
					idx := num(v) - 1
					check(idx >= 0 && idx < len(all) && strings.HasPrefix(strings.TrimSpace(all[idx]), "@约束"), message)
					selected = append(selected, strings.TrimSpace(all[idx]))
				}
				row["constraints"] = selected
			}
		}
		if row["truncated"] == true {
			text := noteSelection(saved, row["lines"])
			if k == "plan" {
				text = withoutConstraints(text)
			}
			row["text"] = text
		}
		check(nonempty(str(row, "text")), path+" 所选内容为空")
	}
	materialNotes, ranges, hashes := M{}, M{}, M{}
	parts := make(map[string][]string, len(sections))
	pending := map[string]bool{}
	if len(notes) > 0 && num(ctx["pendingCount"]) > 0 {
		for _, file := range rows(m.data("status", M{}), "files") {
			pending[str(file, "path")] = true
		}
	}
	for _, path := range notes {
		check(path != spec["config"] && path != spec["plan"] && path != target, "配置、规划和本集草稿不能重复指定为记忆")
		check(strings.HasPrefix(path, "workspace/") && !pending[path], "请核对内部笔记 "+path)
		data := material(path)
		materialNotes[path] = data
		if has(lines, path) || has(sections, path) {
			refs := optionalRows(object(data, "object"), "refs")
			var selection any
			if has(sections, path) {
				parts[path] = noteSections(data, sections[path])
				selection = parts[path]
			} else {
				selection = noteSelection(data, lines[path])
			}
			ranges[path] = []any{selection, append([]M{}, refs...)}
		} else {
			hashes[path] = data["hash"]
		}
	}
	var prev M
	formal := []M{}
	if n > 1 && spec["noPrevious"] != true {
		p := object(ctx, "previous")
		check(p["missing"] != true && p["pending"] != true, "请先核对上集草稿与待同步文件，沿用正式上集可传 --previous-episode 单集ID")
		if p["adopted"] == true {
			check(num(p["position"]) == n-1 && p["pendingDescendants"] != true && p["pendingParent"] != true, fmt.Sprintf("请核实第%d集的顺序、内容与待同步修改", n-1))
			basis := obj(spec["previousBasis"])
			if basis == nil {
				prev = m.data("checkout", M{"target": p["id"], "at": ctx["at"]})
				basis = object(prev, "basis")
			}
			check(basis["target"] == p["id"], "上集选择与已核对依据不符")
			prev, formal = m.previous(n, basis, prev)
			spec["previousEpisode"], spec["previousBasis"] = p["id"], basis
		} else {
			prev = material(draftPath(n - 1))
			savedDraft(prev, n-1, nil, false)
		}
	}
	marks := M{"config": digest(config), "plan": digest(M{"id": plan["id"], "version": plan["version"], "commit": plan["commit"]}), "notes": hashes}
	stable := M{}
	guards := []M{}
	for _, path := range order {
		guards = append(guards, pins[path])
		if cited[path] || path != spec["config"] && path != spec["plan"] && !has(ranges, path) {
			stable[path] = pins[path]
		}
	}
	constraints := append([]string{}, texts(plan["constraints"])...)
	section := []any{plan["text"], constraints, planRefs, config["creativeHash"], ranges}
	related := []M{}
	for _, row := range optionalRows(ctx, "notes") {
		copy := maps.Clone(row)
		delete(copy, "viaStale")
		related = append(related, copy)
	}
	guard := digest([]any{spec, stable, section, related, ctx["candidates"], formal})
	card := M{"spec": spec, "requires": guards, "numbered": plan["numbered"] == true, "guard": guard}
	if len(cited) > 0 {
		card["wholeInputs"] = slices.Sorted(maps.Keys(cited))
	}
	if len(formal) > 0 {
		card["formalPins"] = formal
	}
	if book.ids != nil {
		card["sourceIds"] = book.ids
	}
	return materials{ctx: ctx, notes: materialNotes, prev: prev, marks: marks, card: card, sections: parts}
}
