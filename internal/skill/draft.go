package skill

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func scopes(ep M, notes []string, citations [][2]string) M {
	keys := map[string]bool{}
	for _, node := range episodeNodes(ep, 1) {
		keys[str(node.item, "key")] = true
	}
	out := M{}
	for _, pair := range citations {
		key, path := pair[0], pair[1]
		check(slices.Contains(notes, path), "请先用 --note、--note-lines、--note-section 或 --note-sections 加载采用的记忆 "+path)
		check(keys[key], fmt.Sprintf("第 %s 集没有短名 %s", ep["key"], key))
		list := texts(out[path])
		if !slices.Contains(list, key) {
			out[path] = append(list, key)
		}
	}
	return out
}

func savedDraft(data M, n int, source *selection, assembling bool) M {
	payload := decode(noteText(data))
	ep := object(payload, "episode")
	episodeNodes(ep, n)
	plan := obj(payload["planning"])
	notes := texts(plan["notes"])
	for _, path := range notes {
		check(has(obj(plan["inputs"]), path), fmt.Sprintf("第%d集记忆缺少版本", n))
	}
	if original := obj(plan["scopes"]); original != nil {
		var citations [][2]string
		for path, v := range original {
			for _, k := range texts(v) {
				citations = append(citations, [2]string{k, path})
			}
		}
		check(eq(scopes(ep, notes, citations), original), fmt.Sprintf("第%d集引用范围不符", n))
	}
	refs := optionalRows(object(data, "object"), "refs")
	if !has(payload, "basis") {
		only(payload, "planning episode", "有未核实的素材引用")
		check(len(refs) == 0, fmt.Sprintf("第%d集有未核实的素材引用", n))
		packageDraft(extract(nil, draftOptions{}), ep, draftOptions{number: n})
	} else {
		only(payload, "planning basis selection episode", "选区不符")
		region := object(payload, "selection")
		check(len(region) == 1 && (region["all"] == true || nonempty(str(region, "chapters")) || nonempty(str(region, "paragraphs"))), fmt.Sprintf("第%d集选区不符", n))
		if assembling {
			check(source != nil && eq(payload["basis"], source.basis) && eq(refs, references(source.root)), fmt.Sprintf("第%d集的原始依据或引用不符，请核对原检出", n))
			_, report := packageDraft(*source, ep, draftOptions{number: n})
			check(num(report["sourceLinks"]) > 0, fmt.Sprintf("第%d集没有直接引用，请先核对草稿", n))
		}
	}
	return ep
}

func trialFingerprint(ep M) string {
	copy := maps.Clone(ep)
	scenes := []M{}
	for _, s := range rows(ep, "scenes") {
		scene := maps.Clone(s)
		blocks := []M{}
		for _, v := range rows(s, "blocks") {
			b := maps.Clone(v)
			delete(b, "from")
			blocks = append(blocks, b)
		}
		scene["blocks"] = blocks
		scenes = append(scenes, scene)
	}
	copy["scenes"] = scenes
	return digest(copy)
}

func bindInputs(req, body, card M, o episodeOptions) {
	spec := object(card, "spec")
	pins := M{}
	requiredInputs := rows(card, "requires")
	for _, p := range requiredInputs {
		pins[str(p, "target")] = p["version"]
	}
	plan := str(spec, "plan")
	planning := M{"config": spec["config"], "inputs": pins}
	if spec["noPlan"] == true {
		planning["noPlan"] = true
	} else {
		planning["plan"], planning["version"] = plan, pins[plan]
		delete(pins, plan)
	}
	if spec["noPrevious"] == true {
		planning["noPrevious"] = true
	}
	if has(card, "wholeInputs") {
		planning["wholeInputs"] = card["wholeInputs"]
	}
	if spec["previousBasis"] != nil {
		planning["previous"] = spec["previousBasis"]
	}
	if has(req, "sourceKeys") {
		planning["sourceIds"] = card["sourceIds"]
	}
	for _, key := range []string{"noteLines", "noteSections"} {
		if len(obj(spec[key])) > 0 {
			planning[key] = spec[key]
		}
	}
	if len(texts(spec["notes"])) > 0 {
		planning["notes"] = spec["notes"]
	}
	if card["numbered"] != true && spec["lines"] != nil {
		planning["lines"] = spec["lines"]
	}
	if o.target > 0 {
		planning["targetMs"] = o.target
	}
	if o.trial > 0 {
		trial := M{"trialMs": o.trial, "episodeHash": trialFingerprint(object(body, "episode"))}
		if o.scope != "" {
			trial["scope"] = o.scope
		}
		planning["trial"] = trial
	}
	if o.scenes != nil {
		planning["budget"] = M{"sceneMs": o.scenes, "episodeHash": trialFingerprint(object(body, "episode"))}
	}
	if len(o.citations) > 0 {
		planning["scopes"] = scopes(object(body, "episode"), texts(spec["notes"]), o.citations)
	}
	body["planning"] = planning
	object(one(req, "edits"), "set")["text"] = encode(body)
	req["requires"] = append(requiredInputs, optionalRows(card, "formalPins")...)
}

func verifyRow(row M, path string, version int) {
	_, ok := row["protected"].(bool)
	check(row["id"] == path && num(row["version"]) == version && ok && row["warning"] == nil, path+" 写入目标、版本或保护状态异常 "+str(row, "warning"))
}

func (m manager) commitDraft(req, card, ctx M, refs []M, o episodeOptions) (M, M) {
	edit := one(req, "edits")
	path := required(edit, "target")
	before, after := M{}, maps.Clone(object(edit, "set"))
	if len(refs) > 0 {
		before["refs"], after["refs"] = nil, refs
	}
	if o.revise > 0 {
		old := m.note(path, ctx["at"])
		root := object(old, "object")
		check(num(root["version"]) == o.revise && old["hash"] == card["baseHash"], "草稿已变化，请重新 read 后核对")
		edit["base"], edit["baseHash"] = o.revise, old["hash"]
		before, after = maps.Clone(object(root, "fields")), maps.Clone(object(edit, "set"))
		oldRefs := append([]M{}, optionalRows(root, "refs")...)
		if eq(oldRefs, refs) {
			delete(edit, "refs")
		} else {
			var prior M
			if basis := obj(decode(str(before, "text"))["basis"]); basis != nil {
				prior = object(object(m.book(basis, nil), "data"), "object")
			}
			check(eq(oldRefs, references(prior)), "已有其他关联，请按原稿显式修订")
			before["refs"], after["refs"] = nil, nil
			if len(oldRefs) > 0 {
				before["refs"] = oldRefs
			}
			if len(refs) > 0 {
				after["refs"] = refs
			}
			if !has(edit, "refs") {
				edit["refs"] = []M{}
			}
		}
	} else {
		check(object(ctx, "current")["missing"] == true, "草稿已有其他修订，请先 read")
	}
	preview := m.data("preview", req)
	check(preview["preview"] == true && num(preview["changes"]) == 1, "预览包含意外变更")
	row := one(object(preview, "plan"), "written")
	verifyRow(row, path, o.revise+1)
	check(eq(row["before"], before) && eq(row["after"], after), "预览内容或引用不符，未提交")
	summary := object(preview, "summary")
	check(summary["status"] == "notesOnly" && num(summary["objectCount"]) == 1, "预览包含其他写入，未提交")
	result := m.reply("submit", req)
	summary["requestId"] = o.id
	check(eq(object(result, "data")["summary"], summary), "提交回执与预览不符")
	return result, row
}

func (m manager) save(o episodeOptions) (string, M) {
	card, ep := mustFile(o.positional[0]), mustFile(o.positional[1])
	spec := object(card, "spec")
	n := num(spec["number"])
	path := draftPath(n)
	check(o.review <= n, "--review-from 需要在本集或之前的正集号")
	check(num(spec["revise"]) == o.revise, "修订时 context 与 save 须明确指定相同的 --revise 原版本号")
	check(!o.clear || o.revise > 0 && o.target == 0, "--clear-target 只用于撤销原目标的修订，不能同时指定 --target-ms")
	version := o.revise + 1
	var old M
	if o.revise > 0 {
		prior := m.data("read", M{"target": path, "version": o.revise})
		check(prior["hash"] == card["baseHash"], "草稿已变化，请重新 read 后核对")
		old = decode(noteText(prior))
		if v := obj(old["planning"])["targetMs"]; !o.clear && o.target == 0 && v != nil {
			o.target = num(v)
			check(o.target > 0 && o.target <= maxMillis, "原目标无效，请明确 --target-ms 或 --clear-target")
		}
	}
	var book bookInput
	opts := draftOptions{number: n, id: o.id, timing: o.timing, format: scriptFormat}
	book.selection = extract(nil, opts)
	for _, v := range episodeNodes(ep, n) {
		if len(optionalStrings(v.item, "from")) > 0 {
			book = m.source(spec, nil)
			opts.chapters, opts.paragraphs = str(spec, "chapters"), str(spec, "paragraphs")
			break
		}
	}
	req, report := packageDraft(book.selection, ep, opts)
	refs := references(book.root)
	edit := one(req, "edits")
	body := decode(str(object(edit, "set"), "text"))
	nodes := episodeNodes(ep, n)
	keys := make([]string, len(nodes))
	for i, node := range nodes {
		keys[i] = required(node.item, "key")
	}
	in := m.inputs(book, spec, keys)
	ctx, checked := in.ctx, in.card
	check(checked["guard"] == card["guard"] && checked["numbered"] == card["numbered"], "创作依据或选区变化，请重新加载本集上下文并核对差异")
	replay := num(object(ctx, "current")["version"]) == version
	if o.revise > 0 {
		if generated := obj(report["generatedKeys"]); len(generated) > 0 {
			supplied := map[string]bool{}
			for _, k := range keys {
				supplied[k] = true
			}
			for _, v := range generated {
				delete(supplied, v.(string))
			}
			for _, node := range episodeNodes(object(old, "episode"), n) {
				check(supplied[str(node.item, "key")], "修订请用 read --keys 保留原短名。新增可省略 key，若同时删除或替换请明确所有短名")
			}
		}
		override := map[string]bool{}
		for _, v := range o.citations {
			override[v[1]] = true
		}
		for path, list := range obj(obj(old["planning"])["scopes"]) {
			if !override[path] && slices.Contains(texts(spec["notes"]), path) {
				for _, k := range texts(list) {
					o.citations = append(o.citations, [2]string{k, path})
				}
			}
		}
	}
	bindInputs(req, body, checked, o)
	var reply, preview M
	if replay {
		reply = object(m.data("receipt", M{"requestId": o.id}), "record")
	} else {
		reply, preview = m.commitDraft(req, card, ctx, refs, o)
	}
	commit := reply["commit"]
	saved := one(object(reply, "data"), "written")
	verifyRow(saved, path, version)
	check(replay || saved["protected"] == preview["protected"], "保护状态变化")
	data := m.note(path, commit)
	root := object(data, "object")
	if replay {
		planning := object(body, "planning")
		if spec["noPlan"] != true {
			planning["version"] = object(m.note(str(spec, "plan"), commit), "object")["version"]
		}
		pins := object(planning, "inputs")
		for source := range pins {
			pins[source] = object(m.note(source, commit), "object")["version"]
		}
	}
	fields := object(root, "fields")
	parsed := decode(required(fields, "text"))
	check(num(root["version"]) == version && root["commit"] == commit && root["root"] == path && (root["protected"] == true) == (saved["protected"] == true) && len(fields) == 1 && eq(parsed, body) && eq(append([]M{}, optionalRows(root, "refs")...), refs), fmt.Sprintf("%s @%v 回读与本次请求不符", path, commit))
	now := m.inputs(book, spec, nil)
	live := object(now.ctx, "current")
	if book.ids != nil {
		ids, _ := m.locateSources(book.basis, book.keys)
		check(eq(ids, book.ids), "取材对象有变化，请核对现行稿")
	}
	current := m.note(path, nil)
	check(eq(now.card, checked) && num(live["version"]) == version && live["commit"] == commit && live["invalidBasis"] != true && live["invalidSources"] != true && live["missingBasisOrEpisode"] != true && live["creativeBasis"] != nil && obj(live["draftReview"])["needsReview"] != true && current["hash"] == data["hash"] && eq(current["object"], root), path+" 或依据已变化，请核对现行稿")
	check(eq(parsed["episode"], ep), "单集回读不符")
	label := "保存已核对"
	if replay {
		label = "已核回执"
	}
	header := fmt.Sprintf("%s %d v%d@%v", label, n, version, commit)
	if saved["protected"] == true {
		header += " 受保护"
	}
	if book.ids != nil {
		header += fmt.Sprintf(" 已引%d/%d段", report["linkedParagraphs"], report["sourceParagraphs"])
	}
	if spec["noPlan"] != true {
		header += fmt.Sprintf(" 规划 v%v", object(parsed, "planning")["version"])
	}
	header += fmt.Sprintf(" 采用记忆%d 直引%d", len(texts(spec["notes"])), report["sourceLinks"])
	proof := M{"project": ctx["project"], "number": n, "commit": commit, "hash": data["hash"], "marks": card["marks"], "summary": object(reply, "data")["summary"]}
	if generated := obj(report["generatedKeys"]); len(generated) > 0 {
		proof["generatedKeys"] = generated
		header += fmt.Sprintf(" 已分配%d个短名", len(generated))
		o.keys = true
	}
	if o.target > 0 || o.trial > 0 || o.scenes != nil || o.short || o.review > 0 {
		stats := one(report, "episodeStats")
		proof["timing"] = stats
		header += " " + timingSummary(stats)
	}
	if o.review > 0 {
		window := m.window(o.review, n, commit)
		proof["paceWindow"] = window
		header += "\n" + windowSummary(window)
	}
	return strings.Join([]string{header, render(object(parsed, "episode"), o.keys, false)}, "\n"), proof
}
