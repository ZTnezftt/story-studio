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
var episodeHeading = regexp.MustCompile("^\\s*(?:(?:#{1,6}|[-*])\\s+)?第\\s*([0-9]+)\\s*集")
var actHeading = regexp.MustCompile(`^#{1,6}\s+第\s*[0-9零〇一二三四五六七八九十百千两]+\s*(幕|阶段|篇|卷|单元|段)(?:[\s（(：:·—-]|$)`)
var draftName = regexp.MustCompile("^workspace/drafts/剧本/([0-9]+)\\.json$")

type planSection struct {
	text            string
	lines           []int
	numbered        bool
	constraints     []string
	constraintLines []int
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

func selectPlan(text string, n int, requested []int) planSection {
	lines := strings.Split(text, "\n")
	result := planSection{lines: requested}
	bad := func(msg string) planSection { return planSection{issue: msg} }
	start, end := -1, len(lines)
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "@约束") {
			parts := strings.Fields(line)
			if len(parts) < 3 || parts[0] != "@约束" {
				return bad(fmt.Sprintf("规划第%d行应写 @约束 1,3-6 内容", i+1))
			}
			match, valid := appliesTo(parts[1], n)
			if !valid {
				return bad(fmt.Sprintf("规划第%d行约束范围无效", i+1))
			}
			if match {
				result.constraints = append(result.constraints, line)
				result.constraintLines = append(result.constraintLines, i+1)
			}
			continue
		}
		m := episodeHeading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		result.numbered = true
		number, err := strconv.Atoi(m[1])
		if err != nil || number < 1 {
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
type draftPlanning struct {
	Plan    string
	Version int
	Lines   []int
	Inputs  map[string]int
	Notes   []string
	Scopes  map[string][]string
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

// A confirmation of episode N can update its automatic N-1 pin without
// changing anything read by N+1. Compare the saved objects, including all
// scene fields, sources and other inputs. Never rewrite historical pins.
func onlyContinuityPinChanged(before, after *Object, previous string) bool {
	var versions [2]int64
	var normalized [2]Object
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
		pin, ok := inputs[previous].(json.Number)
		if !ok || len(episode) == 0 {
			return false
		}
		versions[i], err = pin.Int64()
		if err != nil || versions[i] < 1 {
			return false
		}
		delete(inputs, previous)
		normalized[i] = *o
		normalized[i].Commit, normalized[i].Version = 0, 0
		normalized[i].Fields = maps.Clone(o.Fields)
		normalized[i].Fields["text"] = body
	}
	return versions[1] > versions[0] && reflect.DeepEqual(normalized[0], normalized[1])
}

// Compare the relevant section to the saved input, even across a cold start.
// Invalid private scratch notes are review items, never fatal to handoff.
func (s *session) draftReview(o *Object, n int) M {
	var payload struct{ Planning *draftPlanning }
	if json.Unmarshal([]byte(str(o.Fields, "text")), &payload) != nil || payload.Planning == nil {
		return M{"untracked": true}
	}
	p := payload.Planning
	if !strings.HasPrefix(p.Plan, "workspace/") || !notePath(p.Plan) || p.Version < 1 || len(p.Inputs) == 0 || (len(p.Lines) != 0 && (len(p.Lines) != 2 || p.Lines[0] < 1 || p.Lines[1] < p.Lines[0])) {
		return M{"untracked": true}
	}
	changed := []string{}
	old := s.find(p.Plan, o.Commit, p.Version)
	cur := s.find(p.Plan, s.at, 0)
	if old == nil || cur == nil || s.dirty(p.Plan) {
		changed = append(changed, p.Plan)
	} else if cur.Version != p.Version {
		before := selectPlan(str(old.Fields, "text"), n, p.Lines)
		after := selectPlan(str(cur.Fields, "text"), n, p.Lines)
		if before.issue != "" || after.issue != "" || !before.numbered || !after.numbered ||
			before.text != after.text || !slices.Equal(before.constraints, after.constraints) || !slices.Equal(old.Refs, cur.Refs) {
			changed = append(changed, p.Plan)
		}
	}
	for path, version := range p.Inputs {
		if !strings.HasPrefix(path, "workspace/") || !notePath(path) || version < 1 || path == o.ID {
			return M{"untracked": true}
		}
		if s.dirty(path) || s.revision(path, o.Commit, version) == nil {
			changed = append(changed, path)
		} else if len(s.log.versions[path]) != version {
			if n > 2 && draftNumber(path) == n-1 && !slices.Contains(p.Notes, path) &&
				onlyContinuityPinChanged(s.find(path, o.Commit, version), s.find(path, s.at, 0), fmt.Sprintf("workspace/drafts/剧本/%02d.json", n-2)) {
				continue
			}
			changed = append(changed, path)
		}
	}
	slices.Sort(changed)
	return M{"plan": p.Plan, "version": p.Version, "changed": changed, "needsReview": len(changed) > 0}
}

func (s *session) draftProgress(limit int) M {
	present := map[int]bool{}
	issues := []int{}
	for _, id := range s.log.order {
		n := draftNumber(id)
		if n == 0 {
			continue
		}
		present[n] = true
		review := s.draftReview(s.get(id, s.at), n)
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
	return out
}

// Coverage describes saved headings, never a claim that a story or even an
// outline is finished. Compute ranges from the headings, not from a count
// supplied in a free-form note. A large number cannot expand the result.
func (s *session) planProgress(limit int) M {
	const configID = "workspace/创作配置.json"
	const planID = "workspace/分集规划.md"
	plan := s.find(planID, s.at, 0)
	if plan == nil {
		return nil
	}
	want := 0
	if config := s.find(configID, s.at, 0); config != nil {
		var settings struct {
			Count   int `json:"集数"`
			Request struct {
				Count int `json:"集数"`
			} `json:"用户要求"`
		}
		if json.Unmarshal([]byte(str(config.Fields, "text")), &settings) == nil {
			want = settings.Request.Count
			if want == 0 {
				want = settings.Count
			}
		}
	}
	numbers := []int{}
	counts := map[int]int{}
	badLines := []int{}
	for i, line := range strings.Split(str(plan.Fields, "text"), "\n") {
		m := episodeHeading.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n <= 0 {
			badLines = append(badLines, i+1)
			continue
		}
		if counts[n] == 0 {
			numbers = append(numbers, n)
		}
		counts[n]++
	}
	if len(numbers) == 0 && len(badLines) == 0 {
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
	out := M{"numbered": len(numbers), "version": plan.Version, "pending": s.dirty(planID) || s.dirty(configID)}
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
	var section planSection
	if plan := s.find(p.Plan, draft.Commit, p.Version); plan != nil {
		section = selectPlan(str(plan.Fields, "text"), n, p.Lines)
	}
	return M{"lines": section.lines, "constraintLines": section.constraintLines,
		"draft": draft.ID, "draftVersion": draft.Version, "number": n,
		"plan": p.Plan, "planVersion": p.Version, "inputs": p.Inputs, "notes": p.Notes,
		"scopes": p.Scopes, "changed": review["changed"], "needsReview": review["needsReview"]}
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
