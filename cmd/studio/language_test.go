package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"story.studio/headless/internal/studio"
)

func TestStudioQueryHTTP(t *testing.T) {
	type M = studio.M
	s := studio.Open(t.TempDir())
	defer s.Close()
	info := demo(s)
	if info["ok"] != true {
		t.Fatal(info)
	}
	target := info["data"].(M)["lastShot"]
	h := appRoutes(s, "secret", "", "download")
	session := ""
	post := func(token, path string, body M, code int) M {
		t.Helper()
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("POST", "http://localhost/v1/"+path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("X-Studio-Session", session)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("expected %d got %d: %s", code, w.Code, w.Body.String())
		}
		obj, e := studio.Parse(w.Body.Bytes())
		if e != nil {
			t.Fatal(e)
		}
		if code == 200 && path == "query" && (strings.Contains(w.Body.String(), "workspace/") || strings.Contains(w.Body.String(), "creative/") || strings.Contains(w.Body.String(), "notesJSON")) {
			t.Fatalf("private data: %s", w.Body)
		}
		return obj
	}
	read := M{"op": "get", "id": target}
	post("download", "query", read, 401)
	post("", "query", read, 401)
	post("secret", "query", M{"op": "describe"}, 200)
	post("secret", "query", M{"op": "get", "id": "workspace/progress.md"}, 404)
	post("secret", "query", M{"op": "aggregate", "collection": "notes", "metrics": M{"n": M{"count": true}}}, 404)
	for _, q := range []M{
		{"op": "get", "id": target, "at": "work"}, {"op": "find", "collection": "shots", "at": "v1"},
		{"op": "get", "workspace": "both", "id": target}, {"op": "lock"}, {"op": "save", "ops": []any{}},
		{"op": "get", "id": target, "session": "owner"}, {"op": "refs", "target": target},
		{"op": "asset", "action": "why", "name": "box"}, {"op": "help"}, {"op": "serve"},
	} {
		post("secret", "query", q, 400)
	}
	err := post("secret", "query", M{"op": "find", "collection": "shots", "select": []string{"duraton"}}, 422)
	if err["error"].(M)["path"] != "/select/0" {
		t.Fatal(err)
	}
	q := M{"op": "aggregate", "collection": "shots", "metrics": M{"n": M{"count": true}, "ms": M{"sum": "durationMs"}}}
	sum := func(want string) {
		t.Helper()
		out := post("secret", "query", q, 200)
		m := out["data"].(M)["items"].([]any)[0].(M)["metrics"].(M)
		if m["ms"] != json.Number(want) || m["n"] != json.Number("8") {
			t.Fatal(out)
		}
	}
	sum("24000")
	got := post("secret", "query", read, 200)
	edit := M{"op": "update", "id": target, "set": M{"durationMs": 3500}, "ifMatch": got["data"].(M)["ifMatch"]}
	req := M{"op": "save", "ops": []M{edit}, "requestId": "http-save"}
	post("secret", "save", req, 403)
	session = post("secret", "lock", nil, 200)["data"].(M)["session"].(string)
	defer post("secret", "unlock", nil, 200)
	for _, target := range []string{"types/test.json", "workspace/README.md", "studio/meta/project.json"} {
		post("secret", "save", M{"op": "save", "ops": []M{{"op": "update", "id": target}}}, 400)
	}
	req["actor"] = "agent/test"
	post("secret", "save", req, 400)
	delete(req, "actor")
	req["preview"] = true
	post("secret", "save", req, 200)
	sum("24000")
	delete(req, "preview")
	post("secret", "save", req, 200)
	post("secret", "save", req, 200)
	sum("24500")
	req["requestId"] = "stale"
	post("secret", "save", req, 409)
	q["at"] = got["at"]
	sum("24000")
}

func TestStudioOutputOptions(t *testing.T) {
	for _, line := range []string{
		"", "p --raw", "p --compact", "p save --raw", "p demo --format agent",
		"p --with-lock a", "p lock --with-lock a", "p asset audit --with-lock a", "p read --with-lock a",
		"p save --with-lock", "p save --with-lock a --with-lock b", "p save --with-lock --compact",
		"p serve --json-out file", "p save --format", "p save --format text",
		"p save --format agent --format json", "p get --compact --format agent",
		"p read --raw --raw", "p read --raw --format json", "p --full-out x",
		"p save --full-out x", "p save --json-out x --full-out y --compact",
		"p save --json-out --format", "p save --unknown", "p save {} extra",
	} {
		if _, _, err := parseOutput(strings.Fields(line)); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
	for _, line := range []string{
		"p save --with-lock agent/test", "p import @file --with-lock agent/test --compact --full-out dir/",
		"p submit {} --format agent --with-lock agent/test --json-out dir/", "p --json-out file", "p --format agent --json-out file", "p get {} --json-out file --format agent",
		"p read --raw", "p read --compact --full-out file", "p lock {} --raw", "p get {} --format json",
	} {
		if _, _, err := parseOutput(strings.Fields(line)); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
}
