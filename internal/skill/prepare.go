package skill

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const scriptFormat = "screenplay/1"
const boardFormat = "storyboard/2"

type draftOptions struct {
	format, chapters, paragraphs, id string
	number                           int
	excerpt                          bool
	timing
}

func (o *timing) option(key string, args *[]string) bool {
	switch key {
	case "--short-drama":
		o.short = true
	case "--target-ms":
		o.target = positive(take(args, key), key)
	case "--shot-trial-ms":
		name := take(args, key)
		if o.shots == nil {
			o.shots = map[string]int{}
		}
		check(nonempty(name) && o.shots[name] == 0, key+" 需填写不重复的镜头短名")
		o.shots[name] = positive(take(args, key), key)
	default:
		return false
	}
	return true
}
func take(args *[]string, key string) string {
	list := *args
	check(len(list) > 0 && nonempty(list[0]) && !strings.HasPrefix(list[0], "--"), key+" 缺少参数")
	*args = list[1:]
	return list[0]
}

func prepare(args []string) (any, error) {
	var files []string
	var o draftOptions
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch arg {
		case "--chapters":
			o.chapters = take(&args, arg)
		case "--paragraphs":
			o.paragraphs = take(&args, arg)
		case "--format":
			o.format = take(&args, arg)
			check(o.format == scriptFormat || o.format == boardFormat, "--format 需要 screenplay/1 或 storyboard/2")
		case "--request-id":
			o.id = take(&args, arg)
		case "--draft-request":
			o.number = positive(take(&args, arg), arg)
		case "--excerpt":
			o.excerpt = true
		default:
			if !o.option(arg, &args) {
				check(!strings.HasPrefix(arg, "-"), "未知选项 "+arg)
				files = append(files, arg)
			}
		}
	}
	check(o.chapters == "" || o.paragraphs == "", "按章或按全书段序选择一种选区")
	check(o.number > 0 || o.id == "", "--request-id 只用于逐集草稿")
	if o.excerpt {
		check(len(files) == 1 && o.number == 0 && !o.short && o.target == 0 && len(o.shots) == 0, "选区模式只需提供 checkout 和选区信息")
	} else {
		check(len(files) == 2 || len(files) == 3, "请提供 [检出文件] 草稿文件 新输出路径")
	}
	if o.number > 0 {
		check(o.format != boardFormat, "逐集草稿只接受剧本")
		o.format = scriptFormat
		check(nonempty(o.id), "请提供 --request-id")
	}
	var input M
	var err error
	if len(files) != 2 {
		input, err = readJSON(files[0])
		if err != nil {
			return nil, err
		}
	}
	source := extract(input, o)
	if o.excerpt {
		return source.product, nil
	}
	draft, err := readJSON(files[len(files)-2])
	if err != nil {
		return nil, err
	}
	result, report := packageDraft(source, draft, o)
	if err = writeJSON(files[len(files)-1], result); err != nil {
		return nil, err
	}
	return report, nil
}

func prepareError(err error) error {
	detail := M{"code": "INVALID_REQUEST", "message": "准备失败　" + err.Error()}
	var file *os.PathError
	var field invalid
	if errors.As(err, &file) {
		detail["code"] = "PREPARE_IO"
		detail["path"] = file.Path
		if errors.Is(file, os.ErrExist) {
			modified := "（无法读取修改时间）"
			if info, e := os.Lstat(file.Path); e == nil {
				detail["existingMtimeNs"] = info.ModTime().UnixNano()
				modified = "（修改时间 " + info.ModTime().UTC().Format(time.RFC3339) + "）"
			}
			detail["message"] = "准备失败　输出已存在 " + file.Path + modified + "。本次未生成文件，勿提交旧稿，请换新路径重试。"
		}
	} else if errors.As(err, &field) && field.path != "" {
		detail["path"] = field.path
	}
	b, _ := json.Marshal(M{"ok": false, "error": detail})
	return errors.New(string(b))
}

type selection struct {
	product, basis, root M
	format               string
	keys                 []string
	allowed, chapters    map[string]bool
	positions            map[string]int
}

func selectionMask(spec string, count int) []bool {
	if spec == "" {
		return nil
	}
	mark := make([]bool, count)
	for _, piece := range strings.Split(spec, ",") {
		lo, hi, has := strings.Cut(piece, "-")
		if !has {
			hi = lo
		}
		a, e1 := strconv.Atoi(lo)
		b, e2 := strconv.Atoi(hi)
		check(e1 == nil && e2 == nil && a > 0 && a <= b && b <= count, "取材范围越界 "+piece)
		for i := a - 1; i < b; i++ {
			mark[i] = true
		}
	}
	return mark
}

// Build the excerpt and ordered source keys together. A missing reference
// can be diagnosed by position without selecting the entire book again.
func extract(input M, o draftOptions) selection {
	s := selection{format: scriptFormat, allowed: map[string]bool{}, chapters: map[string]bool{}, positions: map[string]int{}}
	if input == nil {
		check(o.format != boardFormat, "分镜必须提供单集检出")
		check(o.chapters == "" && o.paragraphs == "", "不提供检出文件时只接受剧本，不指定章节或段落")
		return s
	}
	data := object(input, "data")
	s.root = object(data, "object")
	s.basis = object(data, "basis")
	check(input["ok"] == true && nonempty(str(s.basis, "snapshot")) && s.root["id"] == required(s.basis, "target"), "请提供原始 checkout 回执")
	p := object(data, "product")
	s.product = maps.Clone(p)
	if p["format"] == scriptFormat {
		s.format = boardFormat
	} else {
		check(p["format"] == "novel/1", "请检出小说或已采用的单集剧本")
	}
	check(o.format == "" || s.format == o.format, o.format+" 的检出输入不匹配")
	if s.format == boardFormat {
		check(o.chapters == "" && o.paragraphs == "" && s.root["kind"] == "episode" && len(rows(p, "episodes")) == 1, "请 checkout 单集 ID")
		return s
	}
	check(s.root["kind"] == "novel", "请 checkout 小说根 ID")
	chapters := rows(p, "chapters")
	chapterMask := selectionMask(o.chapters, len(chapters))
	parts := make([][]M, len(chapters))
	count := 0
	for i, ch := range chapters {
		parts[i] = rows(ch, "paragraphs")
		count += len(parts[i])
	}
	paraMask := selectionMask(o.paragraphs, count)
	clipped := []M{}
	n := 0
	for i, ch := range chapters {
		list := []M{}
		for _, p := range parts[i] {
			key := required(p, "key")
			n++
			s.positions[key] = n
			if chapterMask != nil && !chapterMask[i] || paraMask != nil && !paraMask[n-1] {
				continue
			}
			list = append(list, p)
			s.keys = append(s.keys, key)
			s.allowed[key] = true
		}
		if chapterMask != nil && !chapterMask[i] || paraMask != nil && len(list) == 0 {
			continue
		}
		c := maps.Clone(ch)
		c["paragraphs"] = list
		clipped = append(clipped, c)
		s.chapters[required(ch, "key")] = true
	}
	s.product["chapters"] = clipped
	return s
}

func packageDraft(src selection, draft M, o draftOptions) (M, M) {
	if o.number > 0 {
		title := str(src.product, "title")
		if title == "" {
			title = str(draft, "title")
		}
		if title == "" {
			title = fmt.Sprintf("第%d集", o.number)
		}
		draft = M{"title": title, "episodes": []M{draft}}
	}
	if src.format == boardFormat && has(draft, "scene") {
		check(!has(draft, "scenes"), "scene 与 scenes 只选一种")
		scene := M{}
		for _, k := range []string{"key", "scene", "shots", "scriptScenes"} {
			if has(draft, k) {
				scene[k] = draft[k]
				delete(draft, k)
			}
		}
		draft["scenes"] = []M{scene}
	}
	body, extra := "episodes", "title synopsis"
	if src.format == boardFormat {
		body, extra = "scenes", ""
	}
	only(draft, "format extra records "+body+" "+extra, "本次只接受 "+src.format)
	check(!has(draft, "format") || draft["format"] == src.format, "本次只接受 "+src.format)
	check(has(draft, body) && len(rows(draft, body)) > 0, "请交付 "+src.format+" 的 "+body)
	draft["format"] = src.format
	notes := optionalRows(draft, "records")
	delete(draft, "records")
	result := M{"product": draft}
	if len(notes) > 0 {
		result["records"] = notes
	}
	references, whole := false, false
	for _, note := range notes {
		required(note, "path")
		required(note, "text")
		if src.format == scriptFormat {
			for _, key := range optionalStrings(note, "sources") {
				check(src.allowed[key] || src.chapters[key], "笔记引用了选区外的章节或段落")
				references = true
				whole = whole || !src.allowed[key]
			}
		}
	}
	if src.format == boardFormat {
		report := prepareBoard(rows(src.product, "episodes")[0], draft, o.timing)
		result["sourceBasis"] = src.basis
		report["recordCount"] = len(notes)
		return result, report
	}
	links, report := prepareScript(src, draft, o)
	report["recordCount"] = len(notes)
	if o.number > 0 {
		path := fmt.Sprintf("workspace/drafts/剧本/%02d.json", o.number)
		report["target"] = path
		edit := M{"base": 0, "target": path}
		req := M{"mode": "edit", "requestId": o.id, "edits": []M{edit}}
		payload := M{"episode": rows(draft, "episodes")[0]}
		if len(links) > 0 {
			req["basis"], req["sourceKeys"] = src.basis, src.keys
			edit["refs"] = []M{{"kind": "about", "target": src.root["id"], "version": src.root["version"]}}
			sel := M{"all": true}
			if o.chapters != "" {
				sel = M{"chapters": o.chapters}
			} else if o.paragraphs != "" {
				sel = M{"paragraphs": o.paragraphs}
			}
			payload["basis"], payload["selection"] = src.basis, sel
		}
		b, err := json.Marshal(payload)
		check(err == nil, "无法编码草稿")
		edit["set"] = M{"text": string(b)}
		return req, report
	}
	result["links"] = links
	if references || len(links) > 0 {
		result["sourceBasis"] = src.basis
		if o.chapters != "" || o.paragraphs != "" {
			if whole {
				report["wholeBookForRecords"] = true
			} else {
				result["sourceKeys"] = src.keys
			}
		}
	}
	return result, report
}

func has(m M, k string) bool { _, ok := m[k]; return ok }
func only(m M, fields, message string) {
	keys := strings.Fields(fields)
	for k := range m {
		check(slices.Contains(keys, k), message+"，请移除字段 "+k)
	}
}
