package studio

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"strings"
	"testing"
)

func delivered(t *testing.T, s *Store, opts M) map[string]string {
	t.Helper()
	opts["op"] = "export"
	opts["format"] = "zip"
	reply := s.Run(opts)
	if reply["ok"] != true {
		t.Fatal(reply["error"])
	}
	data := reply["data"].(M)
	buf := data["content"].([]byte)
	z, err := zip.NewReader(bytes.NewReader(buf), int64(len(buf)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		files[f.Name] = string(b)
	}
	if len(z.File) != len(files) {
		t.Fatal("duplicate files")
	}
	return files
}

func TestDeliveryPreservesRawNovel(t *testing.T) {
	s := project(t)
	raw := "\ufeff作者行\r\n\r\n   雪落下。\r\n\n 门开了。  \n"
	novel := M{"format": "novel/1", "title": "雪", "chapters": []M{{"key": "c", "paragraphs": []M{{"key": "p", "text": "雪落下。"}, {"key": "q", "text": "门开了。"}}}}}
	bad(t, s, "INVALID_REQUEST", "import", M{"product": novel, "originalText": "另一份原文"})
	r := call(t, s, "import", M{"product": novel, "originalText": raw})
	key := r["keys"].(M)["q"].(string)
	call(t, s, "submit", edit(key, 1, "text", "雪停了。"))
	if call(t, s, "original", M{"target": r["id"]})["content"] != raw {
		t.Fatal("original changed after edit")
	}
	files := delivered(t, s, M{})
	if len(files) != 1 || files["01-小说原文.txt"] != raw {
		t.Fatal("changed source bytes")
	}
	rawStore := project(t)
	call(t, rawStore, "submit", M{"novelText": raw, "title": "雪"})
	if delivered(t, rawStore, M{})["01-小说原文.txt"] != raw {
		t.Fatal("raw submit changed")
	}
	jsonStore := project(t)
	call(t, jsonStore, "import", M{"product": novel})
	if !strings.Contains(delivered(t, jsonStore, M{})["01-小说正文（结构化导入版）.txt"], "门开了。") {
		t.Fatal("missing structural fallback")
	}
	putFile(t, jsonStore, "source/原著.txt", raw)
	call(t, jsonStore, "sync", M{"paths": []string{"source/原著.txt"}, "confirm": true})
	if delivered(t, jsonStore, M{})["01-小说原文.txt"] != raw {
		t.Fatal("verified original missing")
	}
	putFile(t, jsonStore, "source/原著.txt", raw+"another")
	bad(t, jsonStore, "FILE_CONFLICT", "export", M{"format": "zip"})
}

func TestDeliveryUsesSinglePictureAndPinnedDialogue(t *testing.T) {
	s := project(t)
	raw := "原稿\r\n\r\n一切发生在冬天。\n"
	book := call(t, s, "import", M{"novelText": raw, "title": "雪"})
	script := M{"format": "screenplay/1", "title": "寒夜", "episodes": []M{
		{"key": "e1", "title": "开门", "scenes": []M{{"key": "s1", "location": "门口", "setting": "外景", "time": "夜", "cast": []string{"林诚"}, "blocks": []M{{"key": "b1", "kind": "dialogue", "speaker": "林诚", "delivery": "画外", "tone": "小声", "text": "你冷吗？"}}}}},
		{"key": "e2", "title": "关门", "scenes": []M{{"key": "s2", "location": "屋里", "setting": "内景", "time": "日", "cast": []string{}, "blocks": []M{{"key": "b2", "kind": "action", "text": "空镜。"}}}}},
	}}
	r := call(t, s, "submit", M{"product": script, "basis": call(t, s, "checkout", M{"target": book["id"]})["basis"]})
	keys := r["keys"].(M)
	basis := call(t, s, "checkout", M{"target": keys["e1"]})["basis"]
	shot := M{"scene": "s1", "key": "m", "start": "他开门", "action": "递披风", "end": "合门", "durationMs": 2550, "audio": []M{{"use": "b1", "span": []int{0, 2}}, {"text": "风声"}}, "subtitles": []M{{"text": "半小时前"}}, "extra": M{"continuity": M{"in": M{"披风": "肩上"}, "out": M{"披风": "手中"}}}}
	board := M{"format": "storyboard/1", "shots": []M{shot}}
	shot["visual"] = "另一个版本"
	bad(t, s, "INVALID_FORMAT", "submit", M{"basis": basis, "product": board})
	delete(shot, "visual")
	// Submit the later episode first. The file follows screenplay order.
	call(t, s, "submit", M{"basis": call(t, s, "checkout", M{"target": keys["e2"]})["basis"], "product": M{"format": "storyboard/1", "shots": []M{{"scene": "s2", "visual": "留白", "durationMs": 900}}}})
	created := call(t, s, "submit", M{"product": board, "basis": basis})
	id := created["keys"].(M)["m"].(string)
	bad(t, s, "INVALID_FORMAT", "submit", edit(id, 1, "visual", "无效覆盖"))
	change := call(t, s, "submit", edit(id, 1, "action", "他收回手"))
	if as[[]M](change["written"])[0]["warning"] == nil {
		t.Fatal("no continuity review hint")
	}
	call(t, s, "submit", edit(keys["b1"].(string), 1, "text", "新对白。"))
	call(t, s, "submit", edit("workspace/private.md", 0, "text", "笔记内容"))
	preview := call(t, s, "export", M{"preview": true})
	warnings := strings.Join(as[[]string](preview["warnings"]), "\n")
	if preview["content"] != nil || integer(preview, "shots") != 2 || integer(preview, "episodes") != 2 ||
		!strings.Contains(warnings, "分镜仍按原依据呈现") || !strings.Contains(warnings, "未单独标明起落幅") || strings.Count(warnings, "覆盖需要核对") != 2 {
		t.Fatal(preview)
	}
	want := []M{{"episode": 1, "issue": "gap", "key": "b1", "shots": []int{1}, "span": []int{2, 4}}, {"episode": 2, "issue": "unused", "key": "b2"}}
	if enc(preview["coverageIssues"]) != enc(want) {
		t.Fatal(preview["coverageIssues"])
	}
	files := delivered(t, s, M{})
	if len(files) != 3 || files["01-小说原文.txt"] != raw || strings.Contains(enc(files), "笔记内容") {
		t.Fatal("file selection")
	}
	ft := files["02-剧本.fountain"]
	for _, want := range []string{"EXT. 门口 - 夜 #1-1#", "@林诚 (画外)\n(小声)\n新对白。", "INT. 屋里 - 日 #2-1#"} {
		if !strings.Contains(ft, want) {
			t.Fatal(ft)
		}
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(files["03-分镜.csv"], "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 3 || len(rows[0]) != 19 || rows[1][8] != "2.55" || rows[1][13] != "他收回手" || !strings.Contains(rows[1][15], "你冷\n【声音】风声") || rows[1][16] != "半小时前" || rows[1][18] != "披风＝手中" || rows[2][0] != "2" || rows[2][6] != "0" || rows[2][13] != "留白" {
		t.Fatal(rows, err)
	}
	for _, format := range []string{"md", "csv"} {
		text := str(call(t, s, "export", M{"target": created["id"], "format": format}), "content")
		if !strings.Contains(text, "他开门 → 他收回手 → 合门") || strings.Contains(text, "递披风") {
			t.Fatal(text)
		}
	}
	if read(t, s, id).Fields["visual"] != nil {
		t.Fatal("duplicate visual")
	}
	if len(as[[]M](call(t, s, "search", M{"q": "他收回手"})["items"])) != 1 {
		t.Fatal("search lost shot")
	}
	call(t, s, "submit", M{"product": board, "basis": call(t, s, "checkout", M{"target": keys["e1"]})["basis"]})
	bad(t, s, "AMBIGUOUS", "export", M{"format": "zip"})
	if len(delivered(t, s, M{"at": preview["at"]})) != 3 {
		t.Fatal("snapshot not pinned")
	}
}

func TestOldPictures(t *testing.T) {
	makeOld := func() M {
		return M{"visual": "开 → 走 → 关", "extra": M{"start": "开", "action": "走", "end": "关", "purpose": "测试"}}
	}
	f := makeOld()
	normalizeShot(f, nil, nil)
	if f["visual"] != nil || str(f, "action") != "走" || len(f["extra"].(M)) != 1 {
		t.Fatal(f)
	}
	f = makeOld()
	f["action"] = "回头"
	normalizeShot(f, makeOld(), M{"action": "回头"})
	if f["visual"] != nil || visualText(f) != "开 → 回头 → 关" {
		t.Fatal(f)
	}
	f = makeOld()
	f["visual"] = "门没开"
	normalizeShot(f, makeOld(), M{"visual": "门没开"})
	if len(f["extra"].(M)) != 1 || visualText(f) != "门没开" {
		t.Fatal(f)
	}
	if safeCell("   =1+2") != "'   =1+2" {
		t.Fatal("formula")
	}
}
