package skill

import (
	"flag"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	quotation    = regexp.MustCompile(`^(?:([^“”]{1,32})[：:])?“([^“”]+)”$`)
	speakerTag   = regexp.MustCompile(`^([一-鿿]{1,4}?)(?:低声|大声|笑着|冷冷|忙|又)?(?:说|道|喊|问|笑道|说道|问道|喊道)$`)
	chapterTitle = regexp.MustCompile(`^第[0-9一二三四五六七八九十百千零〇]+章[\s\p{Z}]*`)
)

// Demo conversions use only explicit input files, never a model or a Store.
func demo(args []string) (any, error) {
	if len(args) < 3 {
		return nil, flag.ErrHelp
	}
	f := options("demo")
	opening := f.String("opening", "", "")
	if err := f.Parse(args[3:]); err != nil {
		return nil, err
	}
	if f.NArg() != 0 {
		return nil, flag.ErrHelp
	}
	raw, err := readJSON(args[1])
	if err != nil {
		return nil, err
	}
	if data, ok := raw["data"].(M); ok {
		raw = data
	}
	if product, ok := raw["product"].(M); ok {
		raw = product
	}
	var result M
	switch args[0] {
	case "screenplay":
		var first M
		if *opening != "" {
			first, err = readJSON(*opening)
			if err != nil {
				return nil, err
			}
		}
		result = demoScript(raw, first)
	case "storyboard":
		if *opening != "" {
			return nil, flag.ErrHelp
		}
		result = demoBoard(raw)
	default:
		return nil, flag.ErrHelp
	}
	return nil, writeJSON(args[2], result)
}

func sample(paras []M) []M {
	blocks := []M{}
	last := -1
	for i := range 5 {
		start := int(math.RoundToEven(float64(i*max(len(paras)-2, 0)) / 4))
		for j := start; j < min(start+2, len(paras)); j++ {
			if j <= last {
				continue
			}
			last = j
			text := strings.TrimSpace(str(paras[j], "text"))
			block := M{"from": []string{str(paras[j], "key")}, "kind": "action", "text": text}
			if q := quotation.FindStringSubmatch(text); q != nil {
				block["kind"], block["text"] = "dialogue", q[2]
				if tag := speakerTag.FindStringSubmatch(q[1]); tag != nil {
					block["speaker"] = tag[1]
				}
			} else if strings.HasPrefix(text, "——") {
				block["kind"] = "subtitle"
			}
			blocks = append(blocks, block)
		}
	}
	return []M{{"blocks": blocks}}
}

func demoScript(raw, first M) M {
	chapters := rows(raw, "chapters")
	check(raw["format"] == "novel/1" && len(chapters) > 0, "需要有章节的 novel/1 工作本")
	episodes, links := []M{}, []M{}
	for i, ch := range chapters {
		paras := rows(ch, "paragraphs")
		keys := map[string]bool{}
		check(len(paras) > 0, "请先从项目检出带段落 key 的工作本")
		for _, p := range paras {
			key := required(p, "key")
			check(!keys[key], "重复段落 key "+key)
			keys[key] = true
		}
		var scenes []M
		if i == 0 && first != nil {
			check(first["title"] == required(raw, "title") && first["first"] == required(paras[0], "text"), "首章编排与输入作品不匹配")
			scenes = rows(first, "scenes")
		} else {
			scenes = sample(paras)
		}
		title := chapterTitle.ReplaceAllString(str(ch, "title"), "")
		if title == "" {
			title = fmt.Sprintf("片段 %d", i+1)
		}
		for j, scene := range scenes {
			scene["key"] = fmt.Sprintf("s%d_%d", i+1, j+1)
			for k, b := range rows(scene, "blocks") {
				b["key"] = fmt.Sprintf("b%d_%d_%d", i+1, j+1, k+1)
				refs := stringsOf(b, "from")
				check(len(refs) > 0, "缺少来源段落")
				for _, key := range refs {
					check(keys[key], "来源段落无效 "+key)
					links = append(links, M{"owner": b["key"], "kind": "adapted_from", "target": key})
				}
				delete(b, "from")
			}
		}
		episodes = append(episodes, M{"key": fmt.Sprintf("e%d", i+1), "title": title, "scenes": scenes})
	}
	return M{"product": M{"format": "screenplay/1", "title": required(raw, "title"), "episodes": episodes}, "links": links}
}

func joined(m M, sep string, keys ...string) string {
	var parts []string
	for _, k := range keys {
		if s := str(m, k); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, sep)
}

func demoBoard(raw M) M {
	eps := rows(raw, "episodes")
	check(raw["format"] == "screenplay/1" && len(eps) == 1, "请检出单集 screenplay/1")
	scenes := []M{}
	n := 0
	for _, scene := range rows(eps[0], "scenes") {
		key := required(scene, "key")
		title := joined(scene, " · ", "location", "time", "setting")
		if title == "" {
			title = key
		}
		shots := []M{}
		previous := ""
		for i, b := range rows(scene, "blocks") {
			kind, text := required(b, "kind"), required(b, "text")
			voice := kind == "dialogue" || kind == "narration"
			if previous != "action" || !(voice || kind == "sound" || kind == "subtitle") {
				n++
				size := "中景"
				if i == 0 {
					size = "全景"
				}
				shots = append(shots, M{"key": fmt.Sprintf("m%d", n), "angle": "平视", "size": size, "move": "固定", "links": []M{{"kind": "scene", "target": key}}})
			}
			shot := shots[len(shots)-1]
			ref := M{"kind": "source", "target": required(b, "key")}
			switch {
			case voice:
				ref["kind"], ref["cue"] = "audio", 0
				speaker := str(b, "speaker")
				if _, ok := b["speaker"]; !ok && kind == "narration" {
					speaker = "旁白"
				}
				cue := M{"text": text}
				if speaker != "" {
					cue["speaker"] = speaker
				}
				if note := joined(b, "，", "delivery", "tone"); note != "" {
					cue["note"] = note
				}
				shot["audio"] = []M{cue}
				if previous != "action" && speaker != "" && kind == "dialogue" && str(b, "delivery") == "" {
					shot["size"], shot["action"] = "近景", speaker+"开口，镜头停在面部。"
				}
			case kind == "sound":
				shot["sound"] = text
			case kind == "subtitle":
				shot["action"] = str(shot, "action") + "画面文字“" + text + "”"
			default:
				shot["action"] = text
				switch {
				case strings.ContainsAny(text, "奔追跑") || strings.Contains(text, "冲进") || strings.Contains(text, "钻进"):
					shot["move"] = "跟拍"
				case i > 0 && (strings.ContainsAny(text, "望盯") || strings.Contains(text, "抬头") || strings.Contains(text, "抬眼") || strings.Contains(text, "看清")):
					shot["size"], shot["move"] = "近景", "缓推"
				case i > 0 && utf8.RuneCountInString(text) <= 16:
					shot["size"] = "特写"
				}
			}
			shot["links"] = append(shot["links"].([]M), ref)
			if shot["action"] == nil {
				shot["action"] = "保持空镜。"
				if loc := str(scene, "location"); loc != "" {
					shot["action"] = "停在" + loc + "的空镜。"
				}
			}
			previous = kind
		}
		scenes = append(scenes, M{"scene": title, "shots": shots})
	}
	check(n > 0, "该集没有可用的内容块")
	return M{"product": M{"format": "storyboard/2", "scenes": scenes}}
}
