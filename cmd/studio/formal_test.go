package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"story.studio/headless/internal/studio"
)

func TestFormalHTTP(t *testing.T) {
	type M = studio.M
	s := studio.Open(t.TempDir())
	defer s.Close()
	board := demo(s)["data"].(M)["board"].(string)
	var key string
	h := routes(s, "key", "")
	run := func(method, path string, body M, want int) M {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, "http://localhost/v1/"+path, strings.NewReader(string(data)))
		r.Header.Set("Authorization", "Bearer key")
		r.Header.Set("X-Studio-Session", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "private-review") {
			t.Fatal(path, w.Code, w.Body.String())
		}
		if want != 200 {
			return nil
		}
		var out M
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out["data"].(M)
	}
	run("POST", "finalize", M{"target": board}, 405)
	h = editorRoutes(s, "key", "", "", true)
	run("POST", "finalize", M{"target": board, "actor": "human/admin"}, 400)
	run("POST", "finalize", M{"target": "workspace/secret.md"}, 400)
	plan := run("POST", "finalize", M{"target": board}, 200)
	p := plan["plan"].(M)
	r := M{"target": board, "reason": "private-review", "requestId": "formal", "confirm": true, "base": p["base"], "baseHash": p["baseHash"], "expectedFormalVersion": p["expectedFormalVersion"], "previewId": plan["previewId"]}
	run("POST", "finalize", r, 403)
	key = run("POST", "lock", nil, 200)["session"].(string)
	run("POST", "finalize", r, 200)
	run("POST", "finalize", r, 200)
	run("POST", "unlock", nil, 200)
	h = routes(s, "key", "")
	for _, path := range []string{"formal-versions?target=" + board, "catalog?target=" + board + "&includeFormal=true", "objects/" + board + "?formalVersion=1", "history?target=" + board + "&formalVersion=1", "formal-diff?target=" + board + "&from=1", "changes?after=0"} {
		run("GET", path, nil, 200)
	}
	run("GET", "formal-versions?target=workspace%2Fsecret.md", nil, 400)
	run("GET", "catalog?target="+board+"&formalVersion=0", nil, 400)
	run("GET", "history?target="+board+"&formalVersion=1&at=0", nil, 422)
}
