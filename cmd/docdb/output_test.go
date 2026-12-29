package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func callCLI(t *testing.T, dir string, want int, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliIO(append([]string{"-C", dir}, args...), &stdout, &stderr)
	if code != want || want == 0 && stderr.Len() > 0 || want != 0 && stdout.Len() > 0 {
		t.Fatalf("unexpected response %v: %d %s %s", args, code, stdout.String(), stderr.String())
	}
	if want != 0 {
		return stderr.String()
	}
	return stdout.String()
}

func TestOutputModes(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "project")
	callCLI(t, p, 0, "demo")
	for i, args := range [][]string{
		{"query", `{"collection":"paragraphs","fields":["text"],"limit":2}`},
		{"get", "p38"}, {"context", "p38", "1", "text"}, {"search", "柜门"}, {"refs", "p38", `{"depth":2}`},
		{"basis", "e4b16", "p38"}, {"--at", "v1", "get", "p38"}, {"diff"}, {"--all", "versions"},
		{"--all", "history", "e4m16"}, {"--all", "restore", `{"version":"v1","id":"p38"}`},
	} {
		want := callCLI(t, p, 0, args...)
		if !json.Valid([]byte(want)) {
			t.Fatal(want)
		}
		save := filepath.Join(d, "result-"+string(rune('a'+i)))
		got := callCLI(t, p, 0, append(args, "--format=agent", "--json-out", save)...)
		content, err := os.ReadFile(save)
		if err != nil || string(content) != want || !strings.HasPrefix(got, "<") {
			t.Fatalf("unexpected output %s / %s %v", got, content, err)
		}
		if info, _ := os.Stat(save); info.Mode().Perm()&0077 != 0 {
			t.Fatal("insecure sidecar")
		}
		if i == 0 {
			var page struct{ Next string }
			if json.Unmarshal(content, &page) != nil || page.Next == "" || !strings.Contains(got, page.Next) {
				t.Fatal(got)
			}
			last := callCLI(t, p, 0, "query", `{"format":"agent","collection":"paragraphs","fields":["text"],"limit":2,"cursor":"`+page.Next+`"}`)
			if !strings.Contains(last, "[p39]") || strings.Contains(last, "[p38]") {
				t.Fatal(last)
			}
		}
	}
	if got := callCLI(t, p, 1, "--format", "agent", "get", "note-1"); !strings.Contains(got, `<error code="not_found">`) {
		t.Fatal(got)
	}
	if got := callCLI(t, p, 0, "--format", "agent", "--at", "v1", "get", "p38"); !strings.Contains(got, `at="v1"`) {
		t.Fatal(got)
	}
	if got := callCLI(t, p, 1, "query", `{"format":"agent","bad":true}`); !strings.Contains(got, "<error") {
		t.Fatal(got)
	}
}

func TestOutputValidationPrecedesWrites(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "db")
	callCLI(t, p, 0, "demo")
	file := filepath.Join(d, "existing")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(d, "link")
	if err := os.Symlink(filepath.Join(p, "novel"), link); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{file, filepath.Join(p, "new"), filepath.Join(link, "new"), link + "/../new"} {
		callCLI(t, p, 1, "--all", "session", "acquire", "--json-out", out)
	}
	if b, _ := os.ReadFile(file); string(b) != "keep" {
		t.Fatal("overwritten")
	}
	callCLI(t, p, 2, "--all", "session", "acquire", "--format", "unknown")
	callCLI(t, p, 2, "--pretty", "--format", "agent", "--all", "session", "acquire")
	if got := callCLI(t, p, 0, "--all", "session", "status"); !strings.Contains(got, `"active":false`) {
		t.Fatal(got)
	}
	dest := filepath.Join(d, "missing")
	callCLI(t, p, 1, "--json-out", dest, "--format", "agent", "get", "missing")
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	callCLI(t, p, 1, "query", `{"format":"agent","jsonOut":"unexpected"}`)
	callCLI(t, p, 1, "query", `{"format":"agent","format":"json"}`)
	bad := callCLI(t, p, 1, "--format", "agent", "query", `{"op":"find","where":{"x":0,"x":1}}`)
	if !strings.Contains(bad, `code="DUPLICATE_KEY"`) || !strings.Contains(bad, "near byte") {
		t.Fatal(bad)
	}
	callCLI(t, p, 1, "--format", "agent", "query", `{"format":"json"}`)
}

func TestStreamFormats(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "db")
	callCLI(t, p, 0, "demo")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old; r.Close() }()
	_, err = w.WriteString("{\"format\":\"agent\",\"collection\":\"shots\",\"countOnly\":true}\n\n{\"bad\":true}\n:refresh\n{\"countOnly\":true}\n")
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	dest := filepath.Join(d, "out.jsonl")
	s := callCLI(t, p, 0, "stream", "--json-out", dest)
	ndjson, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(ndjson)), "\n")
	if len(rows) != 4 || !strings.HasPrefix(s, "<query") || !strings.HasSuffix(s, strings.Join(rows[1:], "\n")+"\n") {
		t.Fatal(s, rows)
	}
	for _, row := range rows {
		if !json.Valid([]byte(row)) {
			t.Fatal(row)
		}
	}
}

func TestReadRequestsAndEvidence(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "db")
	callCLI(t, p, 0, "demo")
	var first struct{ Data struct{ Next string } }
	page := callCLI(t, p, 0, "query", `{"op":"find","collection":"paragraphs","limit":1}`)
	if json.Unmarshal([]byte(page), &first) != nil || first.Data.Next == "" {
		t.Fatal(page)
	}
	// Simulate an external change to the isolated demo after v1. Its two
	// direct users still cite the old contents, even when read from work.
	f := filepath.Join(p, "novel", "01.json")
	raw, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(f, bytes.Replace(raw, []byte("柜门弹开"), []byte("抽屉滑出"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	stale := callCLI(t, p, 1, "query", `{"op":"find","collection":"paragraphs","limit":1,"cursor":"`+first.Data.Next+`"}`)
	if !strings.Contains(stale, `"code":"CURSOR_INVALID"`) {
		t.Fatal(stale)
	}
	for i, test := range []struct{ input, required, forbidden string }{
		{`{"op":"get","id":"p38"}`, "抽屉滑出", "柜门弹开"},
		{`{"op":"get","id":"p38","at":"v1"}`, "柜门弹开", "抽屉滑出"},
		{`{"op":"basis","from":"e4b16","to":"p38","kind":"adapted_from"}`, "柜门弹开", "抽屉滑出"},
		{`{"op":"find","collection":"blocks","link":{"direction":"out","status":"changed","to":"p38"}}`, "e4b16", "e4m16"},
		{`{"op":"find","collection":"blocks","at":"v1","link":{"direction":"out","status":"changed"}}`, `total="0"`, "e4b16"},
		{`{"op":"refs","id":"p38","direction":"in","depth":2}`, "e4m16", "note-1"},
		{`{"op":"describe"}`, "shots", "notes"},
		{`{"op":"find","collection":"paragraphs","select":["text"]}`, "[p38] 抽屉滑出", "柜门弹开"},
		{`{"op":"aggregate","collection":"shots","groupBy":["episode"],"metrics":{"n":{"count":true},"s":{"sum":"duration"}}}`, "4|3|9", "<error"},
	} {
		standard := callCLI(t, p, 0, "query", test.input)
		dest := filepath.Join(dir, string(rune('a'+i))+".json")
		got := callCLI(t, p, 0, "query", test.input, "--format", "agent", "--json-out", dest)
		archive, e := os.ReadFile(dest)
		if e != nil || string(archive) != standard || !strings.Contains(got, test.required) || strings.Contains(got, test.forbidden) || strings.Contains(standard, test.forbidden) {
			t.Fatalf("%s: %v %s %s", test.input, e, got, standard)
		}
	}
	bad := callCLI(t, p, 1, "query", `{"op":"find","collection":"shots","where":{"duratio":1},"format":"agent"}`)
	if !strings.Contains(bad, "UNKNOWN_FIELD") || !strings.Contains(bad, "duration") || !strings.Contains(bad, "/where/duratio") {
		t.Fatal(bad)
	}
	callCLI(t, p, 1, "--at", "v1", "query", `{"op":"get","id":"p38","at":"work"}`)
	callCLI(t, p, 1, "--all", "query", `{"op":"save","ops":[]}`)
	callCLI(t, p, 2, "--format", "json", "query", `{"op":"describe"}`, "--format", "agent")

	// Publish the single reviewed change in the temporary database. A
	// worktree restore must affect neither v2 nor the pinned evidence.
	owner := func(name string, args ...string) string {
		t.Helper()
		dest := filepath.Join(dir, name+".json")
		cmd := append([]string{"--all"}, args...)
		view := callCLI(t, p, 0, append(cmd, "--format", "agent", "--json-out", dest)...)
		b, err := os.ReadFile(dest)
		if err != nil || !json.Valid(b) || !strings.HasPrefix(view, "<"+args[0]) {
			t.Fatalf("%s: %s %v", name, view, err)
		}
		return string(b)
	}
	token := func(response string) string {
		t.Helper()
		var item struct {
			Token   string
			HasMore bool
		}
		if json.Unmarshal([]byte(response), &item) != nil || item.Token == "" || item.HasMore {
			t.Fatal(response)
		}
		return item.Token
	}
	review := token(owner("review", "review"))
	delta := owner("diff", "diff", `{"reviewToken":"`+review+`"}`)
	var changes struct {
		Objects []struct{ ID string }
		HasMore bool
	}
	if json.Unmarshal([]byte(delta), &changes) != nil || changes.HasMore || len(changes.Objects) != 1 || changes.Objects[0].ID != "p38" {
		t.Fatal(delta)
	}
	owner("commit", "commit", review, "示例修订一段原文")
	const getV2 = `{"op":"get","id":"p38","at":"v2"}`
	v2 := callCLI(t, p, 0, "query", getV2)
	original := callCLI(t, p, 0, "query", `{"op":"basis","from":"e4b16","to":"p38","kind":"adapted_from","at":"v2"}`, "--format", "agent")
	if !strings.Contains(v2, "抽屉滑出") || strings.Contains(v2, "revision") || !strings.Contains(original, "柜门弹开") || strings.Contains(original, "抽屉滑出") {
		t.Fatal(v2, original)
	}
	const restore = `{"version":"v1","id":"p38"}`
	preview := token(owner("preview", "restore", restore))
	owner("apply", "restore", restore, preview)
	work := callCLI(t, p, 0, "query", `{"op":"get","id":"p38"}`)
	if !strings.Contains(work, "柜门弹开") || callCLI(t, p, 0, "query", getV2) != v2 {
		t.Fatal(work, v2)
	}
}

func TestSingleExecutionWithBothOutputs(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "db")
	callCLI(t, p, 0, "demo")
	out := filepath.Join(dir, "lease.json")
	// Re-executing the command for the second format would return busy.
	view := callCLI(t, p, 0, "--all", "session", "acquire", "--format", "agent", "--json-out", out)
	raw, err := os.ReadFile(out)
	var obj struct{ SessionToken string }
	if err != nil || json.Unmarshal(raw, &obj) != nil || obj.SessionToken == "" || !strings.Contains(view, obj.SessionToken) {
		t.Fatal("session response was lost")
	}
	callCLI(t, p, 0, "--all", "--session", obj.SessionToken, "session", "release")
}
