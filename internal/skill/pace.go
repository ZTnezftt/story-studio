package skill

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
	"strings"

	"story.studio/headless/internal/studio"
)

// Keep observations on the private review receipt only. Use the draft number
// even when the author assembles episodes in a different order.
type episodePace struct {
	sources       []sourceUse
	Number        int            `json:"number"`
	SpokenChars   int            `json:"spokenChars"`
	SubtitleChars int            `json:"subtitleChars"`
	Peak          *subtitleScene `json:"peakScene,omitempty"`
	Dense         *subtitleScene `json:"denseScene,omitempty"`
	Unbudgeted    int            `json:"unbudgetedSubtitleScenes,omitempty"`
	Cast          []string       `json:"cast"`
	MissingCast   []int          `json:"missingCastScenes,omitempty"`
	TrialMs       int            `json:"trialMs,omitempty"`
	TrialScope    string         `json:"trialScope,omitempty"`
}

// Keys such as p1 are local to a novel. Group by the saved paragraph ID,
// and only expose the short key and episode numbers on the review receipt.
type sourceUse struct{ key, id string }
type reusedSource struct {
	Key      string `json:"key"`
	Episodes []int  `json:"episodes"`
}

func attachEpisodes(w M, episodes []episodePace) {
	w["episodes"] = episodes
	users := map[sourceUse][]int{}
	var order []sourceUse
	for _, ep := range episodes {
		for _, source := range ep.sources {
			list := users[source]
			if len(list) == 0 {
				order = append(order, source)
			} else if list[len(list)-1] == ep.Number {
				continue
			}
			users[source] = append(list, ep.Number)
		}
	}
	var reused []reusedSource
	for _, source := range order {
		if list := users[source]; len(list) > 1 {
			reused = append(reused, reusedSource{source.key, list})
		}
	}
	if len(reused) > 0 {
		w["reusedSources"] = reused
	}
}

type subtitleScene struct {
	Scene    int     `json:"scene"`
	Chars    int     `json:"subtitleChars"`
	Longest  int     `json:"longestBlockChars"`
	Spoken   int     `json:"spokenChars"`
	BudgetMs int     `json:"budgetMs,omitempty"`
	Density  float64 `json:"subtitleCharsPerSecond,omitempty"`
}

// Compare the ratios before formatting. Valid millisecond budgets can be
// 53 bits wide, so multiplying by a character count may overflow an int.
func compareDensity(a, b *subtitleScene) int {
	ah, al := bits.Mul64(uint64(a.Chars), uint64(b.BudgetMs))
	bh, bl := bits.Mul64(uint64(b.Chars), uint64(a.BudgetMs))
	return cmp.Or(cmp.Compare(ah, bh), cmp.Compare(al, bl))
}

func observeEpisode(n int, ep M, saved timing, sourceIDs M) episodePace {
	row := episodePace{Number: n, TrialMs: saved.trial, TrialScope: saved.scope, Cast: []string{}}
	seen := map[string]bool{}
	for i, s := range rows(ep, "scenes") {
		if !has(s, "cast") {
			row.MissingCast = append(row.MissingCast, i+1)
		}
		for _, name := range optionalStrings(s, "cast") {
			if !seen[name] {
				row.Cast = append(row.Cast, name)
				seen[name] = true
			}
		}
		scene := subtitleScene{Scene: i + 1, BudgetMs: num(saved.scenes[str(s, "key")])}
		for _, b := range rows(s, "blocks") {
			for _, key := range optionalStrings(b, "from") {
				if id := str(sourceIDs, key); id != "" {
					row.sources = append(row.sources, sourceUse{key, id})
				}
			}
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
		if scene.Chars == 0 {
			continue
		}
		if row.Peak == nil || scene.Chars > row.Peak.Chars {
			row.Peak = &scene
		}
		if scene.BudgetMs == 0 {
			row.Unbudgeted++
			continue
		}
		scene.Density = float64(scene.Chars) * 1000 / float64(scene.BudgetMs)
		if row.Dense == nil || compareDensity(&scene, row.Dense) > 0 {
			row.Dense = &scene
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
	return observeEpisode(n, ep, saved, obj(plan["sourceIds"])), true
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
		if reused, ok := w["reusedSources"].([]reusedSource); ok {
			lines = append(lines, fmt.Sprintf("跨集直引同一段落（列出%d/%d段）。核对回放时谁获得新信息、改变了行动。", min(8, len(reused)), len(reused)))
			for _, source := range reused[:min(8, len(reused))] {
				lines = append(lines, fmt.Sprintf("%s  第%s集", source.Key, numbers(source.Episodes)))
			}
			if len(reused) > 8 {
				lines = append(lines, "其余段落请查保存回执 paceWindow.reusedSources 或汇总包 links")
			}
		}
	}
	lines = append(lines, texts(w["warnings"])...)
	return strings.Join(append(lines, "对照成稿记录移集、合并与欠交代的事件，回看主角连续缺席或被动时，谁的选择在推动剧情"), "\n")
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
	var peaks, dense []episodePace
	missing := 0
	for _, ep := range episodes {
		if ep.Peak != nil {
			peaks = append(peaks, ep)
		}
		if ep.Dense != nil {
			dense = append(dense, ep)
		}
		missing += ep.Unbudgeted
	}
	if len(peaks) == 0 {
		return nil
	}
	slices.SortStableFunc(peaks, func(a, b episodePace) int { return cmp.Compare(b.Peak.Chars, a.Peak.Chars) })
	slices.SortStableFunc(dense, func(a, b episodePace) int { return compareDensity(b.Dense, a.Dense) })
	const limit = 8
	lines := []string{fmt.Sprintf("各集字幕最多的场次（按字数列出%d/%d集）", min(limit, len(peaks)), len(peaks))}
	if len(dense) > 0 {
		lines = append(lines, fmt.Sprintf("各集字幕最密的场次（按密度列出%d/%d集，同场合并）。按整场预算计算，需核对实际停留时间。", min(limit, len(dense)), len(dense)))
	}
	if missing > 0 {
		lines = append(lines, fmt.Sprintf("%d个字幕场次未填预算，密度未知", missing))
	}

	// Rank each series independently before merging identical scenes. A short
	// scene may be outside the character ranking, even within its own episode.
	type entry struct {
		number, total int
		scene         *subtitleScene
		rank          string
	}
	var shown []entry
	for i, ep := range dense[:min(limit, len(dense))] {
		shown = append(shown, entry{ep.Number, ep.SubtitleChars, ep.Dense, fmt.Sprintf("密度%d", i+1)})
	}
	for i, ep := range peaks[:min(limit, len(peaks))] {
		rank := fmt.Sprintf("字数%d", i+1)
		if j := slices.IndexFunc(shown, func(e entry) bool { return e.number == ep.Number && e.scene.Scene == ep.Peak.Scene }); j >= 0 {
			shown[j].rank += "、" + rank
		} else {
			shown = append(shown, entry{ep.Number, ep.SubtitleChars, ep.Peak, rank})
		}
	}
	for _, e := range shown {
		s := e.scene
		budget := "场次预算未填"
		if s.BudgetMs > 0 {
			rate := fmt.Sprintf("%.2f", s.Density)
			if s.Density < 0.01 {
				rate = "<0.01"
			}
			budget = fmt.Sprintf("场次预算%d毫秒，字幕%s字/秒", s.BudgetMs, rate)
		}
		lines = append(lines, fmt.Sprintf("【%s】第%d集共%d字，第%d场%d字（单块最长%d字，同场发声%d字，%s）", e.rank, e.number, e.total, s.Scene, s.Chars, s.Longest, s.Spoken, budget))
	}
	if len(peaks) > limit || len(dense) > limit {
		lines = append(lines, "缩小复盘区间可查看其余集")
	}
	return lines
}
