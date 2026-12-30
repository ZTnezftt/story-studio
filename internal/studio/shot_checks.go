package studio

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Look for literal names known to this screenplay at this board's basis.
// A mention, voice-over or a picture on a screen need not be a performer
// on set. These are leads, kept separate from verifiable coverage issues.
func (q *shotReview) castHints(script *shotScript, at int, shots []*Object, rows []M, coverage map[string]*blockCoverage) []M {
	known := map[string]bool{}
	for _, id := range q.s.log.order {
		v := q.s.revision(id, at, 0)
		if v == nil || v.Kind != "scene" || v.Root != script.ordered[0].Parent {
			continue
		}
		if _, ok := q.cast[v]; !ok {
			q.cast[v] = as[[]string](q.s.get(id, at).Fields["cast"])
		}
		for _, name := range q.cast[v] {
			if utf8.RuneCountInString(name) >= 2 {
				known[name] = true
			}
		}
	}
	for _, block := range script.ordered {
		if block.Fields["kind"] == "dialogue" && str(block.Fields, "delivery") == "" {
			known[str(block.Fields, "speaker")] = true
		}
	}
	names := slices.Sorted(maps.Keys(known))
	// Names in quoted messages or dialogue alone do not place anyone on set.
	text := map[string]string{}
	for _, block := range script.ordered {
		if block.Fields["kind"] == "action" {
			text[block.ID] = quotedText.ReplaceAllString(str(block.Fields, "text"), " ")
		}
	}
	for _, shot := range shots {
		text[shot.ID] = quotedText.ReplaceAllString(visualText(shot.Fields), " ")
	}
	hints := []M{}
	for _, scene := range script.ordered {
		if scene.Kind != "scene" {
			continue
		}
		cast := as[[]string](scene.Fields["cast"])
		for _, name := range names {
			if name == "" || slices.Contains(cast, name) {
				continue
			}
			blocks := []string{}
			hits := map[int]bool{}
			for _, id := range scene.Children {
				block := script.byID[id]
				f := block.Fields
				speaker := f["kind"] == "dialogue" && f["speaker"] == name && str(f, "delivery") == ""
				if speaker || f["kind"] == "action" && strings.Contains(text[id], name) {
					blocks = append(blocks, block.Key)
					for _, n := range coverage[block.Key].shots {
						hits[n] = true
					}
				}
			}
			for i, shot := range shots {
				if slices.Contains(as[[]string](rows[i]["scriptScenes"]), scene.Key) && strings.Contains(text[shot.ID], name) {
					hits[i+1] = true
				}
			}
			if len(blocks)+len(hits) > 0 {
				hints = append(hints, M{"issue": "castMention", "scene": scene.Key, "name": name, "blocks": blocks, "shots": slices.Sorted(maps.Keys(hits))})
			}
		}
	}
	return hints
}

// Keep the triggering words in the result. A hand movement, a cut or a
// screen appearance has no assumed duration. Only voiced text is timed.
var quotedText = regexp.MustCompile("「[^」]*」|“[^”]*”|『[^』]*』|\"[^\"]*\"")
var screenWords = regexp.MustCompile("手机|屏幕|竖屏|横屏|输入框|消息框|对话框|聊天|键盘|显示器|平板")
var screenSteps = regexp.MustCompile("转向|转过|转回|翻到|翻回|划到|滑到|滑动|滚动|定位|跳转|搜索|输入|键入|打字|敲下|打出|补上|删除|发送|发出|点开|打开|解锁|停住|停在|读完|看清|展示")
var inputQuote = regexp.MustCompile("(?:输入|键入|打出|敲下|补上|打字)[^。！？「“]{0,8}[「“]([^」”]+)[」”]")
var moves = regexp.MustCompile("走到|走向|跑到|跑向|移到|走回|回到|返回|折返|往返|转身|起身|站起|弯腰|取回|去取|拿回|递给|交给|拉开|推开|追上|取下")
var cameraMove = regexp.MustCompile("摇|移|跟|推|拉|甩|升|降|环绕")

func productionHints(row M) []M {
	hints := []M{}
	add := func(issue string, h M) {
		h["issue"], h["key"], h["shot"] = issue, row["key"], row["number"]
		if row["durationMs"] != nil {
			h["durationMs"] = row["durationMs"]
		}
		hints = append(hints, h)
	}
	if row["durationMs"] != nil && integer(row, "readMs") > integer(row, "durationMs") {
		add("speechOverrun", M{"spokenChars": row["spokenChars"], "readMs": row["readMs"]})
	}
	text := visualText(row)
	_, action, _ := shotParts(row)
	if screenWords.MatchString(text) {
		steps := screenSteps.FindAllString(action, -1)
		typed := 0
		for _, part := range inputQuote.FindAllStringSubmatch(action, -1) {
			typed += spokenLength(part[1])
		}
		if len(steps) >= 2 || typed > 0 {
			hint := M{"steps": steps}
			if typed > 0 {
				hint["quotedChars"] = typed
			}
			add("screenSequence", hint)
		}
	}
	if integer(row, "spokenChars") > 0 && cameraMove.MatchString(str(row, "move")) {
		if verbs := moves.FindAllString(text, -1); len(verbs) > 0 {
			add("speechAndMovement", M{"move": row["move"], "actions": verbs, "spokenChars": row["spokenChars"]})
		}
	}
	return hints
}

// Compare unique spoken matches inside the same script scene.
func (x *shotScript) lineOrder(rows []M) []M {
	type point struct {
		key  string
		shot int
	}
	order := map[string]int{}
	for i, b := range x.ordered {
		order[b.Key] = i
	}
	last := map[string]point{}
	hints := []M{}
	for i, row := range rows {
		for _, match := range row["matches"].([]M) {
			for _, key := range as[[]string](match["targets"]) {
				scene := x.byID[x.byKey[key].Parent].Key
				if prev, ok := last[scene]; ok && order[key] < order[prev.key] {
					hints = append(hints, M{"issue": "lineOrder", "channel": "audio", "scene": scene, "previousBlock": prev.key, "previousShot": prev.shot, "block": key, "shot": i + 1})
				}
				last[scene] = point{key, i + 1}
			}
		}
	}
	return hints
}

func (x *shotScript) matchChanged(row M, changes map[string]bool) bool {
	for _, key := range as[[]string](row["scriptScenes"]) {
		if changes[x.byKey[key].ID] {
			return true
		}
	}
	for _, m := range row["matches"].([]M) {
		for _, key := range as[[]string](m["targets"]) {
			if changes[x.byKey[key].ID] {
				return true
			}
		}
	}
	return false
}
