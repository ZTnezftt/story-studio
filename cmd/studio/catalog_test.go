package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"story.studio/headless/internal/studio"
)

func TestPublicContentContract(t *testing.T) {
	type M = studio.M
	s := studio.Open(t.TempDir())
	defer s.Close()
	seed := demo(s)
	if seed["ok"] != true {
		t.Fatal(seed)
	}
	ids := seed["data"].(M)
	shot, board := ids["lastShot"].(string), ids["board"].(string)
	assets, err := prepare("submit", "@../../examples/assets/seed.json")
	if err != nil {
		t.Fatal(err)
	}
	if out := submitTest(s, assets); out["ok"] != true {
		t.Fatal(out)
	}
	h := routes(s, "s", "")
	get := func(path string, want int) M {
		t.Helper()
		r := httptest.NewRequest("GET", "http://localhost/v1/"+path, nil)
		if want != 401 {
			r.Header.Set("Authorization", "Bearer s")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != want || strings.Contains(body, "workspace/") || strings.Contains(body, "表演建议") || strings.Contains(body, "hidden-reason") || strings.Contains(body, "hidden-request") {
			t.Fatalf("GET %s = %d %s", path, w.Code, body)
		}
		var out M
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if want == 200 {
			return out["data"].(M)
		}
		return out
	}
	get("catalog", 401)
	row := func(out M) M { return out["items"].([]any)[0].(M) }
	roots := get("catalog?limit=2", 200)
	if roots["nextOffset"] != float64(2) || roots["at"] != float64(5) {
		t.Fatal(roots)
	}
	shots := get("catalog?parent="+board+"&limit=1&offset=7", 200)
	if row(shots)["id"] != shot || row(shots)["type"] != "shot" {
		t.Fatal(shots)
	}
	if row(get("catalog?type=prop", 200))["data"].(M)["name"] != "棒槌" {
		t.Fatal("custom schema not projected")
	}
	if get("schema?format=storyboard%2F1", 200)["type"] != "object" {
		t.Fatal("schema not exposed")
	}
	update := submitTest(s, M{"op": "submit", "requestId": "hidden-request", "actor": "agent/editor", "reason": "hidden-reason", "mode": "edit", "edits": []M{{"target": shot, "base": 1, "set": M{"visual": "第二版"}}}})
	if update["ok"] != true {
		t.Fatal(update)
	}
	if row(get("history?scope=tree&after=5&target="+board, 200))["id"] != shot {
		t.Fatal("missing shot history")
	}
	if row(get("catalog?target="+shot+"&version=1", 200))["version"] != float64(1) {
		t.Fatal("wrong revision")
	}
	if get("objects/"+shot+"?version=1", 200)["object"].(M)["version"] != float64(1) {
		t.Fatal("wrong revision")
	}
	if get("assets/prop/mallet?version=1", 200)["version"] != float64(1) {
		t.Fatal("wrong asset revision")
	}
	delta := get("diff?target="+shot+"&from=1&to=2", 200)
	if delta["after"].(M)["fields"].(M)["visual"] != "第二版" {
		t.Fatal(delta)
	}
	get("refs?target="+shot+"&version=1", 200)
	prop := url.QueryEscape("assets/prop/mallet.json")
	get("refs?target="+prop, 200)
	get("history?target="+prop, 200)
	get("diff?target="+prop+"&from=1&to=1", 200)
	for _, endpoint := range []string{"catalog", "refs", "history", "diff"} {
		get(fmt.Sprintf("%s?target=workspace%%2Fnotes%%2Fopening.md", endpoint), 400)
		get(endpoint+"?workspace=both", 400)
	}
	for _, query := range []string{"catalog?limit=1&limit=2", "catalog?offset=-1", "catalog?parent=media%2Ffoo", "catalog?version=0", "catalog?op=submit", "history?at=x", "diff?target=" + shot + "&from=1", "catalog?from+to=1"} {
		get(query, 400)
	}
	get("history?target="+shot+"&at=1", 404)
	get("catalog?target="+shot+"&version=999", 404)
	get("catalog?parent="+shot+"&target="+shot, 422)
	get("catalog?limit=1001", 422)
	get("schema?format=unknown", 422)
	if s.Run(M{"op": "overview"})["commit"] != 6 {
		t.Fatal("a GET mutated the project")
	}
}
