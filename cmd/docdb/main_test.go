package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"story.studio/headless/third_party/docdb"
)

func request(t *testing.T, dir, token string, all bool, want string, args ...string) docdb.Doc {
	t.Helper()
	result, err := run(dir, "public", "", token, all, args)
	if want != "" {
		if err == nil || failure(err)["code"] != want {
			t.Fatalf("%s: expected %s, got %v", args[0], want, err)
		}
		return nil
	}
	if err != nil {
		t.Fatalf("%s: %v", args[0], err)
	}
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var value docdb.Doc
	if err = json.Unmarshal(b, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
func TestSessionCommands(t *testing.T) {
	dir := t.TempDir()
	request(t, dir, "", false, "", "demo")
	for _, name := range []string{"session", "save", "revision", "history", "versions", "commit", "recover", "repair-config", "restore", "review"} {
		request(t, dir, "", false, "error", name)
	}
	for _, args := range [][]string{{"session"}, {"session", "unknown"}, {"session", "status", "{}"}, {"session", "release", "{}"}, {"session", "acquire", "{}", "{}"}} {
		request(t, dir, "", true, "error", args...)
	}
	for _, bad := range []string{"null", `{"ttlSeconds":0}`, `{"ttlSeconds":null}`, `{"ttlSeconds":86401}`, `{"ttlSeconds":1.5}`, `{"x":10}`, `{"ttlSeconds":2,"ttlSeconds":3}`} {
		request(t, dir, "", true, "error", "session", "acquire", bad)
	}
	for _, verb := range []string{"renew", "release"} {
		request(t, dir, "", true, "invalid_session", "session", verb)
	}
	val := request(t, dir, "", true, "", "session", "acquire", `{"ttlSeconds":45}`)
	key := val["sessionToken"].(string)
	if val["ttlSeconds"] != float64(45) {
		t.Fatal("unexpected session ttl")
	}
	request(t, dir, key, true, "error", "session", "acquire")
	state := request(t, dir, "", true, "", "session", "status")
	if state["active"] != true || state["sessionToken"] != nil {
		t.Fatal("unexpected public session metadata")
	}
	get := request(t, dir, "", false, "", "get", "e4m16")
	rev := request(t, dir, "", true, "", "revision", "storyboard/04.json")
	if get["revision"] != rev["revision"] {
		t.Fatal("inconsistent revisions")
	}
	change := `{"op":"update","id":"e4m16","ifMatch":"` + get["revision"].(string) + `","$set":{"action":"在橱窗前停下"}}`
	request(t, dir, "", true, "busy", "save", change)
	request(t, dir, "expired", true, "invalid_session", "save", change)
	request(t, dir, key, true, "conflict", "save", `{"op":"delete","id":"p37"}`)
	request(t, dir, key, true, "", "save", change)
	request(t, dir, key, true, "", "session", "renew", "{}")
	request(t, dir, key, true, "conflict", "save", change)
	review := request(t, dir, "", true, "", "review")
	request(t, dir, "", true, "busy", "commit", review["token"].(string), "blocked")
	request(t, dir, key, true, "", "commit", review["token"].(string), "v2")
	direct := request(t, dir, "", true, "", "history", "board-04")
	group := request(t, dir, "", true, "", "history", "board-04", `{"subtree":true,"limit":1}`)
	if direct["total"] != float64(1) || group["total"] != float64(2) || group["hasMore"] != true {
		t.Fatal("wrong history totals")
	}
	request(t, dir, "", true, "error", "versions", `{"subtree":true}`)
	request(t, dir, "", true, "error", "history", "board-04", `{"typo":true}`)
	request(t, dir, "", true, "error", "history")
	request(t, dir, "", true, "error", "revision")
	request(t, dir, key, true, "", "session", "release")
	request(t, dir, key, true, "invalid_session", "session", "release")
	request(t, dir, key, true, "invalid_session", "recover")
	request(t, dir, "", true, "", "recover")
}
func TestScopeAndReadDispatch(t *testing.T) {
	dir := t.TempDir()
	if got := callCLI(t, dir, 0, "help"); got != help {
		t.Fatal("help must work before initialization")
	}
	if request(t, dir, "", false, "", "version")["version"] != version {
		t.Fatal("version")
	}
	request(t, dir, "", false, "", "demo")
	stats := request(t, dir, "", true, "", "stats", `{"limit":1}`)
	if len(stats["collections"].(map[string]any)) != 1 || stats["hasMore"] != true {
		t.Fatalf("stats ignored pagination: %v", stats)
	}
	for _, args := range [][]string{
		{"stats"}, {"query", `{"$search":"柜门","limit":2}`}, {"context", "p38", "1", "text"},
		{"context", "p38", `{"radius":1}`}, {"search", "柜门", "shots"}, {"refs", "p38", `{"depth":2}`},
		{"basis", "e4b16", "p38"}, {"diff", "{}"}, {"diff-fields", `{"id":"p38"}`},
	} {
		request(t, dir, "", false, "", args...)
	}
	for _, args := range [][]string{
		{"versions", `{"limit":1}`}, {"status", "full"}, {"status", `{"limit":1}`}, {"check"}, {"refresh", "novel/01.json"},
		{"rebuild"}, {"raw", "docdb.json"}, {"raw", "novel/01.json"}, {"diff"},
		{"restore", `{"version":"v1","id":"p38"}`},
		{"restore-fields", "p38", `{"version":"v1","id":"p38"}`},
	} {
		request(t, dir, "", true, "", args...)
	}
	if _, e := run(dir, "public", "v1", "", false, []string{"get", "p38"}); e != nil {
		t.Fatal(e)
	}
	if _, e := run(dir, "public", "v1", "", true, []string{"session", "acquire"}); e == nil {
		t.Fatal("historical mutation accepted")
	}
	if _, e := run(dir, "public", "", "", false, []string{"get", "note-1"}); !errors.Is(e, docdb.ErrNotFound) {
		t.Fatal(e)
	}
	for _, q := range []string{"session", "revision", "subtree", "ifMatch"} {
		if !strings.Contains(help, q) {
			t.Fatal(q)
		}
	}
}

func TestExplicitScopeConflictsWithAll(t *testing.T) {
	for _, args := range [][]string{
		{"--scope", "public", "--all", "version"},
		{"--all", "--scope=public", "version"},
		{"--scope=internal", "--all", "version"},
		{"--scope=", "--all", "version"},
	} {
		if code := cli(args); code != 2 {
			t.Errorf("cli(%q) = %d, want usage error", args, code)
		}
	}
}
