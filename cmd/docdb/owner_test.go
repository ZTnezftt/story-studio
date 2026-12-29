package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnerWriteBoundary(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "db")
	callCLI(t, p, 0, "demo")
	if out := callCLI(t, p, 0, "exec", `{"op":"describe"}`); strings.Contains(out, "saveActions") {
		t.Fatal(out)
	}
	if out := callCLI(t, p, 0, "--all", "exec", `{"op":"describe"}`); !strings.Contains(out, "saveActions") || !strings.Contains(out, "targetIfMatch") {
		t.Fatal(out)
	}
	if out := callCLI(t, p, 0, "--all", "query", `{"op":"describe"}`); strings.Contains(out, "saveActions") {
		t.Fatal(out)
	}

	const read = `{"op":"get","id":"p38","select":["text"]}`
	var obj struct{ Data struct{ Revision string } }
	before := callCLI(t, p, 0, "exec", read)
	if json.Unmarshal([]byte(before), &obj) != nil || obj.Data.Revision == "" {
		t.Fatal(before)
	}
	rev := obj.Data.Revision
	raw := callCLI(t, p, 0, "--all", "exec", `{"op":"revision","path":"novel/01.json"}`)
	if !strings.Contains(raw, rev) {
		t.Fatal(raw)
	}
	save := `{"op":"save","ops":[{"op":"update","id":"p38","ifMatch":"` + rev + `","set":{"text":"新稿一段。"}}]}`
	for _, v := range []struct {
		code string
		args []string
	}{
		{"PERMISSION_DENIED", []string{"exec", save}},
		{"PERMISSION_DENIED", []string{"exec", `{"op":"session","action":"acquire"}`}},
		{"PERMISSION_DENIED", []string{"exec", `{"op":"revision","path":"novel/01.json"}`}},
		{"UNKNOWN_OPERATION", []string{"--all", "query", save}},
		{"INVALID_ARGUMENT", []string{"--at", "work", "--all", "exec", save}},
		{"INVALID_ARGUMENT", []string{"--all", "exec", `{"op":"save","at":"v1","ops":[]}`}},
		{"INVALID_ARGUMENT", []string{"--all", "exec", `{"collection":"shots"}`}},
		{"INVALID_ARGUMENT", []string{"--all", "exec", strings.Replace(save, `"op":"save"`, `"op":"save","format":"html"`, 1)}},
		{"UNKNOWN_ARGUMENT", []string{"--all", "exec", strings.Replace(save, `"op":"save"`, `"op":"save","session":"user"`, 1)}},
		{"DUPLICATE_KEY", []string{"--all", "exec", strings.Replace(save, `"id":"p38"`, `"id":"p37","id":"p38"`, 1)}},
		{"UNKNOWN_ARGUMENT", []string{"--all", "exec", strings.Replace(save, `"set"`, `"$set"`, 1)}},
		{"INVALID_ARGUMENT", []string{"--all", "exec", `{"op":"session","action":"acquire","ttlSeconds":null}`}},
		{"INVALID_ARGUMENT", []string{"--all", "exec", `{"op":"session","action":"status","ttlSeconds":6}`}},
	} {
		out := callCLI(t, p, 1, v.args...)
		if !strings.Contains(out, `"code":"`+v.code+`"`) {
			t.Fatalf("%s: %s", v.code, out)
		}
	}
	callCLI(t, p, 1, "--all", "exec", save, "--json-out", filepath.Join(p, "receipt.json"))
	// Even a trusted stream never dispatches a write.
	f, err := os.CreateTemp(tmp, "input")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString(save + "\n" + read + "\n"); err != nil {
		t.Fatal(err)
	}
	if _, err = f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	func() {
		orig := os.Stdin
		os.Stdin = f
		defer func() { os.Stdin = orig; f.Close() }()
		out := callCLI(t, p, 0, "--all", "stream")
		if !strings.Contains(out, "UNKNOWN_OPERATION") || !strings.Contains(out, "柜门弹开") {
			t.Fatal(out)
		}
	}()

	lease := callCLI(t, p, 0, "--all", "exec", `{"op":"session","action":"acquire","ttlSeconds":90}`)
	var info struct{ Data struct{ SessionToken string } }
	if json.Unmarshal([]byte(lease), &info) != nil || info.Data.SessionToken == "" {
		t.Fatal("missing session")
	}
	key := info.Data.SessionToken
	if out := callCLI(t, p, 0, "--all", "exec", `{"op":"session","action":"status"}`); strings.Contains(out, key) || !strings.Contains(out, `"active":true`) {
		t.Fatal("unexpected session status")
	}
	if out := callCLI(t, p, 1, "--all", "exec", save); !strings.Contains(out, `"BUSY"`) {
		t.Fatal(out)
	}
	if out := callCLI(t, p, 1, "--all", "--session", "wrong", "exec", save); !strings.Contains(out, `"INVALID_SESSION"`) {
		t.Fatal(out)
	}
	if callCLI(t, p, 0, "exec", read) != before {
		t.Fatal("a rejected operation changed the worktree")
	}
	callCLI(t, p, 0, "--all", "--session", key, "exec", `{"op":"session","action":"renew"}`)
	dest := filepath.Join(tmp, "success.json")
	out := callCLI(t, p, 0, "--all", "--session", key, "exec", strings.Replace(save, `"op":"save"`, `"op":"save","format":"agent"`, 1), "--json-out", dest)
	b, err := os.ReadFile(dest)
	if err != nil || !strings.Contains(out, `<save at="work" saved="true" indexReady="true" pathCount="1">`) || !strings.Contains(out, "novel/01.json") || !json.Valid(b) || !bytes.Contains(b, []byte(`"saved":true`)) || bytes.Contains(b, []byte(key)) || strings.Contains(out, "新稿一段") {
		t.Fatal(err, out)
	}
	callCLI(t, p, 0, "--all", "--session", key, "exec", `{"op":"session","action":"release"}`)
	stale := callCLI(t, p, 1, "--all", "exec", save, "--format", "agent")
	if !strings.Contains(stale, "CONFLICT") || !strings.Contains(stale, "/ops/0/ifMatch") {
		t.Fatal(stale)
	}
	if work := callCLI(t, p, 0, "exec", read); !strings.Contains(work, "新稿一段") || strings.Contains(work, rev) {
		t.Fatal(work)
	}
	if old := callCLI(t, p, 0, "--at", "v1", "exec", read); !strings.Contains(old, "柜门弹开") || strings.Contains(old, "revision") {
		t.Fatal(old)
	}
}

func TestExecReceiptContinuation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docdb.json"), []byte(`{"version":1,"collections":{"docs":{"files":"docs/*.json"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var ops []string
	for i := 0; i < 43; i++ {
		ops = append(ops, fmt.Sprintf(`{"op":"create","collection":"docs","path":"docs/%02d.json","value":{"id":"d%d"}}`, i, i))
	}
	save := `{"op":"save","ops":[` + strings.Join(ops, ",") + `]}`
	result := callCLI(t, dir, 0, "--all", "exec", save)
	var first struct {
		Data struct {
			ReceiptToken, Next        string
			Saved, HasMore, Truncated bool
			Paths                     []string
		}
	}
	if json.Unmarshal([]byte(result), &first) != nil || !first.Data.Saved || !first.Data.HasMore || !first.Data.Truncated || first.Data.Next == "" || len(first.Data.Paths) != 40 {
		t.Fatal(result)
	}
	req := `{"op":"receipt","receiptToken":"` + first.Data.ReceiptToken + `","cursor":"` + first.Data.Next + `"}`
	last := callCLI(t, dir, 0, "--all", "exec", req, "--format", "agent")
	if !strings.Contains(last, `returned="3"`) || !strings.Contains(last, "docs/42.json") || strings.Contains(last, "docs/39.json") {
		t.Fatal(last)
	}
	callCLI(t, dir, 1, "exec", req)
	callCLI(t, dir, 1, "--all", "exec", strings.Replace(req, `"op":"receipt"`, `"op":"receipt","limit":1`, 1))
}

func TestSaveSurvivesOutputFailure(t *testing.T) {
	tmp := t.TempDir()
	p := filepath.Join(tmp, "project")
	callCLI(t, p, 0, "demo")
	target := filepath.Join(tmp, "original-receipt.json")
	closed, err := os.CreateTemp(tmp, "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err = closed.Close(); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	save := `{"op":"save","ops":[{"op":"create","collection":"assets","path":"assets/new.json","value":{"id":"new","name":"新增"}}]}`
	status := cliIO([]string{"-C", p, "--all", "exec", save, "--json-out", target, "--format", "agent"}, closed, &stderr)
	if status != 1 || !strings.Contains(stderr.String(), "SAVED_OUTPUT_FAILED") {
		t.Fatal(status, stderr.String())
	}
	b, err := os.ReadFile(target)
	if err != nil || !json.Valid(b) || !bytes.Contains(b, []byte(`"saved":true`)) {
		t.Fatal(err, string(b))
	}
	if text := callCLI(t, p, 0, "exec", `{"op":"get","id":"new"}`); !strings.Contains(text, "新增") {
		t.Fatal(text)
	}
}
