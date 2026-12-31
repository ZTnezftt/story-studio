package skill

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func boardRows(m M, key, path string) []M {
	if !has(m, key) && key != "shots" {
		return nil
	}
	if list, ok := m[key].([]M); ok {
		return list
	}
	list, ok := m[key].([]any)
	checkAt(ok, path+"/"+key, key+" 应为数组")
	out := make([]M, len(list))
	for i, v := range list {
		out[i], ok = v.(M)
		if !ok {
			checkAt(false, fmt.Sprintf("%s/%s/%d", path, key, i), "应为对象")
		}
	}
	return out
}
func boardExtra(m M, path string) {
	if has(m, "extra") {
		_, ok := m["extra"].(M)
		checkAt(ok, path+"/extra", "extra 应为对象")
	}
}

func boardFields(m M, path, allowed, text string, keys map[string]bool) {
	fields := strings.Fields(allowed)
	for k := range m {
		checkAt(slices.Contains(fields, k), path+"/"+k, "分镜不支持 "+k)
	}
	for _, key := range strings.Fields(text) {
		if has(m, key) || key == "scene" || key == "text" {
			checkAt(nonempty(str(m, key)), path+"/"+key, key+" 需为非空文本")
		}
	}
	if k := str(m, "key"); k != "" {
		checkAt(!keys[k], path+"/key", "重复 key "+k)
		keys[k] = true
	}
}

func prepareBoard(ep, plan M, o timing) M {
	scenes, blocks := map[string]bool{}, map[string]string{}
	for _, sc := range rows(ep, "scenes") {
		scenes[required(sc, "key")] = true
		for _, b := range rows(sc, "blocks") {
			blocks[required(b, "key")] = required(b, "kind")
		}
	}
	keys := map[string]bool{}
	issues, shots := []M{}, []M{}
	paths := []string{}
	boardExtra(plan, "")
	for i, scene := range boardRows(plan, "scenes", "") {
		base := fmt.Sprintf("/scenes/%d", i)
		boardFields(scene, base, "key scene shots scriptScenes", "key scene", keys)
		if value, ok := scene["scriptScenes"]; ok {
			list, ok := value.([]any)
			checkAt(ok, base+"/scriptScenes", "scriptScenes 应为数组")
			seen := map[string]bool{}
			for j, v := range list {
				key, _ := v.(string)
				path := fmt.Sprintf("%s/scriptScenes/%d", base, j)
				checkAt(scenes[key], path, "无效场次")
				checkAt(!seen[key], path, "重复场次")
				seen[key] = true
			}
		}
		items := boardRows(scene, "shots", base)
		if len(items) == 0 {
			issues = append(issues, M{"issue": "emptyScene", "path": base})
		}
		for j, shot := range items {
			path := fmt.Sprintf("%s/shots/%d", base, j)
			const text = "key start action end size angle move sound notes"
			boardFields(shot, path, text+" duration audio extra links", text, keys)
			boardExtra(shot, path)
			if !has(shot, "start") && !has(shot, "action") && !has(shot, "end") {
				issues = append(issues, M{"issue": "missingPicture", "path": path})
			}
			audio := boardRows(shot, "audio", path)
			for k, cue := range audio {
				pos := fmt.Sprintf("%s/audio/%d", path, k)
				boardFields(cue, pos, "speaker text note", "speaker text note", keys)
				if !has(cue, "speaker") {
					issues = append(issues, M{"issue": "unknownSpeaker", "path": pos, "text": cue["text"]})
				}
			}
			checkLinks(boardRows(shot, "links", path), path, len(audio), scenes, blocks)
			shots = append(shots, shot)
			paths = append(paths, path)
		}
	}
	report := o.boardStats(required(ep, "key"), shots, paths)
	report["issues"] = issues
	return report
}

func checkLinks(links []M, path string, count int, scenes map[string]bool, blocks map[string]string) {
	type signature struct {
		kind, target string
		cue          int
	}
	seen := map[signature]bool{}
	decisions := map[int]string{}
	for k, link := range links {
		pos := fmt.Sprintf("%s/links/%d", path, k)
		boardFields(link, pos, "kind target cue", "", nil)
		kind, target := str(link, "kind"), str(link, "target")
		decision := "confirmed"
		switch kind {
		case "added", "unlinked":
			checkAt(!has(link, "target"), pos+"/target", "此决定不指定目标")
			decision = kind
		case "scene":
			checkAt(scenes[target], pos+"/target", "关联目标不在本集")
		case "source", "audio":
			checkAt(blocks[target] != "", pos+"/target", "关联目标不在本集")
			if kind == "audio" {
				checkAt(blocks[target] == "dialogue" || blocks[target] == "narration", pos+"/target", "请关联对白或旁白")
			}
		default:
			checkAt(false, pos+"/kind", "关联类型无效")
		}
		cue := -1
		if has(link, "cue") || kind == "audio" {
			n, _ := link["cue"].(json.Number)
			v, err := strconv.Atoi(n.String())
			checkAt(err == nil && kind != "source" && kind != "scene" && v >= 0 && v < count, pos+"/cue", "需填写本镜声音序号，从 0 开始")
			cue = v
		}
		id := signature{kind, target, cue}
		checkAt(!seen[id], pos, "重复关联")
		seen[id] = true
		checkAt(decisions[cue] == "" || decisions[cue] == decision, pos+"/kind", "同一项的关联决定冲突")
		checkAt((decisions[-1] == "" || decisions[-1] == "confirmed") && (cue != -1 || decision == "confirmed" || len(decisions) == 0), pos+"/kind", "整镜新增或解除不能与其他关联混用")
		decisions[cue] = decision
	}
}
