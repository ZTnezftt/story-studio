package skill

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"story.studio/headless/internal/outfile"
	"story.studio/headless/internal/studio"
)

// Keep the protocol digest of previously stored trial readings. The original
// encoder sorts keys and separates JSON members with a single space.
func digest(x any) string {
	text := encode(x)
	var b strings.Builder
	quoted, escape := false, false
	for _, r := range text {
		b.WriteRune(r)
		if escape {
			escape = false
			continue
		}
		if r == '\\' && quoted {
			escape = true
			continue
		}
		if r == '"' {
			quoted = !quoted
		}
		if !quoted && (r == ':' || r == ',') {
			b.WriteByte(' ')
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(b.String())))
}

func encode(x any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(x); err != nil {
		check(false, "无法编码 JSON")
	}
	return strings.TrimSuffix(b.String(), "\n")
}
func decode(text string) M {
	m, err := studio.Parse([]byte(text))
	if err != nil {
		check(false, fmt.Sprintf("请检查 JSON 格式和重复字段 %v", err))
	}
	return m
}
func num(x any) int {
	switch n := x.(type) {
	case int:
		return n
	case json.Number:
		v, err := strconv.Atoi(n.String())
		check(err == nil, "需要整数")
		return v
	case nil:
		return 0
	}
	check(false, "需要整数")
	return 0
}
func obj(x any) M        { m, _ := x.(M); return m }
func eq(a, b any) bool   { return encode(a) == encode(b) }
func values(x any) []any { a, _ := x.([]any); return a }
func texts(x any) []string {
	if x == nil {
		return nil
	}
	return stringsOf(M{"items": x}, "items")
}
func draftPath(n int) string {
	check(n > 0, "需要正集号")
	return fmt.Sprintf("workspace/drafts/剧本/%02d.json", n)
}
func one(m M, k string) M {
	list := rows(m, k)
	check(len(list) == 1, k+" 只接受一项")
	return list[0]
}
func noteText(data M) string { return str(object(object(data, "object"), "fields"), "text") }
func pin(data M) M {
	v := object(data, "object")
	return M{"target": v["id"], "version": v["version"], "hash": data["hash"]}
}
func mustFile(path string) M {
	x, err := readJSON(path)
	if err != nil {
		check(false, fmt.Sprintf("请检查文件、JSON 格式和重复字段 %v", err))
	}
	return x
}

type manager struct{ run requestFunc }

func (m manager) reply(op string, r M) M {
	res, err := m.run(op, r)
	if err != nil {
		check(false, err.Error())
	}
	return wire(res)
}
func (m manager) data(op string, r M) M { return object(m.reply(op, r), "data") }
func (m manager) note(path string, at any) M {
	req := M{"target": path}
	if at != nil {
		req["at"] = at
	}
	res := m.reply("read", req)
	data := object(res, "data")
	v := object(data, "object")
	if at == nil {
		at = res["commit"]
	}
	check(v["kind"] == "note" && v["id"] == path && num(v["commit"]) <= num(at) && nonempty(str(data, "hash")), path+" 回读对象不符")
	return data
}

type episodeOptions struct {
	timing
	episodes                                                                                []int
	command, project, book, output, seen, actor, id, format, targetID, board, title, record string
	number, revise, count, first, tail, review                                              int
	keys, sources, clear                                                                    bool
	positional, reading                                                                     []string
	citations                                                                               [][2]string
	spec                                                                                    M
}

var episodeForms = map[string]string{
	"context":  "[CHECKOUT] NUMBER --out NEW_OUTPUT",
	"save":     "CONTEXT DRAFT --request-id ID",
	"read":     "--number NUMBER | --target EPISODE_ID",
	"assemble": "[CHECKOUT] (--count N | --episodes N,N,...) --title TEXT --record NOTE --out NEW_OUTPUT",
}

var episodeOptionsByCommand = map[string]string{
	"context":  "chapters paragraphs no-plan no-previous previous-episode plan-lines config plan note-lines note-section note-sections note reference drop-note after seen out revise",
	"save":     "revise request-id format out keys with-lock cite clear-target short-drama target-ms review-from trial-ms trial-scope scene-ms",
	"read":     "number target keys sources board short-drama target-ms shot-trial-ms review-from trial-ms trial-scope scene-ms",
	"assemble": "first count episodes title record out short-drama target-ms tail-from",
}

func parseEpisode(args []string) episodeOptions {
	o := episodeOptions{project: args[0], command: args[1]}
	spec := M{"basis": nil, "chapters": nil, "paragraphs": nil, "config": nil, "plan": nil, "lines": nil, "after": 0, "previousEpisode": nil, "revise": nil}
	notes, drops, scoped := []string{}, []string{}, []string{}
	sections := map[string][]string{}
	ranges := M{}
	allowed := strings.Fields(episodeOptionsByCommand[o.command])
	check(len(allowed) > 0, "请指定 context、save、read 或 assemble")
	args = args[2:]
	for len(args) > 0 {
		k := args[0]
		args = args[1:]
		if !strings.HasPrefix(k, "--") {
			o.positional = append(o.positional, k)
			continue
		}
		name := k[2:]
		check(slices.Contains(allowed, name), "无效选项 "+k)
		field := func() string { return take(&args, k) }
		number := func() int { return positive(field(), k) }
		switch name {
		case "no-plan":
			spec["noPlan"] = true
		case "no-previous":
			spec["noPrevious"] = true
		case "episodes":
			check(o.episodes == nil, "--episodes 只传一次")
			seen := map[int]bool{}
			for _, part := range strings.Split(field(), ",") {
				n := positive(part, k)
				check(!seen[n], "--episodes 集号重复")
				seen[n] = true
				o.episodes = append(o.episodes, n)
			}
		case "config", "plan":
			spec[name] = field()
		case "chapters", "paragraphs":
			check(len(args) > 0 && nonempty(args[0]), k+" 范围为空")
			spec[name] = field()
		case "previous-episode":
			spec["previousEpisode"] = field()
		case "plan-lines":
			spec["lines"] = []int{number(), number()}
		case "note":
			path := field()
			if !slices.Contains(notes, path) {
				notes = append(notes, path)
			}
		case "drop-note":
			drops = append(drops, field())
		case "note-lines":
			path := field()
			check(!has(ranges, path) && sections[path] == nil, "同一笔记只能选择整份、一段连续行或标题节中的一种")
			ranges[path] = []int{number(), number()}
			scoped = append(scoped, path)
		case "note-section", "note-sections":
			path, title := field(), field()
			check(strings.HasSuffix(path, ".md"), k+" 仅用于 workspace/ 下的 Markdown 笔记")
			check(!has(ranges, path), "同一笔记不能同时选择行和标题节")
			if sections[path] == nil {
				scoped = append(scoped, path)
			}
			if name == "note-section" {
				sections[path] = append(sections[path], title)
				break
			}
			for part := range strings.SplitSeq(strings.ReplaceAll(title, "，", ","), ",") {
				part = strings.TrimSpace(part)
				check(nonempty(part), "--note-sections 需要用逗号分隔的非空标题，标题含逗号请单用 --note-section")
				sections[path] = append(sections[path], part)
			}
		case "reference":
			path := field()
			if !slices.Contains(o.reading, path) {
				o.reading = append(o.reading, path)
			}
		case "after":
			v, err := strconv.Atoi(field())
			check(err == nil && v >= 0, "--after 需要非负整数")
			spec["after"] = v
		case "seen":
			o.seen = field()
		case "out":
			o.output = field()
		case "revise":
			o.revise = number()
			spec["revise"] = o.revise
		case "number":
			o.number = number()
		case "trial-scope":
			o.scope = field()
			check(o.scope == "speech" || o.scope == "performance", "--trial-scope 需要 speech 或 performance")
		case "scene-ms":
			key := field()
			if o.scenes == nil {
				o.scenes = M{}
			}
			check(nonempty(key) && !has(o.scenes, key), "--scene-ms 需要不重复的场次短名")
			o.scenes[key] = number()
		case "trial-ms":
			o.trial = number()
		case "request-id":
			o.id = field()
		case "format":
			o.format = field()
			check(o.format == "agent" || o.format == "json", "--format 需要 json 或 agent")
		case "keys":
			o.keys = true
		case "sources":
			o.sources = true
		case "clear-target":
			o.clear = true
		case "with-lock":
			o.actor = field()
		case "cite":
			o.citations = append(o.citations, [2]string{field(), field()})
		case "target":
			o.targetID = field()
		case "board":
			o.board = field()
		case "review-from":
			o.review = number()
		case "first":
			o.first = number()
		case "count":
			o.count = number()
		case "tail-from":
			o.tail = number()
		case "record":
			o.record = field()
		case "title":
			o.title = field()
		default:
			check(o.option(k, &args), "无效选项 "+k)
		}
	}
	check(o.scope == "" || o.trial > 0, "--trial-scope 需要 --trial-ms")
	files := o.positional
	switch o.command {
	case "context":
		check(len(files) == 1 || len(files) == 2, "请指定 [检出文件] 集号")
		check(spec["chapters"] == nil || spec["paragraphs"] == nil, "--chapters 和 --paragraphs 互斥")
		check((len(files) == 2) == (spec["chapters"] != nil || spec["paragraphs"] != nil), "补读原文请同时提供检出文件和章节或段落范围，否则只传集号")
		if len(files) == 2 {
			o.book = files[0]
		}
		o.number = positive(files[len(files)-1], "集号")
		check(spec["noPlan"] != true || spec["plan"] == nil && spec["lines"] == nil, "--no-plan 与 --plan、--plan-lines 互斥")
		check(spec["noPrevious"] != true || spec["previousEpisode"] == nil && o.seen == "", "--no-previous 与 --previous-episode、--seen 互斥")
		for _, path := range scoped {
			check(!slices.Contains(notes, path), "同一笔记不能同时选择整份和局部")
		}
		if len(sections) > 0 {
			spec["noteSections"] = sections
		}
		spec["number"], spec["notes"], spec["noteLines"], spec["dropNotes"] = o.number, append(notes, scoped...), ranges, drops
		o.spec = spec
	case "read":
		check(len(files) == 0 && (o.targetID != "") != (o.number != 0), "请选 --number 或 --target")
	case "save":
		check(len(files) == 2 && o.id != "", "请提供上下文、单集草稿和 --request-id")
	case "assemble":
		if o.episodes != nil {
			check(o.count == 0 && o.first == 0 && o.tail == 0, "--episodes 与 --count、--first、--tail-from 互斥")
			o.count = len(o.episodes)
		}
		o.first = max(1, o.first)
		check(len(files) <= 1 && o.title != "" && o.record != "" && o.count > 0, "请指定 --title、--count 或 --episodes 与 --record")
		if len(files) > 0 {
			o.book = files[0]
		}
	}
	check(o.command == "save" || o.command == "read" || o.output != "", "请指定 --out")
	return o
}

type agentText string

func episode(args []string) (result any, err error) {
	if len(args) < 2 {
		return nil, flag.ErrHelp
	}
	o := parseEpisode(args)
	if o.command == "save" {
		defer func() {
			if err != nil {
				err = fmt.Errorf("%w\n如提交结果不明，先查 receipt 请求号 %s，核对后再继续。", err, o.id)
			}
		}()
	}
	// Combine validation failures with any release error, so a release
	// failure cannot hide the reason why the draft was rejected.
	defer func() {
		if v := recover(); v != nil {
			e, ok := v.(invalid)
			if !ok {
				panic(v)
			}
			err = errors.Join(e, err)
		}
	}()
	auto := strings.HasSuffix(o.output, string(os.PathSeparator))
	if o.output != "" {
		if auto {
			dir, e := filepath.EvalSymlinks(o.output)
			if e != nil {
				return nil, e
			}
			dir, e = filepath.Abs(dir)
			if e != nil {
				return nil, e
			}
			o.output = filepath.Join(dir, "studio-"+rand.Text()+".json")
		}
		if e := outfile.CheckPath(o.project, o.output, false); e != nil {
			return nil, fmt.Errorf("输出不能放在作品中，文件已存在请另选新文件。%w", e)
		}
	}
	st := studio.Open(o.project)
	defer st.Close()
	token := ""
	if o.actor != "" {
		if os.Getenv("STUDIO_SESSION") != "" {
			return nil, errors.New("--with-lock 不能与已有 STUDIO_SESSION 同用")
		}
		lease, e := call(st, "lock", M{"actor": o.actor, "ttl": 120})
		if e != nil {
			return nil, e
		}
		token = required(object(lease, "data"), "session")
		defer func() {
			if _, e := call(st, "unlock", M{"session": token}); e != nil {
				result = nil
				err = errors.Join(err, errors.New("短锁释放未确认，请先查 lock-status 和本次回执"))
			}
		}()
	}
	m := manager{func(op string, r M) (M, error) {
		if token != "" {
			r = maps.Clone(r)
			r["session"] = token
		}
		return call(st, op, r)
	}}
	var text string
	var value M
	switch o.command {
	case "context":
		text, value = m.context(o)
	case "save":
		text, value = m.save(o)
	case "read":
		text = m.review(o)
	case "assemble":
		text, value = m.assemble(o)
	}
	if o.output != "" {
		if err = writeJSON(o.output, value); err != nil {
			return nil, err
		}
		if auto {
			fmt.Fprintln(os.Stderr, "studio output", encode(o.output))
		}
	}
	if o.format == "json" {
		return value, nil
	}
	return agentText(text), nil
}
