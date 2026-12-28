package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"story.studio/headless/internal/studio"
	"strings"
	"testing"
)

func withHash(body, hash string) string {
	b, _ := studio.Parse([]byte(body))
	return strings.Replace(body, b["baseHash"].(string), hash, 1)
}
func TestPublicHTTP(t *testing.T) {
	dir := t.TempDir()
	s := studio.Open(dir)
	defer s.Close()
	if result := demo(s); result["ok"] != true {
		t.Fatal(result)
	}
	seed, err := prepare("submit", "@../../examples/assets/seed.json")
	if err != nil {
		t.Fatal(err)
	}
	if out := submitTest(s, seed); out["ok"] != true {
		t.Fatal(out)
	}
	h := routes(s, "test-token", "")
	var key string
	check := func(method, path, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost/v1/"+path, strings.NewReader(body))
		if body != "anonymous" {
			r.Header.Set("Authorization", "Bearer test-token")
		}
		r.Header.Set("X-Studio-Session", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("expected %d got %d %s", want, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "表演建议") || strings.Contains(w.Body.String(), "workspace/") {
			t.Fatal("internal note leaked")
		}
		return w.Body.String()
	}
	check("GET", "assets", "anonymous", 401)
	check("GET", "objects/workspace/notes/opening.md", "", 404)
	check("GET", "types", "", 200)
	check("GET", "changes?after=0", "", 200)
	check("GET", "assets?type=location&field=exterior&value=true", "", 200)
	path := "assets/prop/mallet"
	check("GET", path+"/refs", "", 200)
	claim, _ := studio.Parse([]byte(check("POST", "lock", "", 200)))
	key = claim["data"].(studio.M)["session"].(string)
	getHash := func() string {
		res, _ := studio.Parse([]byte(check("GET", path, "", 200)))
		return res["data"].(studio.M)["hash"].(string)
	}
	bad := `{"baseHash":"` + getHash() + `","requestId":"x","base":1,"data":{"name":"f","quantity":"bad","continuity":"k"}}`
	check("PUT", path, bad, 422)
	update := `{"baseHash":"` + getHash() + `","requestId":"ui-1","base":1,"data":{"name":"棒槌","quantity":2,"continuity":"双份"}}`
	reply := check("PUT", path, update, 200)
	if reply != check("PUT", path, update, 200) {
		t.Fatal("retry produced new receipt")
	}
	check("PUT", path, strings.Replace(update, "ui-1", "ui-2", 1), 409)
	file := filepath.Join(dir, path+".json")
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), "双份") {
		t.Fatal("UI write not projected")
	}
	if e := os.WriteFile(file, []byte("unparsed"), 0644); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(check("GET", path, "", 200), "双份") {
		t.Fatal("GET used dirty disk data")
	}
	check("PUT", path, strings.NewReplacer("ui-1", "ui-3", `"base":1`, `"base":2`).Replace(withHash(update, getHash())), 409)
	check("POST", "release", "{}", 405)
}
