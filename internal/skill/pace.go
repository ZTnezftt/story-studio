package skill

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"story.studio/headless/internal/studio"
)

// Keep observations on the private review receipt only. Use the draft number
// even when the author assembles episodes in a different order.
type episodePace struct {
	Number        int            `json:"number"`
	SpokenChars   int            `json:"spokenChars"`
	SubtitleChars int            `json:"subtitleChars"`
	Peak          *subtitleScene `json:"peakScene,omitempty"`
	TrialMs       int            `json:"trialMs,omitempty"`
	TrialScope    string         `json:"trialScope,omitempty"`
}

type subtitleScene struct {
	Scene    int `json:"scene"`
	Chars    int `json:"subtitleChars"`
	Longest  int `json:"longestBlockChars"`
	Spoken   int `json:"spokenChars"`
	BudgetMs int `json:"budgetMs,omitempty"`
}

func observeEpisode(n int, ep M, saved timing) episodePace {
	row := episodePace{Number: n, TrialMs: saved.trial, TrialScope: saved.scope}
	for i, s := range rows(ep, "scenes") {
		scene := subtitleScene{Scene: i + 1, BudgetMs: num(saved.scenes[str(s, "key")])}
		for _, b := range rows(s, "blocks") {
			switch b["kind"] {
			case "dialogue", "narration":
				scene.Spoken += studio.SpokenLength(str(b, "text"))
			case "subtitle":
				count := studio.SpokenLength(str(b, "text"))
				scene.Chars += count
				scene.Longest = max(scene.Longest, count)
			}
		}
		row.SpokenChars += scene.Spoken
		row.SubtitleChars += scene.Chars
		if scene.Chars > 0 && (row.Peak == nil || scene.Chars > row.Peak.Chars) {
			row.Peak = &scene
		}
	}
	return row
}

// A missing or invalid draft must not silently shorten the interval. Use only
// measurements saved with this version, never options passed to a single read.
func paceInDraft(n int, text string) (row episodePace, ok bool) {
	defer func() {
		if v := recover(); v != nil {
			if _, bad := v.(invalid); !bad {
				panic(v)
			}
		}
	}()
	body := decode(text)
	ep := object(body, "episode")
	episodeNodes(ep, n)
	plan := obj(body["planning"])
	var saved timing
	saved.restore(ep, nil, obj(plan["trial"]), obj(plan["budget"]))
	if saved.scenes != nil {
		saved.budget(ep)
	}
	return observeEpisode(n, ep, saved), true
}

func windowSummary(w M) string {
	label := fmt.Sprintf("第%v至%v集", w["first"], w["last"])
	lines := []string{label}
	if has(w, "meanChars") {
		sizes := w["spokenChars"].([]int)
		episodes := w["episodes"].([]episodePace)
		low, high := slices.Min(sizes), slices.Max(sizes)
		lines[0] += fmt.Sprintf(" 均值%.1f字，范围%d–%d字", w["meanChars"], low, high)
		if low != high {
			lines[0] += fmt.Sprintf("（最低第%d集，最高第%d集）", episodes[slices.Index(sizes, low)].Number, episodes[slices.Index(sizes, high)].Number)
		}
		lines = append(lines, "逐集发声（字） "+numbers(sizes), trialCoverage(episodes))
		lines = append(lines, screenSummary(episodes)...)
	}
	lines = append(lines, texts(w["warnings"])...)
	return strings.Join(append(lines, "对照成稿记录移集、合并与欠交代的事件"), "\n")
}

func trialCoverage(episodes []episodePace) string {
	var speech, performance, unspecified int
	for _, ep := range episodes {
		if ep.TrialMs == 0 {
			continue
		}
		switch ep.TrialScope {
		case "speech":
			speech++
		case "performance":
			performance++
		default:
			unspecified++
		}
	}
	trials := speech + performance + unspecified
	line := fmt.Sprintf("已存试读 %d/%d", trials, len(episodes))
	if trials > 0 {
		line += fmt.Sprintf("（纯发声%d，完整排演%d，范围未标%d）", speech, performance, unspecified)
	}
	if trials < len(episodes) {
		line += "，未记录的时长未知"
	}
	return line
}

func screenSummary(episodes []episodePace) []string {
	var screen []episodePace
	for _, ep := range episodes {
		if ep.Peak != nil {
			screen = append(screen, ep)
		}
	}
	if len(screen) == 0 {
		return nil
	}
	slices.SortStableFunc(screen, func(a, b episodePace) int { return cmp.Compare(b.Peak.Chars, a.Peak.Chars) })
	show := min(8, len(screen))
	lines := []string{fmt.Sprintf("各集字幕最多的场次（列出%d/%d集，按该场字幕字数降序）", show, len(screen))}
	for _, ep := range screen[:show] {
		s := ep.Peak
		budget := "场次预算未填"
		if s.BudgetMs > 0 {
			budget = fmt.Sprintf("场次预算%d毫秒", s.BudgetMs)
		}
		lines = append(lines, fmt.Sprintf("第%d集共%d字，第%d场%d字（单块最长%d字，同场发声%d字，%s）", ep.Number, ep.SubtitleChars, s.Scene, s.Chars, s.Longest, s.Spoken, budget))
	}
	if show < len(screen) {
		lines = append(lines, "缩小复盘区间可查看其余集")
	}
	return lines
}
