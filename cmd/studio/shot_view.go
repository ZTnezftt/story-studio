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
		sections := []string{"basisChanges", "pendingScriptChanges", "coverageIssues", "hints", "script"}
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
	for _, k := range []string{"kind", "speaker", "delivery", "tone", "text"} {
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
	parts := []string{fmt.Sprintf("%v %v v%v@%v %vms", row["number"], row["key"], row["version"], row["commit"], row["durationMs"])}
	for _, k := range []string{"change", "size", "angle", "move"} {
		if v, ok := row[k].(string); ok {
			parts = append(parts, v)
		}
	}
	for _, k := range []string{"neighbor", "basisChanged", "scriptChanged"} {
		if row[k] == true {
			parts = append(parts, k)
		}
	}
	if fields, ok := row["changedFields"].([]string); ok && len(fields) > 0 {
		parts = append(parts, "改 "+strings.Join(fields, ","))
	}
	if picture, ok := row["visual"].(string); ok {
		parts = append(parts, picture)
	} else {
		parts = append(parts, fmt.Sprintf("%v → %v → %v", row["start"], row["action"], row["end"]))
	}
	// A short key is unique inside the board's episode. Bind the timestamp
	// to each use, even when unchanged edges predate the board's new basis.
	pins := map[string]string{}
	for _, link := range row["refs"].([]studio.Link) {
		key := keys[link.Target]
		if key == "" {
			key = link.Target
		}
		pin := fmt.Sprintf("%s v%d@%d", key, link.Version, link.At)
		switch link.Kind {
		case "scene", "source":
			parts = append(parts, link.Kind+" "+pin)
		default:
			pins[key] = pin
		}
	}
	for _, k := range []string{"audio", "subtitles"} {
		cues, _ := row[k].([]studio.M)
		for _, cue := range cues {
			label := k
			if key, ok := cue["use"].(string); ok {
				label += " " + pins[key]
				if span, ok := cue["span"].([]any); ok {
					label += fmt.Sprintf("[%v,%v)", span[0], span[1])
				}
			}
			parts = append(parts, label+" "+agentLine(cue))
		}
	}
	if n, ok := row["spokenChars"].(int); ok && n > 0 {
		parts = append(parts, fmt.Sprintf("%d字", n))
		if ms, ok := row["readMs"]; ok {
			parts = append(parts, fmt.Sprintf("估读%vms", ms))
		}
	}
	for _, k := range []string{"extra", "related"} {
		if v, ok := row[k]; ok {
			parts = append(parts, k+" "+agentDetail(v))
		}
	}
	return strings.Join(parts, " ")
}
