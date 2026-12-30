package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const marker = "<!-- studio-qa/v1\n"
const markerEnd = "\n-->\n\n"

var idRE = regexp.MustCompile(`^[a-z][a-z0-9-]{2,63}$`)
var shaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
var actorRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/@-]{0,79}$`)

type Criteria struct {
	Normal     string `json:"normal"`
	Negative   string `json:"negative"`
	Regression string `json:"regression"`
}
type Issue struct {
	Title          string   `json:"title"`
	Kind           string   `json:"kind"`
	Area           string   `json:"area"`
	Severity       string   `json:"severity"`
	Priority       int      `json:"priority"`
	TestedCommit   string   `json:"testedCommit"`
	Model          string   `json:"model"`
	Mode           string   `json:"mode"`
	Goal           string   `json:"goal"`
	VisibleInputs  string   `json:"visibleInputs"`
	Steps          string   `json:"steps"`
	FirstFailure   string   `json:"firstFailure"`
	Recovery       string   `json:"recovery"`
	Actual         string   `json:"actual"`
	Impact         string   `json:"impact"`
	Expected       string   `json:"expected"`
	Evidence       string   `json:"evidence"`
	Acceptance     Criteria `json:"acceptance"`
	RequiredReview string   `json:"requiredReview"`
	Dependencies   []string `json:"dependencies"`
}
type Handoff struct {
	Decision     string `json:"decision"`
	Commit       string `json:"commit"`
	RootCause    string `json:"rootCause"`
	Alternatives string `json:"alternatives"`
	Changes      string `json:"changes"`
	Verification string `json:"verification"`
	Risks        string `json:"risks"`
}
type Review struct {
	Verdict      string   `json:"verdict"`
	TestedCommit string   `json:"testedCommit"`
	Model        string   `json:"model"`
	Mode         string   `json:"mode"`
	Intervention string   `json:"intervention"`
	Results      Criteria `json:"results"`
	Evidence     string   `json:"evidence"`
	Reason       string   `json:"reason"`
}
type Event struct {
	Action  string   `json:"action"`
	Role    string   `json:"role"`
	Actor   string   `json:"actor"`
	At      string   `json:"at"`
	Issue   *Issue   `json:"issue,omitempty"`
	Handoff *Handoff `json:"handoff,omitempty"`
	Review  *Review  `json:"review,omitempty"`
	Note    string   `json:"note,omitempty"`
}
type Ticket struct {
	Version    int     `json:"version"`
	ID         string  `json:"id"`
	LegacyHash string  `json:"legacyHash,omitempty"`
	Events     []Event `json:"events"`
}
type State struct {
	Issue    Issue    `json:"issue"`
	Status   string   `json:"status"`
	Owner    string   `json:"owner"`
	Delivery *Handoff `json:"delivery,omitempty"`
	Review   *Review  `json:"review,omitempty"`
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}
func required(fields ...string) error {
	for i := 0; i < len(fields); i += 2 {
		if strings.TrimSpace(fields[i+1]) == "" {
			return fmt.Errorf("missing %s", fields[i])
		}
	}
	return nil
}
func validMode(v string) bool {
	return oneOf(v, "targeted", "muse-blind", "other-blind", "strong-control", "static")
}
func (c Criteria) validate() error {
	return required("normal", c.Normal, "negative", c.Negative, "regression", c.Regression)
}
func (x Issue) validate(id string) error {
	if err := required("title", x.Title, "model", x.Model, "goal", x.Goal, "visibleInputs", x.VisibleInputs, "steps", x.Steps, "firstFailure", x.FirstFailure, "recovery", x.Recovery, "actual", x.Actual, "impact", x.Impact, "expected", x.Expected, "evidence", x.Evidence); err != nil {
		return err
	}
	if strings.ContainsAny(x.Title, "\r\n") {
		return fmt.Errorf("title must be one line")
	}
	if !oneOf(x.Kind, "bug", "task") || !oneOf(x.Area, "code", "skill", "agent") || !oneOf(x.Severity, "hard", "friction", "polish") || x.Priority < 1 || x.Priority > 3 {
		return fmt.Errorf("invalid kind, area, severity or priority")
	}
	if !shaRE.MatchString(x.TestedCommit) || !validMode(x.Mode) || !oneOf(x.RequiredReview, "targeted", "muse-blind") {
		return fmt.Errorf("require full testedCommit SHA, valid mode, requiredReview targeted or muse-blind")
	}
	if err := x.Acceptance.validate(); err != nil {
		return fmt.Errorf("acceptance: %w", err)
	}
	seen := map[string]bool{}
	for _, dep := range x.Dependencies {
		if !idRE.MatchString(dep) || dep == id || seen[dep] {
			return fmt.Errorf("invalid or duplicate dependency %q", dep)
		}
		seen[dep] = true
	}
	return nil
}
func (h Handoff) validate() error {
	if !oneOf(h.Decision, "fix", "wontfix", "discuss") || !shaRE.MatchString(h.Commit) {
		return fmt.Errorf("handoff needs fix/wontfix/discuss and full commit SHA")
	}
	return required("rootCause", h.RootCause, "alternatives", h.Alternatives, "changes", h.Changes, "verification", h.Verification, "risks", h.Risks)
}
func (r Review) validate(s State) error {
	if !oneOf(r.Verdict, "pass", "fail", "needs-evidence") || !shaRE.MatchString(r.TestedCommit) || !validMode(r.Mode) {
		return fmt.Errorf("review needs pass/fail/needs-evidence, full testedCommit SHA, valid mode")
	}
	if err := required("model", r.Model, "intervention", r.Intervention, "evidence", r.Evidence, "reason", r.Reason); err != nil {
		return err
	}
	if err := r.Results.validate(); err != nil {
		return fmt.Errorf("results: %w", err)
	}
	if r.Verdict == "pass" {
		if s.Delivery == nil || s.Delivery.Decision == "discuss" {
			return fmt.Errorf("discussion cannot be closed; require a fix or supported wontfix")
		}
		if r.TestedCommit != s.Delivery.Commit {
			return fmt.Errorf("pass must test the handed-off commit; request a new handoff for a different commit")
		}
		if s.Issue.RequiredReview == "muse-blind" && r.Mode != "muse-blind" {
			return fmt.Errorf("pass requires Muse independent blind test")
		}
		if !oneOf(r.Mode, "targeted", "muse-blind") {
			return fmt.Errorf("strong/control/static evidence alone cannot close")
		}
		if r.Mode == "muse-blind" && r.Intervention != "none" {
			return fmt.Errorf("assisted blind test cannot close; intervention must be none")
		}
	}
	return nil
}
func replay(t Ticket) (State, error) {
	s := State{}
	if t.Version != 1 || !idRE.MatchString(t.ID) || len(t.Events) == 0 {
		return s, fmt.Errorf("invalid ticket header")
	}
	if t.LegacyHash != "" && !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(t.LegacyHash) {
		return s, fmt.Errorf("invalid legacy digest")
	}
	var last time.Time
	for i, e := range t.Events {
		fail := func(err error) (State, error) { return State{}, fmt.Errorf("event %d (%s): %w", i+1, e.Action, err) }
		stamp, err := time.Parse(time.RFC3339Nano, e.At)
		if err != nil || stamp.Before(last) || !actorRE.MatchString(e.Actor) || !oneOf(e.Role, "qa", "dev") {
			return fail(fmt.Errorf("invalid actor, role or time"))
		}
		last = stamp
		if (e.Issue != nil) != oneOf(e.Action, "new", "amend") || (e.Handoff != nil) != (e.Action == "handoff") || (e.Review != nil) != (e.Action == "review") || (e.Note != "") != oneOf(e.Action, "claim", "note", "amend", "reopen") {
			return fail(fmt.Errorf("unexpected or missing event payload"))
		}
		switch e.Action {
		case "new":
			if i != 0 || e.Role != "qa" {
				return fail(fmt.Errorf("only QA creates the initial event"))
			}
			if err := e.Issue.validate(t.ID); err != nil {
				return fail(err)
			}
			s = State{Issue: *e.Issue, Status: "open"}
		case "amend":
			if i == 0 || e.Role != "qa" || s.Status == "closed" {
				return fail(fmt.Errorf("QA may amend only an active ticket"))
			}
			if strings.TrimSpace(e.Note) == "" {
				return fail(fmt.Errorf("amend requires reason"))
			}
			if err := e.Issue.validate(t.ID); err != nil {
				return fail(err)
			}
			s = State{Issue: *e.Issue, Status: "open"}
		case "claim":
			if e.Role != "dev" || !oneOf(s.Status, "open", "in_progress") || strings.TrimSpace(e.Note) == "" {
				return fail(fmt.Errorf("dev claims open/in_progress with reason"))
			}
			s.Status = "in_progress"
			s.Owner = e.Actor
			s.Delivery = nil
			s.Review = nil
		case "handoff":
			if e.Role != "dev" || s.Status != "in_progress" || s.Owner != e.Actor {
				return fail(fmt.Errorf("only assigned dev may hand off in_progress"))
			}
			if err := e.Handoff.validate(); err != nil {
				return fail(err)
			}
			s.Delivery = e.Handoff
			s.Status = "awaiting_qa"
		case "review":
			if e.Role != "qa" || s.Status != "awaiting_qa" || e.Actor == s.Owner {
				return fail(fmt.Errorf("independent QA (not assigned dev) reviews only awaiting_qa"))
			}
			if err := e.Review.validate(s); err != nil {
				return fail(err)
			}
			s.Review = e.Review
			if e.Review.Verdict == "pass" {
				s.Status = "closed"
			} else {
				s.Status = "open"
				s.Owner = ""
			}
		case "reopen":
			if e.Role != "qa" || s.Status != "closed" || strings.TrimSpace(e.Note) == "" {
				return fail(fmt.Errorf("only QA can reopen closed with reason"))
			}
			s.Status = "open"
			s.Owner = ""
			s.Delivery = nil
			s.Review = nil
		case "note":
			if i == 0 || s.Status == "closed" || strings.TrimSpace(e.Note) == "" {
				return fail(fmt.Errorf("note requires active ticket and text"))
			}
		default:
			return fail(fmt.Errorf("unknown action"))
		}
	}
	if t.Events[0].Action != "new" {
		return State{}, fmt.Errorf("missing initial event")
	}
	return s, nil
}
func digest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected one JSON value")
	}
	return nil
}

// Encode the machine record as an invisible HTML comment. Escaping < and >
// via encoding/json prevents evidence from terminating the comment.
func encodeTicket(t Ticket) ([]byte, error) {
	s, err := replay(t)
	if err != nil {
		return nil, err
	}
	meta, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return nil, err
	}
	// A double hyphen is disallowed inside HTML comments.
	meta = bytes.ReplaceAll(meta, []byte("--"), []byte(`\u002d\u002d`))
	var b strings.Builder
	b.WriteString(marker)
	b.Write(meta)
	b.WriteString(markerEnd)
	b.Write(renderCurrent(t, s))
	b.WriteString("\n## 历史（不可覆盖）\n\n")
	for i, e := range t.Events {
		fmt.Fprintf(&b, "### %d. %s · %s · %s · %s\n\n", i+1, e.Action, e.Role, e.Actor, e.At)
		if e.Note != "" {
			fmt.Fprintf(&b, "%s\n\n", e.Note)
		}
		// Keep superseded requirements and verdicts readable, not just hidden.
		p := any(e.Issue)
		if e.Handoff != nil {
			p = e.Handoff
		}
		if e.Review != nil {
			p = e.Review
		}
		if e.Issue != nil || e.Handoff != nil || e.Review != nil {
			v, _ := json.MarshalIndent(p, "", "  ")
			fmt.Fprintf(&b, "    %s\n\n", strings.ReplaceAll(string(v), "\n", "\n    "))
		}
	}
	return []byte(b.String()), nil
}
func renderCurrent(t Ticket, s State) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n- ID: %s\n- 状态: %s · P%d · %s/%s/%s\n- 修订: %d\n- 研发: %s\n", s.Issue.Title, t.ID, s.Status, s.Issue.Priority, s.Issue.Kind, s.Issue.Area, s.Issue.Severity, len(t.Events), s.Owner)
	if t.LegacyHash != "" {
		fmt.Fprintf(&b, "- 旧工单: [归档](../%s.md)，SHA256 %s\n", t.ID, t.LegacyHash)
	}
	section := func(title string, pairs ...string) {
		fmt.Fprintf(&b, "\n## %s\n\n", title)
		for i := 0; i < len(pairs); i += 2 {
			fmt.Fprintf(&b, "### %s\n\n%s\n\n", pairs[i], pairs[i+1])
		}
	}
	x := s.Issue
	section("当前问题", "受测版本", x.TestedCommit, "模型与方式", x.Model+" / "+x.Mode, "目标", x.Goal, "可见输入", x.VisibleInputs, "复现步骤", x.Steps, "首次卡点", x.FirstFailure, "重试或绕路", x.Recovery, "实际结果", x.Actual, "用户影响", x.Impact, "证据", x.Evidence, "预期行为", x.Expected)
	section("当前验收", "正常", x.Acceptance.Normal, "异常", x.Acceptance.Negative, "回归", x.Acceptance.Regression, "验收方式", x.RequiredReview, "依赖", strings.Join(x.Dependencies, ", "))
	if s.Delivery != nil {
		h := s.Delivery
		section("最近研发交付", "裁决与提交", h.Decision+" / "+h.Commit, "原因", h.RootCause, "方案取舍", h.Alternatives, "改动", h.Changes, "验证", h.Verification, "剩余风险", h.Risks)
	}
	if s.Review != nil {
		r := s.Review
		section("最近测试裁决", "结果", r.Verdict+" / "+r.TestedCommit, "模型与方式", r.Model+" / "+r.Mode, "协助", r.Intervention, "正常", r.Results.Normal, "异常", r.Results.Negative, "回归", r.Results.Regression, "证据", r.Evidence, "理由", r.Reason)
	}
	return []byte(b.String())
}
func parseTicket(b []byte) (Ticket, error) {
	var t Ticket
	if !bytes.HasPrefix(b, []byte(marker)) {
		return t, fmt.Errorf("missing native ticket marker")
	}
	end := bytes.Index(b, []byte(markerEnd))
	if end < 0 {
		return t, fmt.Errorf("missing metadata end")
	}
	if err := decode(b[len(marker):end], &t); err != nil {
		return t, err
	}
	expected, err := encodeTicket(t)
	if err != nil {
		return t, err
	}
	if !bytes.Equal(b, expected) {
		return t, fmt.Errorf("ticket rendering differs from canonical event history; do not edit Markdown directly")
	}
	return t, nil
}
