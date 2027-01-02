package studio

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A numbered section is anchored by its episode, never by an old line offset.
// Directives contain plain text, not paths to open or instructions to execute.
// A heading needs a boundary. "第2集的钥匙" is a sentence, not a new section.
var episodeHeading = regexp.MustCompile(`^(?:(?:#{1,6}|[-*+])[\s　]+)?第[\s　]*([0-9]+|[零〇一二三四五六七八九十百千两]+)[\s　]*集(?:[\s　:：、·—–\-（(【《]|$)`)
var actHeading = regexp.MustCompile(`^#{1,6}\s+第\s*[0-9零〇一二三四五六七八九十百千两]+\s*(幕|阶段|篇|卷|单元|段)(?:[\s（(：:·—-]|$)`)
var draftName = regexp.MustCompile("^workspace/drafts/剧本/([0-9]+)\\.json$")

var chineseDigit = map[rune]int{'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
var chinesePlace = map[rune]int{'十': 10, '百': 100, '千': 1000}

func headingNumber(token string) int {
	if n, err := strconv.Atoi(token); err == nil {
		return n
	}
	// Digit strings (〇二) and conventional place values (一百零二).
	if !strings.ContainsAny(token, "十百千") {
		var number strings.Builder
		for _, c := range token {
			d, ok := chineseDigit[c]
			if !ok {
				return 0
			}
			number.WriteByte('0' + byte(d))
		}
		n, err := strconv.Atoi(number.String())
		if err != nil {
			return 0
		}
		return n
	}
	var total, digit int
	unit := 10000
	wroteZero := false
	for _, c := range token {
		if i, ok := chineseDigit[c]; ok {
			if digit > 0 || wroteZero && i == 0 {
				return 0
			}
			digit = i
			wroteZero = digit == 0
			continue
		}
		place := chinesePlace[c]
		if place == 0 || place >= unit || wroteZero {
			return 0
		}
		if digit == 0 {
			if total != 0 || place != 10 {
				return 0
			}
			digit = 1
		}
		total += digit * place
		unit, digit = place, 0
	}
	if wroteZero {
		return 0
	}
	return total + digit
}

type planSection struct {
	text            string
	lines           []int
	numbered        bool
	constraints     []string
	constraintLines []int
	diagnostics     []string
	preamble        string
	preambleLines   []int
	issue           string
}

func appliesTo(scope string, n int) (bool, bool) {
	if scope == "*" {
		return true, true
	}
	match := false
	for _, part := range strings.Split(scope, ",") {
		first, last, ranged := strings.Cut(part, "-")
		lo, err := strconv.Atoi(first)
		if err != nil || lo <= 0 {
			return false, false
		}
		hi := lo
		if ranged {
			hi, err = strconv.Atoi(last)
			if err != nil || hi < lo {
				return false, false
			}
		}
		match = match || lo <= n && n <= hi
	}
	return match, true
}

var scopeSeparators = strings.NewReplacer("，", ",", "、", ",", "—", "-", "–", "-", "－", "-")

// Keep the original line for exact readback. Only normalize scope delimiters.
// A missing body with a known scope can be diagnosed locally. If the scope
// itself cannot be established, no episode may silently discard the rule.
func directive(line string, number, row int) (applies bool, issue string) {
	parts := strings.Fields(line)
	if len(parts) < 2 || parts[0] != "@约束" {
		return true, fmt.Sprintf("规划第%d行应写 @约束 1,3-6 内容", row)
	}
	scope := scopeSeparators.Replace(parts[1])
	i := 2
	for i < len(parts) {
		next := scopeSeparators.Replace(parts[i])
		if !strings.HasSuffix(scope, ",") && !strings.HasSuffix(scope, "-") &&
			!strings.HasPrefix(next, ",") && !strings.HasPrefix(next, "-") {
			break
		}
		if strings.HasPrefix(next, "-") && len(next) > 1 && (next[1] < '0' || next[1] > '9') {
			// The body can open with an em dash or a quoted stage direction.
			break
		}
		scope += next
		i++
	}
	match, valid := appliesTo(scope, number)
	if !valid {
		return true, fmt.Sprintf("规划第%d行约束范围无效，请明确适用的集号", row)
	}
	if i == len(parts) {
		return match, fmt.Sprintf("规划第%d行约束缺少内容", row)
	}
	return match, ""
}

func selectPlan(text string, n int, requested []int) planSection {
	lines := strings.Split(text, "\n")
	result := planSection{lines: requested}
	bad := func(msg string) planSection {
		result.issue = msg
		return result
	}
	start, end := -1, len(lines)
	var preamble []string
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "@约束") {
			match, issue := directive(line, n, i+1)
			if issue != "" {
				result.diagnostics = append(result.diagnostics, issue)
				if match && result.issue == "" {
					result.issue = issue
				}
			} else if match {
				result.constraints = append(result.constraints, line)
				result.constraintLines = append(result.constraintLines, i+1)
			}
			continue
		}
		m := episodeHeading.FindStringSubmatch(line)
		if m == nil {
			if !result.numbered && line != "" {
				preamble = append(preamble, line)
				if len(result.preambleLines) == 0 {
					result.preambleLines = []int{i + 1, i + 1}
				}
				result.preambleLines[1] = i + 1
			}
			continue
		}
		result.numbered = true
		number := headingNumber(m[1])
		if number < 1 {
			return bad(fmt.Sprintf("规划第%d行集号无效", i+1))
		}
		if start >= 0 && end == len(lines) {
			end = i
		}
		if number == n {
			if start >= 0 {
				return bad(fmt.Sprintf("第%d集规划重复（第%d、%d行），请核对", n, start+1, i+1))
			}
			start = i
		}
	}
	if result.numbered {
		result.preamble = strings.Join(preamble, "\n")
		if start < 0 {
			return bad(fmt.Sprintf("未找到第%d集规划，请先补写这一集", n))
		}
		// A standalone act heading immediately before the next episode
		// belongs to the outline. Keep ordinary headings and prose intact.
		hasNext := end < len(lines)
		for end > start+1 {
			line := strings.TrimSpace(lines[end-1])
			if line != "" && !strings.HasPrefix(line, "@约束") && !(hasNext && actHeading.MatchString(line)) {
				break
			}
			end--
		}
		if len(requested) > 0 && !slices.Equal(requested, []int{start + 1, end}) {
			return bad(fmt.Sprintf("第%d集规划在第%d至%d行，请去掉 --plan-lines 按集号重取", n, start+1, end))
		}
		result.lines = []int{start + 1, end}
	} else {
		result.preambleLines = nil
		start = 0
		if len(requested) > 0 {
			if len(requested) != 2 || requested[0] < 1 || requested[1] < requested[0] || requested[1] > len(lines) {
				return bad("规划行号已失效，请重新定位")
			}
			start, end = requested[0]-1, requested[1]
		}
	}
	selected := []string{}
	for _, line := range lines[start:end] {
		if !strings.HasPrefix(strings.TrimSpace(line), "@约束") {
			selected = append(selected, line)
		}
	}
	result.text = strings.Join(selected, "\n")
	return result
}

// Store provenance only inside the private draft. Adding links to creative
// objects would also make cited workspace Markdown visible in exports.
type draftBudget struct {
	SceneMS     map[string]int `json:"sceneMs"`
	EpisodeHash string         `json:"episodeHash"`
}

type draftTrial struct {
	Scope       string `json:"scope,omitempty"`
	TrialMS     int    `json:"trialMs"`
	EpisodeHash string `json:"episodeHash"`
}

type draftPlanning struct {
	NoPlan       bool
	NoPrevious   bool
	TargetMS     int `json:"targetMs,omitempty"`
	Trial        *draftTrial
	Budget       *draftBudget
	Previous     *checkoutBasis
	SourceIDs    map[string]string
	WholeInputs  []string
	Config       string
	NoteLines    map[string][]int
	NoteSections map[string][]string
	Plan         string
	Version      int
	Lines        []int
	Inputs       map[string]int
	Notes        []string
	Scopes       map[string][]string
}

type planningPaths struct {
	Config string `json:"config"`
	Plan   string `json:"plan,omitempty"`
}

// A saved config is evidence in its own right, even before a plan exists.
// Never infer either path from an unversioned reference or a draft filename.
func (s *session) savedPlanningPaths(draft *Object) planningPaths {
	body := readContextDraft(draft)
	if body == nil || body.Planning == nil {
		return planningPaths{}
	}
	p := body.Planning
	valid := func(path string, version int) bool {
		return strings.HasPrefix(path, "workspace/") && notePath(path) && draftNumber(path) == 0 &&
			version > 0 && s.revision(path, draft.Commit, version) != nil
	}
	if !valid(p.Config, p.Inputs[p.Config]) {
		return planningPaths{}
	}
	paths := planningPaths{Config: p.Config}
	if !p.NoPlan && p.Plan != p.Config && valid(p.Plan, p.Version) {
		paths.Plan = p.Plan
	}
	return paths
}

// Project-wide consumers pass nil. An episode may prefer its own saved
// inputs, but a plan can never determine the config of an unrelated draft.
func (s *session) planningPaths(r M, draft *Object) (planningPaths, []planningPaths) {
	saved := s.savedPlanningPaths(draft)
	config, plan := saved.Config, saved.Plan
	if r["config"] != nil {
		config = need(r, "config")
		ensure(notePath(config) && strings.HasPrefix(config, "workspace/"), "expected internal note path")
		ensure(draftNumber(config) == 0, "config must not be an episode draft")
		if config != saved.Config {
			plan = ""
		}
	}
	if r["plan"] != nil {
		plan = need(r, "plan")
		ensure(notePath(plan) && strings.HasPrefix(plan, "workspace/"), "expected internal note path")
	}
	noPlan := r["noPlan"] == true
	if noPlan {
		plan = ""
	}
	if config != "" && (noPlan || plan != "") {
		return planningPaths{config, plan}, nil
	}

	// Group by config first. A draft without a plan contributes a config,
	// not an additional plan choice alongside real plans for that config.
	plans := map[string][]string{}
	for _, id := range s.log.order {
		if draftNumber(id) == 0 {
			continue
		}
		p := s.savedPlanningPaths(s.get(id, s.at))
		if p.Config == "" || config != "" && p.Config != config {
			continue
		}
		list := plans[p.Config]
		if !noPlan && p.Plan != "" && !slices.Contains(list, p.Plan) {
			list = append(list, p.Plan)
		}
		plans[p.Config] = list
	}
	configs := slices.Sorted(maps.Keys(plans))
	if config == "" {
		switch len(configs) {
		case 0:
			config = "workspace/创作配置.json"
		case 1:
			config = configs[0]
		}
	}
	if len(configs) > 1 || plan == "" && len(plans[config]) > 1 {
		var choices []planningPaths
		for _, path := range configs {
			if len(plans[path]) == 0 {
				choices = append(choices, planningPaths{Config: path})
			}
			for _, name := range plans[path] {
				choices = append(choices, planningPaths{path, name})
			}
		}
		return planningPaths{Config: config}, choices
	}
	if !noPlan && plan == "" {
		plan = "workspace/分集规划.md"
		if len(plans[config]) == 1 {
			plan = plans[config][0]
		}
	}
	return planningPaths{config, plan}, nil
}

// Only named top-level operational fields are outside the writing brief.
// Unknown settings, user requirements (including nested keys) and links
// remain dependencies. Opaque or malformed notes are compared verbatim.
func creativeConfig(o *Object) string {
	text := str(o.Fields, "text")
	var content any = text
	if settings, err := Parse([]byte(text)); err == nil {
		for _, key := range []string{"创作工具", "交稿日期", "交付日期", "导出说明", "交稿说明"} {
			delete(settings, key)
		}
		content = settings
	}
	return hash([]byte(enc([]any{content, o.Refs})))
}

func expectedCount(config *Object) (int, string) {
	if config == nil {
		return 0, "未找到创作配置"
	}
	settings, err := Parse([]byte(str(config.Fields, "text")))
	if err != nil {
		return 0, "创作配置不是可读取的 JSON 对象"
	}
	request, _ := settings["用户要求"].(M)
	count := 0
	for _, obj := range []M{settings, request} {
		value, ok := obj["集数"]
		if !ok {
			continue
		}
		var text string
		switch v := value.(type) {
		case json.Number:
			text = v.String()
		case string:
			text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "集"))
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			return 0, "集数未明确，请填写正整数或如 6集"
		}
		if count > 0 && count != n {
			return 0, "集数与用户要求.集数不一致"
		}
		count = n
	}
	if count == 0 {
		return 0, "未指定集数"
	}
	return count, ""
}

func selectedLines(text string, bounds []int) (string, bool) {
	lines := strings.Split(text, "\n")
	if len(bounds) != 2 || bounds[0] < 1 || bounds[1] < bounds[0] || bounds[1] > len(lines) {
		return "", false
	}
	return strings.Join(lines[bounds[0]-1:bounds[1]], "\n"), true
}

func draftPath(number int) string {
	return fmt.Sprintf("workspace/drafts/剧本/%02d.json", number)
}

func draftNumber(id string) int {
	parts := draftName.FindStringSubmatch(id)
	if parts == nil {
		return 0
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n <= 0 || fmt.Sprintf("%02d", n) != parts[1] {
		return 0
	}
	return n
}

// A confirmation of episode N can update its automatic N-1 pin or timing metadata without
// changing anything read by N+1. Compare the saved objects, including all
// scene fields, sources and other inputs. Never rewrite historical pins.
func onlyContinuityMetadataChanged(before, after *Object, previous string) bool {
	var versions [2]int64
	var targets [2]string
	var normalized [2]Object
	var trials, pins [2]string
	for i, o := range []*Object{before, after} {
		if o == nil || o.Kind != "note" {
			return false
		}
		body, err := Parse([]byte(str(o.Fields, "text")))
		if err != nil {
			return false
		}
		episode, _ := body["episode"].(M)
		plan, _ := body["planning"].(M)
		inputs, _ := plan["inputs"].(M)
		pins[i] = enc([]any{inputs[previous], plan["previous"]})
		trials[i] = enc([]any{plan["trial"], plan["budget"], plan["targetMs"]})
		delete(plan, "budget")
		delete(plan, "targetMs")
		delete(plan, "trial")
		pin, ok := inputs[previous].(json.Number)
		if official, exists := plan["previous"].(M); exists {
			if ok || str(official, "target") == "" || str(official, "project") == "" || str(official, "editHead") == "" || str(official, "snapshot") == "" {
				return false
			}
			targets[i] = enc([]any{official["project"], official["target"]})
			pin, ok = official["at"].(json.Number)
			delete(plan, "previous")
		}
		if len(episode) == 0 {
			return false
		}
		if previous != "" || ok || targets[i] != "" {
			if !ok {
				return false
			}
			versions[i], err = pin.Int64()
			if err != nil || versions[i] < 1 {
				return false
			}
			delete(inputs, previous)
		}
		normalized[i] = *o
		normalized[i].Commit, normalized[i].Version = 0, 0
		normalized[i].Fields = maps.Clone(o.Fields)
		normalized[i].Fields["text"] = body
	}
	pinAdvanced := versions[1] > versions[0]
	trialOnly := pins[1] == pins[0] && trials[1] != trials[0]
	return targets[0] == targets[1] && (pinAdvanced || trialOnly) && reflect.DeepEqual(normalized[0], normalized[1])
}

// Compare the relevant section to the saved input, even across a cold start.
// Invalid private scratch notes are review items, never fatal to handoff.
func (s *session) draftReview(o *Object, n int) M {
	var payload struct {
		Planning *draftPlanning
		Basis    *checkoutBasis
	}
	if json.Unmarshal([]byte(str(o.Fields, "text")), &payload) != nil || payload.Planning == nil {
		return M{"untracked": true}
	}
	p := payload.Planning
	if p.NoPrevious && p.Previous != nil {
		return M{"untracked": true}
	}
	if p.NoPlan {
		if p.Plan != "" || p.Version != 0 || len(p.Lines) != 0 || p.Inputs[p.Config] < 1 || draftNumber(p.Config) != 0 {
			return M{"untracked": true}
		}
	} else if !strings.HasPrefix(p.Plan, "workspace/") || !notePath(p.Plan) || p.Version < 1 || len(p.Inputs) == 0 || (len(p.Lines) != 0 && (len(p.Lines) != 2 || p.Lines[0] < 1 || p.Lines[1] < p.Lines[0])) {
		return M{"untracked": true}
	}
	changed := []string{}
	if b := payload.Basis; b != nil {
		if b.Project != s.uid || b.At < 1 || b.At > o.Commit || b.EditHead == "" || b.EditHead != s.editHead(b.At) || len(p.SourceIDs) == 0 {
			return M{"untracked": true}
		}
		ids := map[string]bool{b.Target: true}
		for _, id := range p.SourceIDs {
			rev := s.revision(id, b.At, 0)
			if rev == nil || rev.Root != b.Target || rev.Kind != "paragraph" {
				return M{"untracked": true}
			}
			ids[id], ids[rev.Parent] = true, true
		}
		for id := range ids {
			rev := s.revision(id, b.At, 0)
			if rev == nil || rev.After != len(s.log.versions[id]) || s.dirty(id) {
				changed = append(changed, id)
			}
		}
	}
	if b := p.Previous; b != nil {
		if b.Project != s.uid || b.At < 1 || b.At > o.Commit || b.EditHead == "" || b.EditHead != s.editHead(b.At) || n < 2 {
			return M{"untracked": true}
		}
		ep := s.find(b.Target, b.At, 0)
		if ep == nil || ep.Kind != "episode" {
			return M{"untracked": true}
		}
		parent := s.get(ep.Parent, b.At)
		idx := map[string]*Object{}
		if position(parent, ep.ID) != n-1 || s.fingerprint(ep, s.assemble(ep, b.At, idx), b.At) != b.Snapshot {
			return M{"untracked": true}
		}
		idx[""] = parent
		for _, part := range idx {
			if s.dirty(part.ID) || len(s.log.versions[part.ID]) != part.Version {
				changed = append(changed, b.Target)
				break
			}
		}
	}
	preambleChanged := false
	if !p.NoPlan {
		old := s.find(p.Plan, o.Commit, p.Version)
		cur := s.find(p.Plan, s.at, 0)
		if old == nil || cur == nil || s.dirty(p.Plan) {
			changed = append(changed, p.Plan)
		} else if cur.Version != p.Version {
			before := selectPlan(str(old.Fields, "text"), n, p.Lines)
			after := selectPlan(str(cur.Fields, "text"), n, p.Lines)
			preambleChanged = before.preamble != after.preamble
			if slices.Contains(p.WholeInputs, p.Plan) || before.issue != "" || after.issue != "" || before.numbered != after.numbered ||
				before.text != after.text || !slices.Equal(before.constraints, after.constraints) || !slices.Equal(old.Refs, cur.Refs) {
				changed = append(changed, p.Plan)
			}
		}
	}
	for path, lines := range p.NoteLines {
		original := s.find(path, o.Commit, p.Inputs[path])
		if !slices.Contains(p.Notes, path) || p.Inputs[path] < 1 || original == nil {
			return M{"untracked": true}
		}
		if _, ok := selectedLines(str(original.Fields, "text"), lines); !ok {
			return M{"untracked": true}
		}
	}
	originalSections := make(map[string][]string, len(p.NoteSections))
	for path, names := range p.NoteSections {
		_, byLine := p.NoteLines[path]
		if byLine || !isWorkspaceNote(path) || !slices.Contains(p.Notes, path) || p.Inputs[path] < 1 {
			return M{"untracked": true}
		}
		original := s.find(path, o.Commit, p.Inputs[path])
		if original == nil {
			return M{"untracked": true}
		}
		sections, err := SelectNoteSections(str(original.Fields, "text"), names)
		if err != nil {
			return M{"untracked": true}
		}
		originalSections[path] = sections
	}
	noteChanges := M{}
	for path, version := range p.Inputs {
		if !strings.HasPrefix(path, "workspace/") || !notePath(path) || version < 1 || path == o.ID {
			return M{"untracked": true}
		}
		if s.dirty(path) || s.revision(path, o.Commit, version) == nil {
			changed = append(changed, path)
		} else if len(s.log.versions[path]) != version {
			before, after := s.find(path, o.Commit, version), s.find(path, s.at, 0)
			if after == nil {
				changed = append(changed, path)
				continue
			}
			whole := slices.Contains(p.WholeInputs, path)
			if whole || slices.Contains(p.Notes, path) {
				change, needsReview := noteChange(before, after, p.NoteLines[path], p.NoteSections[path], originalSections[path], whole)
				noteChanges[path] = change
				if needsReview {
					changed = append(changed, path)
				}
				continue
			}
			if path == p.Config && draftNumber(path) == 0 && creativeConfig(before) == creativeConfig(after) {
				continue
			}
			if n > 1 && draftNumber(path) == n-1 {
				previous := ""
				if n > 2 {
					previous = draftPath(n - 2)
				}
				if onlyContinuityMetadataChanged(before, after, previous) {
					continue
				}
			}
			changed = append(changed, path)
		}
	}
	slices.Sort(changed)
	out := M{"plan": p.Plan, "config": p.Config, "version": p.Version, "changed": changed, "needsReview": len(changed) > 0}
	if len(noteChanges) != 0 {
		out["noteChanges"] = noteChanges
	}
	if preambleChanged {
		out["preambleChanged"] = true
	}
	return out
}

func (s *session) draftProgress(limit int) M {
	present := map[int]bool{}
	issues := []int{}
	var preambles []int
	var adopted []M
	for _, id := range s.log.order {
		n := draftNumber(id)
		if n == 0 {
			continue
		}
		present[n] = true
		draft := s.get(id, s.at)
		review := s.draftReview(draft, n)
		if d := readContextDraft(draft); d != nil && d.Planning != nil && d.Planning.Previous != nil && review["untracked"] != true {
			b := d.Planning.Previous
			adopted = append(adopted, M{"number": n, "previousEpisode": b.Target, "at": b.At})
		}
		if review["preambleChanged"] == true {
			preambles = append(preambles, n)
		}
		if s.dirty(id) || review["untracked"] == true || review["needsReview"] == true {
			issues = append(issues, n)
		}
	}
	if len(present) == 0 {
		return nil
	}
	next := 1
	for present[next] {
		next++
	}
	slices.Sort(issues)
	out := M{"saved": len(present), "firstMissing": next}
	sampleRows(out, "review", "reviewCount", issues, limit)
	if conflicts := s.draftKeyConflicts(0, nil); len(conflicts) > 0 {
		sampleRows(out, "keyConflicts", "keyConflictCount", conflicts, limit)
	}
	if len(adopted) > 0 {
		sampleRows(out, "continuations", "continuationCount", adopted, limit)
	}
	if len(preambles) > 0 {
		slices.Sort(preambles)
		sampleRows(out, "preambleChanged", "preambleChangedCount", preambles, limit)
	}
	return out
}

// Coverage describes saved headings, never a claim that a story or even an
// outline is finished. Compute ranges from the headings, not from a count
// supplied in a free-form note. A large number cannot expand the result.
func (s *session) planProgress(paths planningPaths, limit int) M {
	configID, planID := paths.Config, paths.Plan
	plan := s.find(planID, s.at, 0)
	if plan == nil {
		return nil
	}
	want, reason := expectedCount(s.find(configID, s.at, 0))
	numbers := []int{}
	counts := map[int]int{}
	badLines := []int{}
	text := str(plan.Fields, "text")
	section := selectPlan(text, 0, nil)
	for i, line := range strings.Split(text, "\n") {
		m := episodeHeading.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		n := headingNumber(m[1])
		if n <= 0 {
			badLines = append(badLines, i+1)
			continue
		}
		if counts[n] == 0 {
			numbers = append(numbers, n)
		}
		counts[n]++
	}
	if len(numbers) == 0 && len(badLines) == 0 && len(section.diagnostics) == 0 {
		return nil
	}
	slices.Sort(numbers)
	missing := [][]int{}
	duplicates := []int{}
	excess := []int{}
	prev := 0
	total := 0
	for _, n := range numbers {
		if counts[n] > 1 {
			duplicates = append(duplicates, n)
		}
		if want > 0 && n > want {
			excess = append(excess, n)
			continue
		}
		if n-prev > 1 {
			missing = append(missing, []int{prev + 1, n - 1})
		}
		prev = n
		total++
	}
	out := M{"plan": planID, "config": configID, "numbered": len(numbers), "version": plan.Version, "pending": s.dirty(planID) || s.dirty(configID)}
	if len(section.preambleLines) > 0 {
		out["preambleLines"] = section.preambleLines
	}
	if len(section.diagnostics) > 0 {
		sampleRows(out, "constraintIssues", "constraintIssueCount", section.diagnostics, limit)
	}
	if want == 0 {
		out["expectedUnknown"] = reason
	}
	if want > 0 {
		out["expected"], out["unplanned"] = want, want-total
		if prev < want {
			missing = append(missing, []int{prev + 1, want})
		}
	}
	sampleRows(out, "gaps", "gapCount", missing, limit)
	sampleRows(out, "duplicates", "duplicateCount", duplicates, limit)
	if len(badLines) > 0 {
		sampleRows(out, "invalidLines", "invalidCount", badLines, limit)
	}
	if len(excess) > 0 {
		sampleRows(out, "outOfRange", "outOfRangeCount", excess, limit)
	}
	return out
}

// These links are deliberately read from the private draft and the original
// assembly receipt, never from the public screenplay's noteRefs.
func (s *session) creativeBasis(draft *Object) M {
	n := draftNumber(draft.ID)
	d := readContextDraft(draft)
	if n == 0 || d == nil || d.Planning == nil {
		return nil
	}
	review := s.draftReview(draft, n)
	if review["untracked"] == true {
		return nil
	}
	p := d.Planning
	for _, path := range p.Notes {
		if p.Inputs[path] < 1 {
			return nil
		}
	}
	basis := M{"draft": draft.ID, "draftVersion": draft.Version, "number": n,
		"inputs": p.Inputs, "notes": p.Notes, "config": p.Config, "previous": p.Previous,
		"noteLines": p.NoteLines, "scopes": p.Scopes, "changed": review["changed"], "needsReview": review["needsReview"]}
	if len(p.NoteSections) != 0 {
		basis["noteSections"] = p.NoteSections
	}
	if len(p.WholeInputs) != 0 {
		basis["wholeInputs"] = p.WholeInputs
	}
	if changes, ok := review["noteChanges"]; ok {
		basis["noteChanges"] = changes
	}
	if p.NoPlan {
		basis["noPlan"] = true
	} else {
		var section planSection
		if plan := s.find(p.Plan, draft.Commit, p.Version); plan != nil {
			section = selectPlan(str(plan.Fields, "text"), n, p.Lines)
		}
		basis["plan"], basis["planVersion"] = p.Plan, p.Version
		basis["lines"], basis["constraintLines"] = section.lines, section.constraintLines
	}
	if p.NoPrevious {
		basis["noPrevious"] = true
	}
	if p.TargetMS > 0 && p.TargetMS <= maxDurationMs {
		basis["targetMs"] = p.TargetMS
	}
	if t := p.Trial; t != nil && t.TrialMS > 0 && t.TrialMS <= maxDurationMs && validDigest(t.EpisodeHash) &&
		(t.Scope == "" || t.Scope == "speech" || t.Scope == "performance") {
		basis["draftTrial"] = t
	}
	if b := p.Budget; b != nil && validDigest(b.EpisodeHash) && len(b.SceneMS) > 0 {
		remaining, total := len(b.SceneMS), 0
		for _, scene := range d.Episode.Scenes {
			if ms, ok := b.SceneMS[scene.Key]; ok && ms > 0 && ms <= maxDurationMs-total {
				remaining--
				total += ms
			}
		}
		if remaining == 0 {
			basis["draftBudget"] = b
		}
	}
	return basis
}

// A short key is unique only within its product. Pair the actual episode ID
// in the assembly record with the draft version used in that same transaction.
func (s *session) eachAssembly(target string, visit func(ep, draft *Object)) {
	at := 0
	if target != "" {
		at = s.log.versions[target][0].seq
	}
	for _, id := range s.log.order {
		first := s.log.versions[id][0]
		if first.Kind != "note" || at != 0 && first.seq != at || !isWorkspaceNote(id) {
			continue
		}
		record := s.find(id, first.seq, 1)
		episodes := map[string]*Object{}
		for _, link := range record.Refs {
			if link.Kind != "about" || target != "" && link.Target != target {
				continue
			}
			if item := s.revision(link.Target, record.Commit, 1); item != nil && item.Kind == "episode" && item.seq == record.Commit {
				ep := s.get(link.Target, record.Commit)
				episodes[ep.Key] = ep
			}
		}
		if len(episodes) == 0 {
			continue
		}
		for _, link := range record.Refs {
			if link.Kind != "uses" || draftNumber(link.Target) == 0 {
				continue
			}
			draft := s.find(link.Target, link.At, link.Version)
			if draft != nil {
				if d := readContextDraft(draft); d != nil && episodes[d.Episode.Key] != nil {
					visit(episodes[d.Episode.Key], draft)
				}
			}
		}
	}
}

// A board is listed for inspection, not asserted to have changed. Only
// explicit board-to-episode bindings count, even when several cuts coexist.
func (s *session) memoryUses(path string, offset, limit int) M {
	ensure(strings.HasPrefix(path, "workspace/") && notePath(path), "memory requires a workspace note")
	ensure(offset >= 0, "negative offset")
	note := s.get(path, s.at)
	ensure(note.Kind == "note", "memory requires a workspace note")
	boards := map[string][]string{}
	for _, id := range s.log.order {
		if s.log.versions[id][0].Kind == "storyboard" {
			if b := s.get(id, s.at).Basis; b != nil {
				boards[b.Target] = append(boards[b.Target], id)
			}
		}
	}
	rows := []M{}
	add := func(ep, draft *Object) {
		d := readContextDraft(draft)
		if d == nil || d.Planning == nil {
			return
		}
		p := d.Planning
		v := p.Inputs[path]
		if path == p.Plan {
			v = p.Version
		}
		if v == 0 {
			return
		}
		n := draftNumber(draft.ID)
		review := s.draftReview(draft, n)
		changed, ok := review["changed"].([]string)
		if !ok {
			return
		}
		row := M{"number": n, "draft": draft.ID, "draftVersion": draft.Version,
			"version": v, "needsReview": slices.Contains(changed, path)}
		if lines := p.NoteLines[path]; len(lines) > 0 {
			row["lines"] = lines
		}
		if sections := p.NoteSections[path]; len(sections) != 0 {
			row["sections"] = sections
		}
		if slices.Contains(p.WholeInputs, path) {
			row["wholeInput"] = true
		}
		if changes, ok := review["noteChanges"].(M); ok && changes[path] != nil {
			row["change"] = changes[path]
		}
		if keys := p.Scopes[path]; len(keys) != 0 {
			row["keys"] = keys
		}
		if ep != nil {
			row["episode"], row["screenplay"] = ep.ID, ep.Root
			row["boards"] = append([]string{}, boards[ep.ID]...)
		}
		rows = append(rows, row)
	}
	for _, id := range s.log.order {
		if draftNumber(id) > 0 {
			add(nil, s.get(id, s.at))
		}
	}
	s.eachAssembly("", add)
	out := M{"at": s.at, "memory": path, "currentVersion": note.Version, "pending": s.dirty(path), "total": len(rows)}
	start := min(offset, len(rows))
	end := start + min(limit, len(rows)-start)
	out["items"] = rows[start:end]
	if end < len(rows) {
		out["nextOffset"] = end
	}
	return out
}
