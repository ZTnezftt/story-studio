package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"story.studio/headless/internal/studio"
	"strings"
	"testing"
)

func TestDownloadIsReadOnly(t *testing.T) {
	s := studio.Open(t.TempDir())
	defer s.Close()
	if result := demo(s); result["ok"] != true {
		t.Fatal(result)
	}
	h := appRoutes(s, "editor", "", "download")
	get := func(path, key string, status int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s status %d", path, w.Code)
		}
		return w
	}
	page := get("/export", "", 200)
	if !strings.Contains(page.Body.String(), "导出 ZIP") || strings.Contains(page.Body.String(), "格式测试") {
		t.Fatal("unexpected page contents")
	}
	get("/v1/export", "", 401)
	get("/v1/catalog", "download", 401)
	get("/v1/export?workspace=both", "download", 400)
	get("/v1/export?target=workspace/private.md", "download", 400)
	get("/v1/export?at=0&at=1", "download", 400)
	pre := get("/v1/export?preview=1", "download", 200)
	if strings.Contains(pre.Body.String(), "content") || !strings.Contains(pre.Body.String(), "剧本.fountain") {
		t.Fatal(pre.Body.String())
	}
	w := get("/v1/export?at=4", "download", 200)
	if w.Header().Get("Content-Type") != "application/zip" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(w.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != 2 {
		t.Fatal(err)
	}
	if !bytes.Equal(get("/v1/export", "editor", 200).Body.Bytes(), w.Body.Bytes()) {
		t.Fatal("unexpected content for editor")
	}
	if s.Run(studio.M{"op": "brief"})["commit"] != 4 {
		t.Fatal("export wrote a revision")
	}
}

func TestPackageAndNovelFiles(t *testing.T) {
	p := filepath.Join(t.TempDir(), "work.zip")
	if _, err := savePackage(p, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if _, err := savePackage(p, []byte("second")); err == nil {
		t.Fatal("overwrote previous delivery")
	}
	if b, _ := os.ReadFile(p); string(b) != "first" {
		t.Fatal("changed prior file")
	}
	src := filepath.Join(t.TempDir(), "input.txt")
	raw := "\ufeff引言\r\n\r\n小说原文\r\n"
	if err := os.WriteFile(src, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	arg, _ := json.Marshal(studio.M{"productFile": "../../examples/fixture/novel.json", "novelFile": src})
	req, err := prepare("import", string(arg))
	if err != nil || req["originalText"] != raw || req["novelText"] != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte{255}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare("import", string(arg)); err == nil {
		t.Fatal("lossy import")
	}
}

func TestDownloadChoiceParameters(t *testing.T) {
	ep, b := strings.Repeat("a", 24), strings.Repeat("b", 24)
	raw := "checklist=1&includeAssetNotes=1&novelId=" + b + "&at=5&boardByEpisode=" + url.QueryEscape(`{"`+ep+`":"`+b+`"}`)
	req, err := downloadQuery(raw)
	if err != nil || req["checklist"] != true || req["includeAssetNotes"] != true || req["novelId"] != b || req["boardByEpisode"].(map[string]string)[ep] != b {
		t.Fatal(req, err)
	}
	for _, q := range []string{"checklist=no", "includeAssetNotes=0", "novelId=workspace/p.md", raw + "&novelId=" + b, "boardByEpisode=bad", "boardByEpisode=null", "boardByEpisode=%7B%22a%22:%22b%22%7D", raw + "&checklist=1"} {
		if _, err := downloadQuery(q); err == nil {
			t.Error(q)
		}
	}
	s := studio.Open(t.TempDir())
	defer s.Close()
	if result := demo(s); result["ok"] != true {
		t.Fatal(result)
	}
	request := func(q string) studio.M {
		r := httptest.NewRequest("GET", "/v1/export?preview=1&"+q, nil)
		r.Header.Set("Authorization", "Bearer download")
		w := httptest.NewRecorder()
		appRoutes(s, "editor", "", "download").ServeHTTP(w, r)
		reply, err := studio.Parse(w.Body.Bytes())
		if w.Code != 200 || err != nil {
			t.Fatalf("%d %v", w.Code, err)
		}
		return reply["data"].(studio.M)
	}
	preview := request("checklist=1")
	if preview["novelId"] != nil || preview["includeAssetNotes"] != false || len(preview["files"].([]any)) != 3 {
		t.Fatal(preview)
	}
	novel := preview["sourceNovelId"].(string)
	withNovel := request("at=4&novelId=" + novel + "&includeAssetNotes=1")
	if withNovel["novelId"] != novel || withNovel["includeAssetNotes"] != true || len(withNovel["files"].([]any)) != 3 {
		t.Fatal(withNovel)
	}
	onlyNovel := request("at=4&target=" + novel)
	if onlyNovel["novelId"] != novel || onlyNovel["screenplayTitle"] != nil || len(onlyNovel["files"].([]any)) != 1 {
		t.Fatal(onlyNovel)
	}
	ids, _ := json.Marshal(preview["boardByEpisode"])
	replay := request("checklist=1&target=" + preview["target"].(string) + "&at=4&boardByEpisode=" + url.QueryEscape(string(ids)))
	files, _ := json.Marshal(replay["files"])
	if !strings.Contains(string(files), "核对清单.txt") || len(replay["boardByEpisode"].(studio.M)) != 1 {
		t.Fatal(replay)
	}
}
