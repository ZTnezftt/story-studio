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
