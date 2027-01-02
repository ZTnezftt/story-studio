package skill

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// Inject failures at the Store boundary. A bad preview must not submit.
// After a successful submit both the historical and live reads must match.
func TestDraftProof(t *testing.T) {
	for _, tc := range []struct {
		fault, want string
		submits     int
	}{
		{"preview", "预览内容", 0}, {"read", "回读与本次请求不符", 1}, {"current", "核对现行稿", 1}, {"", "", 1},
	} {
		t.Run("save-"+tc.fault, func(t *testing.T) {
			dir := t.TempDir()
			path := draftPath(1)
			spec := M{"number": 1, "project": "test", "config": "workspace/config", "plan": "workspace/plan"}
			ep := M{"key": "e1", "scenes": []M{{"key": "s1", "blocks": []M{{"key": "b1", "kind": "sound", "text": "咔嗒"}}}}}
			submitted, reads := 0, 0
			var written string
			m := manager{func(op string, r M) (M, error) {
				var d M
				switch op {
				case "episode-context":
					cur := M{"id": path, "missing": true}
					if submitted > 0 {
						cur = M{"id": path, "version": 1, "commit": 2, "creativeBasis": M{}}
					}
					d = M{"at": 1 + submitted, "current": cur, "project": "test", "config": M{"id": spec["config"], "text": "配置"}, "plan": M{"id": spec["plan"], "text": "计划"}}
				case "read":
					target := r["target"]
					hash, text, commit := "saved", "计划", 1
					if target == path {
						reads++
						text, commit = written, 2
						if tc.fault == "read" && r["at"] != nil {
							text = strings.ReplaceAll(text, "咔嗒", "咔哒")
						}
						if tc.fault == "current" && r["at"] == nil {
							hash = "newer"
						}
					}
					d = M{"hash": hash, "object": M{"id": target, "root": target, "kind": "note", "version": 1, "commit": commit, "fields": M{"text": text}}}
				case "preview", "submit":
					summary := M{"status": "notesOnly", "objectCount": 1}
					row := M{"id": path, "protected": false, "version": 1}
					body := object(one(r, "edits"), "set")
					if op == "preview" {
						row["before"], row["after"] = M{}, body
						if tc.fault == "preview" {
							row["after"] = M{"text": body["text"], "refs": []M{{"target": "elsewhere"}}}
						}
						d = M{"summary": summary, "preview": true, "changes": 1, "plan": M{"written": []M{row}}}
					} else {
						submitted++
						written = str(body, "text")
						summary["requestId"] = "save"
						d = M{"written": []M{row}, "summary": summary}
					}
				default:
					t.Fatal("unexpected operation", op)
				}
				return M{"ok": true, "data": d, "commit": 1 + submitted}, nil
			}}
			card := m.inputs(bookInput{}, spec, nil).card
			files := []string{filepath.Join(dir, "context"), filepath.Join(dir, "episode")}
			for i, v := range []M{card, ep} {
				if err := writeJSON(files[i], v); err != nil {
					t.Fatal(err)
				}
			}
			defer func() {
				v := recover()
				if (tc.want == "" && v != nil) || (tc.want != "" && !strings.Contains(fmt.Sprint(v), tc.want)) || submitted != tc.submits || tc.want == "" && reads != 2 {
					t.Fatalf("submits=%d reads=%d error=%v", submitted, reads, v)
				}
			}()
			m.save(episodeOptions{positional: files, id: "save"})
		})
	}
}

func TestContextLimits(t *testing.T) {
	var scenes, notes []M
	for i := 1; i <= 3; i++ {
		scenes = append(scenes, M{"location": fmt.Sprintf("地点%d", i), "blocks": []M{{"kind": "action", "text": "走。"}}})
	}
	ending := render(M{"scenes": scenes}, false, true)
	if strings.Contains(ending, "地点1") || !strings.Contains(ending, "地点2") || !strings.Contains(ending, "地点3") {
		t.Fatal(ending)
	}
	text := strings.Repeat("无关长句", 2500)
	for i := 0; i < 100; i++ {
		notes = append(notes, M{"id": fmt.Sprintf("workspace/%d.md", i), "text": text})
	}
	hints := strings.Join(alerts(M{"noteCount": 100, "notes": notes}, M{"workspace/0.md": true}), "\n")
	if !strings.Contains(hints, "8/100") || !strings.Contains(hints, "未列完") || !strings.Contains(hints, "truncated") || strings.Count(hints, "无关长句") != 7*30 || notes[0]["text"] != text {
		t.Fatal("incorrect note excerpt")
	}
}

func TestDraftPacePages(t *testing.T) {
	// Deliberately reverse the rows, paginate, and cross the 100-id boundary.
	var calls int
	var omit, invalid int
	m := manager{func(op string, r M) (M, error) {
		if op != "find" || r["at"] != 501 {
			t.Fatalf("unexpected read: %s %v", op, r)
		}
		calls++
		ids := texts(object(object(r, "where"), "id")["in"])
		page := M{}
		if len(ids) == 100 {
			if r["cursor"] == nil {
				ids = ids[50:]
				page["next"] = "more"
			} else {
				ids = ids[:50]
			}
		}
		var items []M
		for i := len(ids) - 1; i >= 0; i-- {
			id := ids[i]
			if id == draftPath(omit) {
				continue
			}
			line := "走。"
			if id == draftPath(104) {
				line = "快走！"
			}
			text := fmt.Sprintf(`{"episode":{"scenes":[{"blocks":[{"kind":"dialogue","text":%q},{"kind":"subtitle","text":"站台"}]},{"blocks":[{"kind":"subtitle","text":"北门"}]}]}}`, line)
			if id == draftPath(invalid) {
				text = "{}"
			}
			items = append(items, M{"id": id, "text": text})
		}
		page["items"] = items
		return M{"ok": true, "data": page}, nil
	}}
	omit, invalid = 1, 2 // outside the requested interval
	w := m.window(4, 104, 501)
	summary := windowSummary(w)
	got := w["episodes"].([]episodePace)
	if calls != 3 || len(got) != 101 || got[0].Number != 4 || got[100].SpokenChars != 2 ||
		!strings.Contains(summary, "最低第4集，最高第104集") ||
		!strings.Contains(summary, "列出8/101集") || strings.Count(summary, "第1场2字") != 8 ||
		!strings.Contains(summary, "第11集共4字") || strings.Contains(summary, "第12集共") {
		t.Fatal(summary)
	}
	omit, invalid = 52, 103
	w = m.window(4, 104, 501)
	summary = windowSummary(w)
	if !strings.Contains(summary, "无法核实第52、103集") || has(w, "episodes") || has(w, "meanChars") || strings.Contains(summary, "已存试读") {
		t.Fatal(summary)
	}
}

func TestDraftPaceChangedText(t *testing.T) {
	ep := M{"scenes": []M{{"key": "room", "blocks": []M{{"kind": "subtitle", "text": "本站"}}}}}
	hash := trialFingerprint(ep)
	plan := M{"trial": M{"episodeHash": hash, "trialMs": 60000}, "budget": M{"episodeHash": hash, "sceneMs": M{"room": 4200}}}
	body := M{"episode": ep, "planning": plan}
	row, ok := paceInDraft(1, encode(body))
	if !ok || row.TrialMs != 60000 || row.Peak.BudgetMs != 4200 {
		t.Fatal(row)
	}
	ep["title"] = "新标题"
	row, ok = paceInDraft(1, encode(body))
	if !ok || row.TrialMs != 0 || row.Peak.BudgetMs != 0 || row.Dense != nil || row.Unbudgeted != 1 || row.SubtitleChars != 2 {
		t.Fatal(row)
	}
}

func TestSubtitleRankings(t *testing.T) {
	// Eight long scenes can push both short scenes off the raw character list.
	var episodes []episodePace
	for n := 1; n <= 8; n++ {
		ep := M{"scenes": []M{{"key": "a", "blocks": []M{{"kind": "subtitle", "text": strings.Repeat("甲", 32)}}}}}
		episodes = append(episodes, observeEpisode(n, ep, timing{scenes: M{"a": 45000}}, nil))
	}
	ep := M{"scenes": []M{
		{"key": "a", "cast": []string{"甲", "乙"}, "blocks": []M{
			{"kind": "subtitle", "text": strings.Repeat("长", 15)}, {"kind": "subtitle", "text": strings.Repeat("场", 15)},
			{"kind": "dialogue", "text": strings.Repeat("说", 80)}}},
		{"key": "b", "cast": []string{"乙", "丙"}, "blocks": []M{
			{"kind": "subtitle", "text": strings.Repeat("短", 24)}, {"kind": "narration", "text": strings.Repeat("说", 20)}}},
		{"key": "c", "cast": []string{}, "blocks": []M{{"kind": "subtitle", "text": "字幕"}}},
		{"key": "d", "blocks": []M{{"kind": "action", "text": "转身"}}},
	}}
	row := observeEpisode(9, ep, timing{scenes: M{"a": 45000, "b": 6000, "c": 500}}, nil)
	if row.Peak.Scene != 1 || row.Peak.Longest != 15 || row.Dense.Scene != 2 || row.Dense.Density != 4 || row.Dense.Spoken != 20 ||
		strings.Join(row.Cast, ",") != "甲,乙,丙" || numbers(row.MissingCast) != "4" {
		t.Fatal(row)
	}
	ep10 := M{"scenes": []M{{"key": "s", "blocks": []M{{"kind": "subtitle", "text": strings.Repeat("车", 20)}}}}}
	episodes = append(episodes, row, observeEpisode(10, ep10, timing{scenes: M{"s": 8000}}, nil))
	out := strings.Join(screenSummary(episodes), "\n")
	for _, part := range []string{"按字数列出8/10集", "按密度列出8/10集", "【密度1】第9集共56字，第2场24字", "字幕4.00字/秒", "【密度2】第10集共20字", "字幕2.50字/秒", "【字数8】第8集", "缩小复盘区间"} {
		if !strings.Contains(out, part) {
			t.Fatalf("missing %s: %s", part, out)
		}
	}
	if strings.Count(out, "第1集共32字") != 1 {
		t.Fatal(out)
	}
	partial := observeEpisode(9, ep, timing{scenes: M{"b": 6000}}, nil)
	if partial.Peak.Scene != 1 || partial.Peak.BudgetMs != 0 || partial.Dense.Scene != 2 || partial.Unbudgeted != 2 {
		t.Fatal(partial)
	}
	// Ratios with identical rounded display and products larger than MaxInt.
	if compareDensity(&subtitleScene{Chars: 4096, BudgetMs: maxMillis - 1}, &subtitleScene{Chars: 4096, BudgetMs: maxMillis}) <= 0 {
		t.Fatal("lost precision ordering close rates")
	}
}

func TestReviewSourceIdentity(t *testing.T) {
	w := M{}
	one := sourceUse{"p1", "book1-para"}
	other := sourceUse{"p1", "book2-para"}
	rows := []episodePace{{Number: 8, sources: []sourceUse{one, one}}, {Number: 3, sources: []sourceUse{other}}}
	attachEpisodes(w, rows)
	if has(w, "reusedSources") {
		t.Fatal(w)
	}
	attachEpisodes(w, append(rows, episodePace{Number: 1, sources: []sourceUse{one}}))
	if !eq(w["reusedSources"], []reusedSource{{"p1", []int{8, 1}}}) {
		t.Fatal(w)
	}
}

func TestParagraphPositionInExcerpt(t *testing.T) {
	book := bookInput{selection: selection{
		positions: map[string]int{"p2": 2, "p158": 156},
		product: M{"chapters": []M{{"key": "part", "paragraphs": []M{
			{"key": "p2", "text": "门口"}, {"key": "p158", "text": "站台"},
		}}}},
	}}
	text := excerpt(book)
	if !strings.Contains(text, "\np2 门口\n第156段 p158 站台") {
		t.Fatal(text)
	}
}
