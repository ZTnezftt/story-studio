package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var shaA = strings.Repeat("a", 40)
var shaB = strings.Repeat("b", 40)

func issue() Issue {
	return Issue{
		Title: "错误回执看不到过期时间", Kind: "bug", Area: "code", Severity: "friction", Priority: 2, TestedCommit: shaA,
		Model: "Muse free", Mode: "muse-blind", Goal: "判断何时重试", VisibleInputs: "正常帮助", Steps: "A持锁；B申请", FirstFailure: "无到期时间",
		Recovery: "另查状态", Actual: "PROJECT_LOCKED", Impact: "等待成本", Expected: "包含到期时间", Evidence: "脱敏回执 -- owner", Acceptance: Criteria{"正确显示", "旧凭据拒绝", "正常续期"}, RequiredReview: "muse-blind", Dependencies: []string{},
	}
}
func handoff() Handoff {
	return Handoff{"fix", shaB, "响应缺少字段", "保留限期，不强解锁", "补到期时间", "定向测试通过", "尚未盲测"}
}
func review() Review {
	return Review{"pass", shaB, "Muse free", "muse-blind", "none", Criteria{"通过", "拒绝", "通过"}, "脱敏实测", "满足验收"}
}
func fixture(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if e := os.Mkdir(filepath.Join(d, ".tickets"), 0755); e != nil {
		t.Fatal(e)
	}
	return d
}
func writeFixture(t *testing.T, d, name string, v any) string {
	t.Helper()
	p := filepath.Join(d, name)
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, b, 0644); e != nil {
		t.Fatal(e)
	}
	return p
}
func cli(t *testing.T, root, role, actor string, ok bool, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	a := []string{"--dir", root, "--role", role, "--actor", actor, "--json"}
	a = append(a, args...)
	e := run(a, strings.NewReader(""), &out)
	if ok != (e == nil) {
		t.Fatalf("%v: got err=%v output=%s want success=%v", args, e, out.String(), ok)
	}
	if e != nil {
		return e.Error()
	}
	return out.String()
}
func ticketBytes(t *testing.T, root, id string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(root, ".tickets", "native", id+".md"))
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func assertUnchanged(t *testing.T, root, id string, old []byte) {
	t.Helper()
	if !bytes.Equal(old, ticketBytes(t, root, id)) {
		t.Fatal("rejected operation changed bytes")
	}
}
func TestLifecycle(t *testing.T) {
	d := fixture(t)
	i := writeFixture(t, d, "issue.json", issue())
	h := writeFixture(t, d, "handoff.json", handoff())
	r := writeFixture(t, d, "review.json", review())
	cli(t, d, "dev", "dev/a", false, "new", "qa-lock", "--input", i)
	cli(t, d, "qa", "qa/a", true, "new", "qa-lock", "--input", i)
	initial := ticketBytes(t, d, "qa-lock")
	cli(t, d, "qa", "qa/a", false, "new", "qa-lock", "--input", i)
	cli(t, d, "qa", "qa/a", false, "claim", "qa-lock", "--expect", "1", "--note", "not dev")
	cli(t, d, "dev", "dev/a", false, "claim", "qa-lock", "--expect", "2", "--note", "stale")
	assertUnchanged(t, d, "qa-lock", initial)
	if !strings.Contains(cli(t, d, "dev", "dev/a", true, "ready"), "qa-lock") {
		t.Fatal("missing ready")
	}
	cli(t, d, "dev", "dev/a", true, "claim", "qa-lock", "--expect", "1", "--note", "start")
	cli(t, d, "dev", "dev/b", false, "handoff", "qa-lock", "--expect", "2", "--input", h)
	cli(t, d, "dev", "dev/a", true, "handoff", "qa-lock", "--expect", "2", "--input", h)
	waiting := ticketBytes(t, d, "qa-lock")
	if !strings.Contains(cli(t, d, "qa", "qa/a", true, "ready"), "qa-lock") {
		t.Fatal("missing QA ready")
	}
	cli(t, d, "dev", "dev/a", false, "review", "qa-lock", "--expect", "3", "--input", r)
	cli(t, d, "qa", "dev/a", false, "review", "qa-lock", "--expect", "3", "--input", r)
	wrong := review()
	wrong.TestedCommit = shaA
	cli(t, d, "qa", "qa/a", false, "review", "qa-lock", "--expect", "3", "--input", writeFixture(t, d, "wrong.json", wrong))
	wrong = review()
	wrong.Mode = "strong-control"
	cli(t, d, "qa", "qa/a", false, "review", "qa-lock", "--expect", "3", "--input", writeFixture(t, d, "wrong.json", wrong))
	wrong = review()
	wrong.Intervention = "operator supplied the answer"
	cli(t, d, "qa", "qa/a", false, "review", "qa-lock", "--expect", "3", "--input", writeFixture(t, d, "wrong.json", wrong))
	assertUnchanged(t, d, "qa-lock", waiting)
	if !strings.Contains(cli(t, d, "qa", "qa/a", true, "review", "qa-lock", "--expect", "3", "--input", r), `"status": "closed"`) {
		t.Fatal("not closed")
	}
	cli(t, d, "dev", "dev/a", false, "reopen", "qa-lock", "--expect", "4", "--note", "regression")
	cli(t, d, "qa", "qa/a", true, "reopen", "qa-lock", "--expect", "4", "--note", "regression observed")
	if got := cli(t, d, "qa", "qa/a", true, "show", "qa-lock"); strings.Contains(got, `"events"`) {
		t.Fatal("show leaks entire history")
	}
	var record Ticket
	if e := json.Unmarshal([]byte(cli(t, d, "qa", "qa/a", true, "history", "qa-lock")), &record); e != nil || len(record.Events) != 5 {
		t.Fatalf("history %v %+v", e, record)
	}
	cli(t, d, "qa", "qa/a", true, "note", "qa-lock", "--expect", "5", "--note", "补充观察事实")
	if got := cli(t, d, "dev", "dev/a", true, "verify"); !strings.Contains(got, `"verified": true`) {
		t.Fatal(got)
	}
}
func TestAmendAndReturn(t *testing.T) {
	d := fixture(t)
	x := issue()
	i := writeFixture(t, d, "issue.json", x)
	h := handoff()
	h.Decision = "discuss"
	hf := writeFixture(t, d, "handoff.json", h)
	cli(t, d, "qa", "qa/a", true, "new", "qa-lock", "--input", i)
	cli(t, d, "dev", "dev/a", true, "claim", "qa-lock", "--expect", "1", "--note", "start")
	cli(t, d, "dev", "dev/a", true, "handoff", "qa-lock", "--expect", "2", "--input", hf)
	cli(t, d, "qa", "qa/a", false, "review", "qa-lock", "--expect", "3", "--input", writeFixture(t, d, "review.json", review()))
	r := review()
	r.Verdict = "needs-evidence"
	r.Reason = "缺少双方对照证据"
	cli(t, d, "qa", "qa/a", true, "review", "qa-lock", "--expect", "3", "--input", writeFixture(t, d, "review.json", r))
	x.Expected = "提供恢复建议，不增加强制解锁"
	cli(t, d, "qa", "qa/a", true, "amend", "qa-lock", "--expect", "4", "--input", writeFixture(t, d, "issue2.json", x), "--note", "改向")
	var ticket Ticket
	if e := json.Unmarshal([]byte(cli(t, d, "qa", "qa/a", true, "history", "qa-lock")), &ticket); e != nil || ticket.Events[0].Issue.Expected == ticket.Events[4].Issue.Expected {
		t.Fatal("old contract not preserved")
	}
	state, e := replay(ticket)
	if e != nil || state.Status != "open" || state.Delivery != nil || state.Review != nil {
		t.Fatalf("amend did not clear stale delivery: %+v %v", state, e)
	}
	cli(t, d, "dev", "dev/a", false, "claim", "qa-lock", "--expect", "4", "--note", "stale")
}
func TestDependenciesAndLegacy(t *testing.T) {
	d := fixture(t)
	old := []byte("---\nid: qp-old\nstatus: in_progress\n---\n# Old\n")
	p := filepath.Join(d, ".tickets", "qp-old.md")
	if e := os.WriteFile(p, old, 0644); e != nil {
		t.Fatal(e)
	}
	i := writeFixture(t, d, "issue.json", issue())
	cli(t, d, "qa", "qa/a", false, "new", "qp-old", "--input", i)
	cli(t, d, "qa", "qa/a", true, "new", "qp-old", "--legacy", "--input", i)
	after, e := os.ReadFile(p)
	if e != nil || !bytes.Equal(old, after) {
		t.Fatal("legacy overwritten")
	}
	x := issue()
	x.Dependencies = []string{"qp-old"}
	cli(t, d, "qa", "qa/a", true, "new", "qa-dependent", "--input", writeFixture(t, d, "dep.json", x))
	cli(t, d, "dev", "dev/a", false, "claim", "qa-dependent", "--expect", "1", "--note", "blocked")
	x.Dependencies = []string{"qa-dependent"}
	cli(t, d, "qa", "qa/a", false, "amend", "qp-old", "--expect", "1", "--input", writeFixture(t, d, "cycle.json", x), "--note", "cycle")
	x = issue()
	x.Expected = ""
	cli(t, d, "qa", "qa/a", false, "new", "qa-invalid", "--input", writeFixture(t, d, "bad.json", x))
	if e = os.WriteFile(p, append(old, []byte("changed")...), 0644); e != nil {
		t.Fatal(e)
	}
	cli(t, d, "qa", "qa/a", false, "verify")
}
func TestStagedGuardAndTampering(t *testing.T) {
	d := fixture(t)
	mustGit := func(args ...string) {
		t.Helper()
		if _, e := git(d, args...); e != nil {
			t.Fatal(e)
		}
	}
	mustGit("init", "-q")
	mustGit("config", "user.email", "test@example.invalid")
	mustGit("config", "user.name", "test")
	old := filepath.Join(d, ".tickets", "qp-old.md")
	os.WriteFile(old, []byte("---\nstatus: closed\n---\n# old\n"), 0644)
	mustGit("add", ".tickets")
	mustGit("commit", "-qm", "baseline")
	i := writeFixture(t, d, "issue.json", issue())
	cli(t, d, "qa", "qa/a", true, "new", "qa-lock", "--input", i)
	mustGit("add", ".tickets")
	cli(t, d, "qa", "qa/a", true, "verify", "--base", "HEAD", "--staged")
	cli(t, d, "dev", "dev/a", false, "verify", "--base", "HEAD", "--staged")
	mustGit("commit", "-qm", "new")
	b := ticketBytes(t, d, "qa-lock")
	cli(t, d, "dev", "dev/a", true, "claim", "qa-lock", "--expect", "1", "--note", "start")
	mustGit("add", ".tickets")
	cli(t, d, "dev", "dev/a", true, "verify", "--base", "HEAD", "--staged")
	mustGit("commit", "-qm", "claim")
	path := filepath.Join(d, ".tickets", "native", "qa-lock.md")
	saved := ticketBytes(t, d, "qa-lock")
	os.WriteFile(path, append(saved, []byte("direct edit")...), 0644)
	cli(t, d, "dev", "dev/a", false, "verify")
	// The staged verifier must not mistakenly inspect only working files.
	cli(t, d, "dev", "dev/a", true, "verify", "--base", "HEAD", "--staged")
	mustGit("add", ".tickets")
	cli(t, d, "dev", "dev/a", false, "verify", "--base", "HEAD", "--staged")
	os.WriteFile(path, b, 0644)
	mustGit("add", ".tickets")
	cli(t, d, "qa", "qa/a", false, "verify", "--base", "HEAD", "--staged")
	os.WriteFile(path, saved, 0644)
	os.Remove(old)
	mustGit("add", ".tickets")
	cli(t, d, "dev", "dev/a", false, "verify", "--base", "HEAD", "--staged")
}
func TestHelpAndList(t *testing.T) {
	var out bytes.Buffer
	if e := run([]string{"help"}, strings.NewReader(""), &out); e != nil || !strings.Contains(out.String(), "studio-qa") {
		t.Fatalf("help: %v", e)
	}
	d := fixture(t)
	if got := cli(t, d, "qa", "qa/a", true, "list"); strings.TrimSpace(got) != "[]" {
		t.Fatal(got)
	}
}
func TestTemplatesAndWriterConflict(t *testing.T) {
	var out bytes.Buffer
	if e := run([]string{"template", "new"}, strings.NewReader(""), &out); e != nil || !json.Valid(out.Bytes()) {
		t.Fatalf("bad template: %v", e)
	}
	d := fixture(t)
	i := writeFixture(t, d, "issue.json", issue())
	os.Mkdir(filepath.Join(d, ".tickets", "native"), 0755)
	os.WriteFile(filepath.Join(d, ".tickets", "native", ".write.lock"), nil, 0600)
	cli(t, d, "qa", "qa/a", false, "new", "qa-lock", "--input", i)
	if _, e := os.Stat(filepath.Join(d, ".tickets", "native", "qa-lock.md")); !os.IsNotExist(e) {
		t.Fatal("ticket written despite lock")
	}
}
