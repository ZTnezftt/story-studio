package skill

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func (m manager) assemble(o episodeOptions) (string, M) {
	first, last := o.first, o.first+o.count-1
	check(o.tail == 0 || o.tail >= first && o.tail <= last, "--tail-from 需指定成稿中的收尾起始集")
	var book M
	var summaries []string
	var observations []episodePace
	history := map[string]M{}
	if o.book != "" {
		supplied := mustFile(o.book)
		basis := object(object(supplied, "data"), "basis")
		book = m.book(basis, supplied)
		history[encode(basis)] = book
	}
	status := m.reply("status", M{})
	data := object(status, "data")
	check(len(values(data["diagnostics"])) == 0, "请核对项目诊断")
	pending := map[string]bool{}
	for _, file := range rows(data, "files") {
		pending[str(file, "path")] = true
	}
	eps, uses := []M{}, []M{}
	outputs, issues, selectedKeys := []string{}, []string{}, []string{}
	pinned := map[string]bool{}
	dependencies := map[string]M{}
	selected := M{}
	base := extract(book, draftOptions{format: scriptFormat})
	for i := range o.count {
		n := first + i
		if o.episodes != nil {
			n = o.episodes[i]
		}
		path := draftPath(n)
		check(!pending[path], path+" 有未同步修改")
		item := m.note(path, status["commit"])
		body := decode(noteText(item))
		plan := obj(body["planning"])
		var source *selection
		if original := obj(body["basis"]); original != nil {
			check(book != nil, fmt.Sprintf("第%d集直接引用了小说段落，汇总请提供原检出文件", n))
			check(original["target"] == base.basis["target"], fmt.Sprintf("第%d集引用了另一部小说", n))
			id := encode(original)
			if history[id] == nil {
				history[id] = m.book(original, nil)
			}
			region := object(body, "selection")
			s := extract(history[id], draftOptions{format: scriptFormat, chapters: str(region, "chapters"), paragraphs: str(region, "paragraphs")})
			source = &s
			ids := obj(plan["sourceIds"])
			check(len(ids) == len(s.keys), fmt.Sprintf("第%d集选区和原始取材对象不符", n))
			if !eq(original, base.basis) {
				live, _ := m.locateSources(original, s.keys)
				check(eq(live, ids), fmt.Sprintf("第%d集的原始依据有变化", n))
			}
			for _, key := range s.keys {
				check(has(ids, key) && (!has(selected, key) || selected[key] == ids[key]), fmt.Sprintf("第%d集取材身份有变化 %s", n, key))
				if !has(selected, key) {
					selectedKeys = append(selectedKeys, key)
					selected[key] = ids[key]
				}
			}
		}
		ep := savedDraft(item, n, source, true)
		t := o.timing
		changes := t.restore(ep, plan["targetMs"], obj(plan["trial"]), obj(plan["budget"]))
		if t.target > 0 || t.trial > 0 || t.scenes != nil || len(changes) > 0 {
			summaries = append(summaries, fmt.Sprintf("第%d集 %s", n, strings.Join(append([]string{timingSummary(t.scriptStats(ep))}, changes...), "，")))
		}
		if o.short || o.tail > 0 {
			observations = append(observations, observeEpisode(n, ep, t, obj(plan["sourceIds"])))
		}
		eps = append(eps, ep)
		outputs = append(outputs, required(ep, "key"))
		uses = append(uses, pin(item))
		pinned[path] = true
		review := obj(item["draftReview"])
		if review == nil || review["needsReview"] == true || review["untracked"] == true {
			change := texts(review["changed"])
			if len(change) == 0 {
				change = []string{"未登记规划依据"}
			}
			issues = append(issues, fmt.Sprintf("第%d集 %s", n, strings.Join(change, "、")))
			continue
		}
		if prev := obj(plan["previous"]); prev != nil {
			_, earlier := m.previous(n, prev, nil)
			for _, v := range earlier {
				dependencies[str(v, "target")] = v
			}
		}
		// Drafts in the output already carry their pins. Do not re-read all
		// preceding drafts as dependencies again during a long assembly.
		inputs := slices.Sorted(maps.Keys(obj(plan["inputs"])))
		if plan["noPlan"] != true {
			inputs = append([]string{required(plan, "plan")}, inputs...)
		}
		for _, key := range inputs {
			if !pinned[key] && dependencies[key] == nil {
				dependencies[key] = pin(m.note(key, status["commit"]))
			}
		}
	}
	check(book == nil || len(selectedKeys) > 0, "没有直接引用小说的段落，请省略检出文件和提交时的 basisFile")
	for _, id := range slices.Sorted(maps.Keys(dependencies)) {
		if !pinned[id] {
			uses = append(uses, dependencies[id])
		}
	}
	order := fmt.Sprintf("按集号汇总第 %d 至 %d 集", first, last)
	if o.episodes != nil {
		order = "按指定顺序汇总草稿 " + numbers(o.episodes)
	}
	record := M{"path": o.record, "text": fmt.Sprintf("《%s》%s，创作依据见对应草稿版本。", o.title, order), "outputs": outputs, "uses": uses}
	bundle, report := packageDraft(base, M{"title": o.title, "episodes": eps, "records": []M{record}}, draftOptions{timing: o.timing})
	check(len(issues) == 0, "汇总前请核对依据，按版本 --revise 修订或确认沿用原文："+strings.Join(issues, "；"))
	var outside []string
	if book != nil {
		bundle["sourceKeys"] = selectedKeys
		ids, more := m.locateSources(base.basis, selectedKeys)
		outside = more
		check(eq(ids, selected), "汇总检出与各集取材对象不符")
	}
	req := maps.Clone(bundle)
	req["mode"] = "create"
	if book != nil {
		req["basis"] = base.basis
	}
	preview := m.reply("preview", req)
	check(preview["commit"] == status["commit"], "汇总期间项目已变动，请复核")
	result := fmt.Sprintf("%d集 总块数%v 直接引用小说%v处 预览通过，尚未提交", o.count, report["blocks"], report["sourceLinks"])
	if book != nil {
		result += "，提交带原 basisFile"
	} else {
		result += "，提交省略 basisFile"
	}
	if o.episodes != nil {
		result += "。" + order
	} else if first != 1 {
		result += fmt.Sprintf("。独立汇总第%d至%d集，未复制前稿", first, last)
	}
	if len(outside) > 0 {
		result += "\n原著选区外有变化，保留原依据。示例 " + strings.Join(outside, "、")
	}
	if len(history) > 1 {
		result += fmt.Sprintf("\n已核对 %d 次同一原著检出，各集原依据保留在草稿中", len(history))
	}
	if o.target > 0 {
		result += fmt.Sprintf("\n单集目标 %d 毫秒", o.target)
	}
	for _, w := range optionalRows(report, "paceWindows") {
		w["first"], w["last"] = first, last
		attachEpisodes(w, observations)
		if o.episodes != nil {
			result += "\n成稿位置 " + windowSummary(w)
		} else {
			result += "\n" + windowSummary(w)
		}
	}
	if o.tail > 0 {
		sizes := map[int]int{}
		for i, s := range rows(report, "episodeStats") {
			sizes[first+i] = num(s["spokenChars"])
		}
		tail := paceWindow(sizes, o.tail, last)
		attachEpisodes(tail, observations[o.tail-first:])
		result += "\n收尾 " + windowSummary(tail)
		result += fmt.Sprintf("。占成稿 %d/%d 集（%.1f%%）", last-o.tail+1, o.count, 100*float64(last-o.tail+1)/float64(o.count))
	}
	return strings.Join(append([]string{result}, summaries...), "\n"), bundle
}
