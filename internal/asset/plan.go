package asset

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"story.studio/headless/third_party/docdb"
	"strings"
	"unicode/utf8"
)

//go:embed schemas.json
var schemaJSON []byte
var publicID = regexp.MustCompile("^[a-f0-9]{24}$")
var allowed = map[string][]string{"setting": {"location"}, "voice": {"character"}, "visible": {"character", "prop"}, "screen": {"character", "location", "prop"}}

func roleError(links []M, cards index, where string) string {
	if len(linksByID(links)) != len(links) {
		return where + " 的 setting 或其他用途有重复选用"
	}
	for _, r := range links {
		e := linkID(r)
		kinds := allowed[e.kind]
		if len(kinds) == 0 {
			return where + " 的用途无法识别"
		}
		if cards[e.id] == nil {
			return fmt.Sprintf("%s 的 %s 资产不存在，请用 asset find 核对短名 %s", where, e.kind, short(e.id))
		}
		if !slices.Contains(kinds, str(data(cards[e.id]), "kind")) {
			return fmt.Sprintf("%s 的 %s 资产类型不匹配，%s 应为 %s", where, e.kind, short(e.id), strings.Join(kinds, "、"))
		}
	}
	return ""
}
func fields(m M, allowed, required, where string) {
	need(m != nil, where+" 需要 JSON 对象")
	missing, unknown := set{}, set{}
	for _, k := range strings.Fields(required) {
		if !has(m, k) {
			missing[k] = true
		}
	}
	valid := members(strings.Fields(allowed)...)
	for k := range m {
		if !valid[k] {
			unknown[k] = true
		}
	}
	need(len(missing) == 0, where+" 缺少字段 "+strings.Join(keys(missing), "、"))
	need(len(unknown) == 0, where+" 有未知字段 "+strings.Join(keys(unknown), "、"))
}
func checkText(x any, name string) { need(strings.TrimSpace(txt(x)) != "", name+" 需要非空文字") }
func list(m M, k, msg string) []any {
	if !has(m, k) {
		return []any{}
	}
	a, ok := m[k].([]any)
	need(ok, msg)
	return a
}
func readBatch(path string) M {
	path = strings.TrimPrefix(path, "@")
	trim := strings.TrimSpace(path)
	if strings.HasPrefix(trim, "{") || strings.HasPrefix(trim, "[") {
		fail("INVALID_REQUEST", "/file", "asset plan 不接受内联 JSON，请保存为文件后用 asset plan @batch.json")
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		fail("NOT_FOUND", "/file", "找不到登记批次文件，请核对 asset plan @batch.json 的路径")
	}
	need(err == nil && utf8.Valid(b), "无法读取登记批次，请检查文件路径、权限和 UTF-8 编码")
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	var x any
	if err = docdb.Decode(b, &x); err != nil {
		need(!errors.Is(err, docdb.ErrDuplicateKey), "JSON 重复键")
		var raw json.RawMessage
		var se *json.SyntaxError
		if errors.As(json.Unmarshal(b, &raw), &se) {
			prefix := b[:max(0, se.Offset-1)]
			fail("INVALID_REQUEST", "/file", fmt.Sprintf("批次 JSON 格式错误，第 %d 行第 %d 列", 1+bytes.Count(prefix, []byte{'\n'}), 1+utf8.RuneCount(prefix[bytes.LastIndexByte(prefix, '\n')+1:])))
		}
		fail("INVALID_REQUEST", "/file", "批次 JSON 格式错误")
	}
	return obj(x)
}
func elementData(row M, k string) M {
	name := short(k)
	d := pick(row, "kind", "name", "profile", "visual", "voice", "base", "origin")
	need(slices.Contains(kinds, str(d, "kind")), name+" 的 kind 应为 character、prop、location")
	checkText(d["name"], name+" 的 name")
	if d["kind"] == "character" {
		need(has(d, "profile") || has(d, "visual") || has(d, "voice"), name+" 至少填写一种已知设定 profile、visual 或 voice")
	} else {
		need(!has(d, "voice"), name+" 只有角色可以填写 voice")
		need(has(d, "visual"), name+" 缺少字段 visual")
	}
	for _, f := range []string{"profile", "visual", "voice"} {
		if has(d, f) {
			checkText(d[f], name+" 的 "+f)
		}
	}
	msg := name + " 的 aliases 应为不重复的非空文字数组"
	aliases := list(row, "aliases", msg)
	seen := set{}
	for _, v := range aliases {
		s := txt(v)
		need(strings.TrimSpace(s) != "" && !seen[s], msg)
		seen[s] = true
	}
	d["aliases"] = aliases
	need(!has(d, "origin") || d["origin"] == "original" || d["origin"] == "commission", name+" 的 origin 只接受 original 或 commission")
	msg = name + " 的 evidence 需要明确来源。填写已核实的对象 ID 数组，镜头用 asset shot 的 shotId，改卡可先用 asset read " + name + " --for-plan。原创或委托指定可注明 origin"
	need(len(list(row, "evidence", msg)) > 0 || has(d, "origin"), msg)
	d["references"] = list(row, "references", "references 必须是列表")
	return d
}

type proposal struct {
	*library
	edits    []M
	staged   index
	modified set
}

func (p *proposal) bind(r M) {
	id := str(r, "target")
	if c := p.cards[id]; c != nil && !p.modified[id] {
		r["version"] = c["version"]
	}
}

// A data-only edit must preserve unrelated links and their exact pins.
func (p *proposal) put(k string, d M, links []M, old M, hash any, where string) {
	remaining := linksByID(links)
	need(len(remaining) == len(links), "重复引用 "+k)
	edit := M{"target": k, "base": 0, "set": M{"data": d}}
	if old != nil {
		managed := members("component", "variant_of", "evidence")
		field, src := "baseHash", "asset read 的顶层 hash"
		switch {
		case k == styleID:
			managed = set{}
			field, src = "styleBaseHash", "asset overview 的 data.styleInfo.hash"
		case strings.HasPrefix(k, "assets/"+usageType+"/"):
			managed = members(roles...)
			managed["of_shot"] = true
			src = "asset shot 的 data.hash"
		}
		saved := rows(old["refs"])
		all := []M{}
		for _, r := range saved {
			e := linkID(r)
			if !managed[e.kind] {
				need(str(r, "hash") != "" && num(r["version"]) > 0, "请核对无法保留的引用 "+e.id)
				all = append(all, pick(r, "kind", "target", "version", "hash"))
			} else if v := remaining[e]; v != nil {
				all = append(all, v)
				delete(remaining, e)
			}
		}
		for _, r := range links {
			if remaining[linkID(r)] != nil {
				all = append(all, r)
			}
		}
		links = all
		if reflect.DeepEqual(data(old), d) && sameLinks(links, saved) {
			return
		}
		need(hash == old["hash"], fmt.Sprintf("%s已有数据不同，先核对后明确提供 %s %s，取自 %s", where, field, k, src))
		edit["baseHash"], edit["base"] = hash, old["version"]
	} else {
		need(hash == nil, where+"更新目标不存在 "+k)
	}
	edit["refs"] = links
	p.edits = append(p.edits, edit)
	p.modified[k] = true
}
func (p *proposal) types(elements, style bool) {
	types := keyed(p.pages("types", "items", M{}), "type")
	var schemas M
	need(docdb.Decode(schemaJSON, &schemas) == nil, "内置类型无效")
	for _, k := range []string{element, usageType, styleType} {
		if k == styleType && !style || k != styleType && !elements {
			continue
		}
		if o := types[k]; o != nil {
			need(reflect.DeepEqual(wire(data(o)), schemas[k]), "项目存在不同的同名类型 "+k)
		} else {
			p.edits = append(p.edits, M{"target": "types/" + k + ".json", "base": 0, "set": M{"data": schemas[k]}})
		}
	}
}
func (p *proposal) cardsPlan(elements []any) set {
	ids := slices.Clone(p.cardIDs)
	positions := map[string]int{}
	retyped := set{}
	for i, v := range elements {
		row := obj(v)
		fields(row, "key kind name profile visual voice aliases base references reason evidence origin baseHash", "key kind name", fmt.Sprintf("第 %d 张元素卡", i+1))
		k := asset(row["key"])
		_, exists := positions[k]
		need(!exists, "重复元素 "+k+"。同一张卡只交一次，在各镜复用。不同资产请分别指定唯一 key")
		positions[k] = i
		d := elementData(row, k)
		if p.cards[k] == nil {
			ids = append(ids, k)
		} else if data(p.cards[k])["kind"] != d["kind"] {
			retyped[k] = true
		}
		p.staged[k] = M{"data": d, "refs": declared(d)}
	}
	evidence := index{}
	for _, k := range newGraph(p.staged, ids).order {
		i, ok := positions[k]
		if !ok {
			continue
		}
		row := obj(elements[i])
		c, old := p.staged[k], p.cards[k]
		reason, isString := row["reason"].(string)
		need(!has(row, "reason") || isString, "派生理由须为文字")
		base := parent(c)
		need(base == "" || parent(old) == base || strings.TrimSpace(reason) != "", "新增或更换派生来源需要理由 reason，写明沿用关系 "+k)
		need(base != "" || reason == "", "基础资产无需派生理由 "+k)
		links := rows(c["refs"])
		for _, r := range links {
			p.bind(r)
		}
		for j, id := range stringsOf(row["evidence"]) {
			need(publicID.MatchString(id), short(k)+" 的 evidence 需用 catalog 返回的对象 ID")
			if evidence[id] == nil {
				res := p.read("catalog", M{"target": id, "at": p.at})
				if obj(res["error"])["code"] == "NOT_FOUND" {
					fail("INVALID_REFERENCE", fmt.Sprintf("/elements/%d/evidence/%d", i, j), short(k)+" 的 evidence 来源不存在，请用 catalog 核对对象 ID")
				}
				need(res["ok"] == true, fmt.Sprint(res["error"]))
				evidence[id] = first(data(res)["items"])
			}
			src := evidence[id]
			need(slices.Contains([]string{"shot", "scene", "block", "paragraph", "episode", "chapter", "storyboard", "screenplay", "novel"}, str(src, "kind")), "不支持该类公开来源 "+id)
			links = append(links, M{"kind": "evidence", "target": id, "version": src["version"]})
		}
		p.put(k, data(c), links, old, row["baseHash"], "")
		if p.modified[k] && strings.TrimSpace(reason) != "" {
			rev := max(num(old["version"]), 0) + 1
			text := "# " + str(data(c), "name") + " · 派生依据\n\n" + strings.TrimSpace(reason) + "\n"
			p.edits = append(p.edits, M{"target": fmt.Sprintf("workspace/assets/derivations/%s-v%d.md", short(k), rev), "base": 0, "set": M{"text": text}, "refs": []M{{"kind": "about", "target": k}}})
		}
	}
	return retyped
}
func (p *proposal) assign(batch M, prefix string, existing index) {
	b := str(batch, "board")
	need(b != "", "填写 shots 时须提供 board，请用 asset boards 取得分镜 ID")
	shots := p.shots(b, "key", "version")
	ep := p.boards[b]["episode"]
	targets := obj(batch["shots"])
	need(len(targets) > 0, fmt.Sprintf("第 %v 集的 shots 应至少包含一个镜头短名及其 setting。只改卡时省略 board 和 shots", ep))
	byKey := keyed(shots, "key")
	for _, k := range slices.Sorted(maps.Keys(targets)) {
		need(byKey[k] != nil, fmt.Sprintf("第 %v 集的分镜 %s 无镜头 %s，请用 asset shot 核对短名", ep, b, k))
	}
	for i, s := range shots {
		k := str(s, "key")
		if !has(targets, k) {
			continue
		}
		row := obj(targets[k])
		where := fmt.Sprintf("第 %v 集第 %d 镜 %s", ep, i+1, k)
		fields(row, "setting visible screen voice detail baseHash", "", where)
		need(has(row, "setting"), where+" 的 setting 须明确填写地点数组。确认无空间时填 []，未定时先不登记该镜")
		links := []M{}
		for _, role := range roles {
			for j, v := range list(row, role, where+" 的 "+role+" 应为资产短名数组") {
				valid := slug.MatchString(txt(v))
				if role == "voice" && (!valid || p.staged[asset(v)] == nil) {
					label := txt(v)
					if !valid {
						label = "（请填资产短名）"
					}
					pointer := strings.NewReplacer("~", "~0", "/", "~1").Replace(k)
					fail("INVALID_REFERENCE", fmt.Sprintf("%s/shots/%s/voice/%d", prefix, pointer, j), where+" 的 voice 找不到发声卡 "+label+"。先用 asset find 核对角色短名。无卡可在同批 elements 新建 character，填 key、name、已知设定和来源，镜头 voice 引用其 key。只闻其声无需登记 visible。")
				}
				need(valid, where+" 的 "+role+" 需要有效的资产短名")
				r := M{"kind": role, "target": asset(v)}
				p.bind(r)
				links = append(links, r)
			}
		}
		msg := roleError(links, p.staged, where)
		need(msg == "", msg)
		links = append([]M{{"kind": "of_shot", "target": s["id"], "version": s["version"]}}, links...)
		d := M{"boardId": b}
		if has(row, "detail") {
			need(strings.TrimSpace(str(row, "detail")) != "", where+" 的 detail 需有文字，没有说明时请省略该字段")
			d["detail"] = row["detail"]
		}
		id := usage(str(s, "id"))
		p.put(id, d, links, existing[id], row["baseHash"], where+" 的绑定无法更新，")
	}
}
func (l *library) plan(path string) M {
	defer func() {
		if v := recover(); v != nil {
			if p, ok := v.(problem); ok && p.code == "" {
				fail("INVALID_REQUEST", "/file", p.msg)
			}
			panic(v)
		}
	}()
	spec := readBatch(path)
	fields(spec, "project at requestId board style styleBaseHash elements shots assignments", "project at requestId", "计划")
	batches := []M{}
	if has(spec, "assignments") {
		need(!has(spec, "shots") && !has(spec, "board"), "assignments 与顶层 board、shots 二选一")
		msg := "assignments 应为非空数组，每组填写 board 与 shots"
		a := list(spec, "assignments", msg)
		need(len(a) > 0, msg)
		seen := set{}
		for i, v := range a {
			g := obj(v)
			fields(g, "board shots", "board shots", fmt.Sprintf("第 %d 组登记", i+1))
			b := str(g, "board")
			need(b != "", fmt.Sprintf("第 %d 组需填写 board 对象 ID", i+1))
			need(!seen[b], "重复分镜，请合并同稿的 shots "+b)
			seen[b] = true
			batches = append(batches, g)
		}
	} else if has(spec, "shots") {
		batches = append(batches, spec)
	}
	need(!has(spec, "styleBaseHash") || has(spec, "style"), "styleBaseHash 需要同时填写 style")
	at := num(spec["at"])
	need(spec["project"] == l.head["project"] && at >= 0 && at <= l.at, "项目或读取位置变化，请重读再判断")
	if at != l.at {
		a := rows(l.call("changes", M{"workspace": "creative", "after": at, "through": l.at, "limit": 1})["items"])
		if len(a) > 0 {
			fail("", "", "项目或读取位置变化，请核对已变更的创作对象 "+str(a[0], "id"))
		}
	}
	need(!pending(l.head), "先核对未同步文件")
	need(strings.TrimSpace(str(spec, "requestId")) != "", "缺 requestId")
	elements := list(spec, "elements", "elements 应为数组")
	style := has(spec, "style")
	need(len(elements)+len(batches) > 0 || style, "没有选定美术风格、资产或镜头")
	p := proposal{l, []M{}, maps.Clone(l.cards), set{}}
	p.types(len(elements)+len(batches) > 0, style)
	if style {
		checkText(spec["style"], "总体美术风格")
		p.put(styleID, M{"description": spec["style"]}, []M{}, l.style(), spec["styleBaseHash"], "")
	}
	retyped := p.cardsPlan(elements)
	if len(batches)+len(retyped) > 0 {
		existing := keyed(l.catalog(M{"type": usageType}), "id")
		for i, batch := range batches {
			prefix := ""
			if has(spec, "assignments") {
				prefix = fmt.Sprintf("/assignments/%d", i)
			}
			p.assign(batch, prefix, existing)
		}
		if len(retyped) > 0 {
			for k, o := range existing {
				if p.modified[k] {
					continue
				}
				links := refs(o, roles...)
				for _, r := range links {
					if retyped[str(r, "target")] {
						msg := roleError(links, p.staged, k)
						need(msg == "", msg)
						break
					}
				}
			}
		}
	}
	need(num(l.call("brief", M{"limit": 1})["through"]) == l.at, "生成计划期间项目有变化")
	return M{"mode": "edit", "requestId": spec["requestId"], "edits": p.edits}
}
func (l *library) template(op string, a M) M {
	need(!pending(l.head), "先核对未同步文件")
	spec := M{"project": l.head["project"], "at": l.at, "requestId": ""}
	if op == "read" {
		c := l.card(str(a, "name"), 0)
		need(!l.dependencies().review[str(c, "id")], "卡片或其依赖的引用已有变化。请用 asset show 核对原来源和现行版本，再明确填写修订计划")
		ev := []string{}
		for _, r := range refs(c, "evidence") {
			ev = append(ev, str(r, "target"))
		}
		spec["elements"] = []M{merge(data(c), M{"evidence": ev, "baseHash": c["hash"]})}
		return spec
	}
	s := l.shot(a)
	need(len(rows(s["sourceChanges"])) == 0, "镜头依据已有变化。请核对原场次、内容块和现行版本，再明确填写修订计划")
	row := M{}
	if s["linked"] == true {
		msg := "镜头或用料已有变化。请用 asset shot 核对 impacts 和版本。若仅引用过期，无需重登。决定换版时明确填写修订计划"
		need(len(rows(s["changes"])) == 0, msg)
		row["setting"], row["baseHash"] = []string{}, s["hash"]
		if s["detail"] != "" {
			row["detail"] = s["detail"]
		}
		for _, r := range rows(s["assets"]) {
			need(len(stringsOf(r["impacts"])) == 0, msg)
			role := str(r, "role")
			row[role] = append(stringsOf(row[role]), str(r, "key"))
		}
	}
	spec["board"], spec["shots"] = s["board"], M{str(s, "key"): row}
	return spec
}
