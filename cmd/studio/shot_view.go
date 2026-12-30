package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"story.studio/headless/internal/studio"
)

// One line per block, finding or shot. DocDB still handles escaping, framing
// and paging. Keep the lossless evidence in JSON, including --json-out.
func agentShots(reply studio.M) studio.M {
	out := maps.Clone(reply)
	data := maps.Clone(reply["data"].(studio.M))
	out["data"] = data
	lines := []studio.M{}
	add := func(section string, value any) {
		lines = append(lines, studio.M{"section": section, "value": value})
	}
	for _, board := range data["items"].([]studio.M) {
		meta := maps.Clone(board)
		sections := []string{"basisChanges", "pendingScriptChanges", "review", "termHits", "speechDiff", "script"}
		for _, field := range sections {
			delete(meta, field)
		}
		delete(meta, "shots")
		add("分镜", meta)
		keys := map[string]string{}
		for _, field := range sections {
			rows, _ := board[field].([]studio.M)
			for _, item := range rows {
				if field == "script" {
					keys[item["id"].(string)] = item["key"].(string)
					if item["type"] == "block" {
						add("原文", fmt.Sprintf("%v v%v %s", item["key"], item["version"], agentLine(item)))
						continue
					}
				}
				if (field == "basisChanges" || field == "pendingScriptChanges") && item["type"] == "block" && board["script"] != nil {
					change := maps.Clone(item)
					for _, side := range []string{"before", "after"} {
						if block, ok := item[side].(studio.M); ok && block != nil {
							change[side] = fmt.Sprintf("%v v%v %s", block["scene"], block["version"], agentLine(block))
						}
					}
					add(field, change)
					continue
				}
				add(field, item)
			}
		}
		shots, _ := board["shots"].([]studio.M)
		for _, shot := range shots {
			if data["outline"] == true {
				add("镜头", shot)
				continue
			}
			if old, ok := shot["before"].(studio.M); ok {
				add("旧镜", agentShot(old, keys))
			}
			add("镜头", agentShot(shot, keys))
		}
	}
	data["items"] = lines
	return out
}

func agentLine(row studio.M) string {
	parts := []string{}
	for _, k := range []string{"kind", "speaker", "delivery", "tone", "note", "text"} {
		if v, ok := row[k].(string); ok {
			if k == "delivery" || k == "tone" {
				v = k + "=" + v
			}
			parts = append(parts, v)
		}
	}
	if v, ok := row["extra"]; ok {
		parts = append(parts, agentDetail(v))
	}
	return strings.Join(parts, " ")
}

func agentDetail(v any) string {
	b, _ := json.Marshal(v) // All values already passed Studio's JSON validation.
	return string(b)
}

func agentShot(row studio.M, keys map[string]string) string {
	parts := []string{fmt.Sprintf("%v %v v%v@%v", row["number"], row["key"], row["version"], row["commit"])}
	if row["durationMs"] != nil {
		parts = append(parts, fmt.Sprintf("%vms", row["durationMs"]))
	} else {
		parts = append(parts, "镜长待定")
	}
	for _, k := range []string{"change", "scene", "size", "angle", "move"} {
		if v, ok := row[k].(string); ok {
			parts = append(parts, v)
		}
	}
	for _, k := range []string{"neighbor", "basisChanged", "scriptChanged", "basisSuggested", "scriptSuggested"} {
		if row[k] == true {
			parts = append(parts, k)
		}
	}
	if fields, ok := row["changedFields"].([]string); ok && len(fields) > 0 {
		parts = append(parts, "改 "+strings.Join(fields, ","))
	}
	picture := []string{}
	for _, k := range []string{"start", "action", "end"} {
		if v, ok := row[k].(string); ok {
			picture = append(picture, v)
		}
	}
	if len(picture) > 0 {
		parts = append(parts, strings.Join(picture, " → "))
	} else {
		parts = append(parts, "待补画面")
	}
	for _, link := range row["refs"].([]studio.Link) {
		key := keys[link.Target]
		if key == "" {
			key = link.Target
		}
		parts = append(parts, fmt.Sprintf("%s %s v%d@%d", link.Kind, key, link.Version, link.At))
	}
	cues, _ := row["audio"].([]studio.M)
	for _, cue := range cues {
		parts = append(parts, "audio "+agentLine(cue))
	}
	for _, k := range []string{"sound", "notes"} {
		if v, ok := row[k].(string); ok {
			parts = append(parts, k+" "+v)
		}
	}
	if matches, ok := row["matches"].([]studio.M); ok && len(matches) > 0 {
		parts = append(parts, agentDetail(matches))
	}
	if n, ok := row["spokenChars"].(int); ok && n > 0 {
		parts = append(parts, fmt.Sprintf("%d字", n))
	}
	for _, k := range []string{"sceneSource", "scriptScenes", "sceneCandidates", "sourceScenes", "extra", "related"} {
		if v, ok := row[k]; ok {
			parts = append(parts, k+" "+agentDetail(v))
		}
	}
	return strings.Join(parts, " ")
}
