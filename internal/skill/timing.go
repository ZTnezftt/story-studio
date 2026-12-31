package skill

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"story.studio/headless/internal/studio"
)

const maxMillis = 9007199254740991

type timing struct {
	target, trial int
	scope         string
	scenes        M
	short         bool
	shots         map[string]int
}

func positive(s, field string) int {
	n, err := strconv.ParseUint(s, 10, 53)
	check(err == nil && n > 0, field+" 请填写正整数，超出可精确表示范围")
	return int(n)
}

func (o timing) budget(ep M) M {
	missing := []string{}
	known, count := 0, 0
	for _, scene := range rows(ep, "scenes") {
		key := required(scene, "key")
		v, ok := o.scenes[key]
		if !ok {
			missing = append(missing, key)
			continue
		}
		ms := num(v)
		check(ms > 0 && ms <= maxMillis-known, "--scene-ms 需要正整数且总和不可超出可精确表示范围")
		known += ms
		count++
	}
	check(count == len(o.scenes), "--scene-ms 找不到对应场次短名")
	b := M{"sceneMs": o.scenes, "knownMs": known, "missingScenes": missing}
	if len(missing) > 0 {
		b["reviewHint"] = incompleteHint("待补场次预算 "+strings.Join(missing, "、"), known, o.target)
		return b
	}
	b["durationMs"] = known
	if o.target > 0 {
		b["differenceMs"] = known - o.target
		if known > o.target {
			b["reviewHint"] = "场次预算超出目标，采用前核对取舍或分集，受限时保留原稿并请管理方裁决"
		} else if known < o.target {
			b["reviewHint"] = "场次预算短于目标，复核动作、静默和情节是否完整，不用空镜凑时长"
		}
	}
	return b
}

func incompleteHint(label string, known, target int) string {
	if target > 0 && known > target {
		label += fmt.Sprintf("，已填部分已超目标 %d 毫秒", known-target)
	}
	return label
}

// Targets survive edits. Measurements refer to a particular cut.
func (o *timing) restore(ep M, target any, trial, budget M) []string {
	if o.target == 0 && target != nil {
		o.target = num(target)
		check(o.target > 0 && o.target <= maxMillis, "请复核本集委托目标")
	}
	if trial == nil && budget == nil {
		return nil
	}
	hash := trialFingerprint(ep)
	var notes []string
	if trial != nil {
		if trial["episodeHash"] != hash {
			notes = append(notes, "正文有变化，旧版试读未套用")
		} else if o.trial == 0 {
			o.trial, o.scope = num(trial["trialMs"]), str(trial, "scope")
			check(o.trial > 0 && o.trial <= maxMillis && (trial["scope"] == nil || o.scope == "speech" || o.scope == "performance"), "请复核本集试读计时与范围")
		}
	}
	if budget != nil {
		if budget["episodeHash"] != hash {
			notes = append(notes, "正文有变化，旧版场次预算未套用")
		} else if o.scenes == nil {
			o.scenes = obj(budget["sceneMs"])
			check(len(o.scenes) > 0, "请复核本集场次预算")
		}
	}
	return notes
}

func (o timing) scriptStats(ep M) M {
	check(len(o.shots) == 0, "--shot-trial-ms 仅用于分镜，请提供单集检出和分镜稿")
	out := M{"key": ep["key"], "warnings": []string{}}
	dialogue, narration := 0, 0
	list := []M{}
	for _, s := range rows(ep, "scenes") {
		for _, b := range rows(s, "blocks") {
			if b["kind"] != "dialogue" && b["kind"] != "narration" {
				continue
			}
			n := studio.SpokenLength(str(b, "text"))
			if b["kind"] == "dialogue" {
				dialogue += n
			} else {
				narration += n
			}
			if o.target > 0 {
				list = append(list, M{"key": b["key"], "kind": b["kind"], "spokenChars": n})
			}
		}
	}
	if o.scenes != nil {
		out["budget"] = o.budget(ep)
	}
	out["dialogueChars"], out["narrationChars"], out["spokenChars"] = dialogue, narration, dialogue+narration
	if o.trial > 0 {
		out["trialMs"] = o.trial
		if o.scope != "" {
			out["trialScope"] = o.scope
		}
	}
	if o.target > 0 {
		out["targetMs"], out["spokenBlocks"] = o.target, list
		if o.trial > 0 {
			out["trialDifferenceMs"] = o.trial - o.target
			if o.trial > o.target {
				out["reviewHint"] = "试读超出目标，先复核剧本容量和表演节奏，获准修订后重读再采用"
			} else if o.trial == o.target && o.scope == "speech" {
				out["reviewHint"] = "仅发声试读已占满目标，请核对需要单独占时的动作与静默"
			} else if o.trial < o.target && o.scope == "performance" {
				out["reviewHint"] = "完整排演短于目标，核对缺失情节和表演安排，不靠拖长停顿凑时长"
			} else if o.trial < o.target {
				out["reviewHint"] = "试读短于目标，核对无声动作、停顿和并行表演，不能据此判定成片偏短"
			}
		}
	}
	return out
}

func paceWindow(rows map[int]int, first, last int) M {
	missing, sizes := []int{}, []int{}
	sum := 0
	for n := first; n <= last; n++ {
		v, ok := rows[n]
		if !ok {
			missing = append(missing, n)
			continue
		}
		sum += v
		sizes = append(sizes, v)
	}
	out := M{"first": first, "last": last, "missing": missing, "warnings": []string{}}
	if len(missing) > 0 {
		out["warnings"] = []string{"缺稿或无法核实第" + numbers(missing) + "集，未计算均值"}
	} else {
		out["spokenChars"], out["meanChars"] = sizes, math.RoundToEven(float64(sum)*10/float64(len(sizes)))/10
	}
	return out
}
func numbers(list []int) string {
	parts := make([]string, len(list))
	for i, v := range list {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, "、")
}

// Count clusters between spoken fragments, leaving numbers, times and
// thousands separators intact. No punctuation mark implies a duration.
func pauseMarks(text string) int {
	chars := []rune(text)
	digit := func(i int) bool { return i >= 0 && i < len(chars) && unicode.IsDigit(chars[i]) }
	parts := 0
	inPart := false
	for i, r := range chars {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			if !inPart {
				parts++
				inPart = true
			}
			continue
		}
		if !strings.ContainsRune("，、。！？；：…—,.!?;:", r) {
			continue
		}
		if digit(i-1) && digit(i+1) && (strings.ContainsRune(".:：", r) || r == ',' && digit(i+2) && digit(i+3) && !digit(i+4)) {
			continue
		}
		inPart = false
	}
	return max(0, parts-1)
}

func (o timing) boardStats(episodeKey string, shots []M, paths []string) M {
	pending := maps.Clone(o.shots)
	elapsed, voiced, spoken := 0, 0, 0
	timeline := make([]M, len(shots))
	missing, review := []int{}, []int{}
	warnings, long := []string{}, []string{}
	pictures := map[[3]string]int{}
	var groups [][]string
	for i, s := range shots {
		n := i + 1
		key := str(s, "key")
		if key == "" {
			key = fmt.Sprintf("#%02d", n)
		}
		row := M{"key": key, "number": n}
		timeline[i] = row
		ms := 0
		if d, ok := s["duration"]; ok {
			path := fmt.Sprintf("/shots/%d/duration", i)
			if len(paths) > i {
				path = paths[i] + "/duration"
			}
			var valid bool
			ms, valid = studio.DurationMillis(d)
			if !valid {
				num, _ := d.(json.Number)
				x, _ := num.Float64()
				checkAt(x > 0, path, "duration 填正数秒，未知时省略")
				checkAt(false, path, "duration 需能精确表示为整数毫秒")
			}
			checkAt(ms <= maxMillis-elapsed, path, "整稿超出可精确表示的毫秒数")
			row["durationMs"] = ms
			if len(missing) == 0 {
				row["startMs"], row["endMs"] = elapsed, elapsed+ms
			}
			if o.target > 0 && ms > o.target {
				long = append(long, key)
				warnings = append(warnings, fmt.Sprintf("%s 单镜 %d 毫秒，超过单集目标，请核对时间单位", key, ms))
			}
			elapsed += ms
		} else {
			missing = append(missing, n)
		}
		if o.short {
			sig := [3]string{str(s, "start"), str(s, "action"), str(s, "end")}
			if sig != [3]string{} {
				id, exists := pictures[sig]
				if !exists {
					id = len(groups)
					pictures[sig] = id
					groups = append(groups, nil)
				}
				groups[id] = append(groups[id], key)
			}
		}
		audio := optionalRows(s, "audio")
		count, pauses := 0, 0
		ellipsis := false
		for _, cue := range audio {
			t := str(cue, "text")
			count += studio.SpokenLength(t)
			pauses += pauseMarks(t)
			ellipsis = ellipsis || strings.Contains(t, "…") || strings.Contains(t, "...")
		}
		row["spokenChars"] = count
		spoken += count
		if len(audio) == 0 {
			continue
		}
		voiced++
		if pauses > 0 {
			row["pauseMarks"] = pauses
		}
		if v, ok := pending[str(s, "key")]; ok {
			delete(pending, key)
			row["shotTrialMs"] = v
			if ms > 0 {
				row["shotTrialDifferenceMs"] = v - ms
			}
		} else if pauses >= 2 || len(audio) > 1 || ellipsis {
			review = append(review, n)
		}
	}
	check(len(pending) == 0, "--shot-trial-ms 找不到对应的有声镜头短名："+strings.Join(slices.Sorted(maps.Keys(pending)), "、"))
	out := studio.TimingSummary(len(shots), len(shots)-len(missing), elapsed, voiced, spoken)
	out["key"], out["timeline"], out["longShots"] = episodeKey, timeline, long
	if o.target > 0 {
		out["targetMs"] = o.target
	}
	if len(missing) > 0 {
		out["untimedShots"] = missing
		warnings = append(warnings, fmt.Sprintf("已填镜长 %d/%d 镜，已知 %d 毫秒，后续起止待定", len(shots)-len(missing), len(shots), elapsed))
	} else if o.target > 0 && len(shots) > 0 {
		out["differenceMs"] = elapsed - o.target
		if elapsed != o.target {
			direction := "超出"
			if elapsed < o.target {
				direction = "短于"
			}
			out["reviewHint"] = "分镜计划" + direction + "目标，核对镜长分配。若剧本容量冲突，先按授权修订并采用，再换版受影响的分镜"
		}
	}
	if o.target > 0 && !has(out, "durationMs") {
		out["reviewHint"] = incompleteHint("镜长未齐，整稿时长未知", elapsed, o.target)
		if elapsed > o.target {
			out["knownOverTargetMs"] = elapsed - o.target
		}
	}
	for _, row := range timeline {
		if diff, _ := row["shotTrialDifferenceMs"].(int); diff > 0 {
			warnings = append(warnings, fmt.Sprintf("第%d镜 %s 含停顿试读 %d 毫秒，超出镜长 %d 毫秒，请复核切点、反应和镜长", row["number"], row["key"], row["shotTrialMs"], diff))
		}
	}
	out["warnings"] = warnings
	if len(review) > 0 {
		sample := numbers(review[:min(6, len(review))])
		if len(review) > 6 {
			sample += "等"
		}
		out["pauseReview"] = review
		out["pauseHint"] = "第 " + sample + " 镜有多处断句、省略或接话，请含停顿连读，可用 --shot-trial-ms 镜头短名 毫秒 核对"
	}
	if o.short {
		repeated := [][]string{}
		for _, g := range groups {
			if len(g) > 1 {
				repeated = append(repeated, g)
			}
		}
		out["matchingPictureText"] = repeated
	}
	return out
}
