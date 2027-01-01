package studio

import (
	"iter"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Source locations are computed for shot-context and rebind preview only.
// They are navigation aids, never saved links or judgments about a cut.
type cutSources struct {
	*cutReview
	script  *shotScript
	byBlock map[string]map[int]bool
}

// A shot can have both a confirmed link and an automatic location. The
// explicit link takes priority, including when comparing two board orders.
func (c *cutSources) mark(key string, shot int, explicit bool) {
	if c.byBlock[key] == nil {
		c.byBlock[key] = map[int]bool{}
	}
	c.byBlock[key][shot] = c.byBlock[key][shot] || explicit
}

func (c *cutSources) locateChange(delta M, previous *cutSources) {
	x := c.script
	key := str(delta, "key")
	locations := map[int]bool{}
	maps.Copy(locations, c.byBlock[key])
	if previous != nil && len(previous.byBlock[key]) > 0 {
		ids := map[string]bool{}
		for n, explicit := range previous.byBlock[key] {
			ids[str(previous.rows[n-1], "id")] = explicit
		}
		for i, row := range c.rows {
			if explicit, ok := ids[str(row, "id")]; ok {
				locations[i+1] = locations[i+1] || explicit
			}
		}
	}
	shots := slices.Sorted(maps.Keys(locations))
	if len(shots) > 0 {
		delta["scope"], delta["shots"] = "shots", shots
		var suggested []int
		for _, n := range shots {
			if !locations[n] {
				suggested = append(suggested, n)
			}
		}
		if len(suggested) > 0 {
			delta["suggestedShots"] = suggested
		}
		return
	}
	scene := ""
	if delta["type"] == "scene" {
		scene = key
	} else if delta["type"] == "block" {
		if node := x.byKey[key]; node != nil {
			scene = x.byID[node.Parent].Key
		} else if next, _ := delta["after"].(M); next != nil {
			scene = str(next, "scene")
		}
	}
	if scene != "" {
		delta["scope"], delta["scene"] = "scene", scene
	} else {
		delta["scope"] = "episode"
	}
}

// Keep word and numeric boundaries. A change in punctuation in a word,
// date, price or identifier can change what the speaker is saying.
func wordRune(r rune) bool {
	return unicode.IsNumber(r) || unicode.IsMark(r) || unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

func normalized(text string) ([]rune, []int) {
	var letters []rune
	var offsets []int
	raw := []rune(text)
	pause := func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("，。、；：！？…“”‘’「」『』,.!?;:\"", r)
	}
	// Treat a run as one boundary. Testing only the immediate neighbours
	// silently joined numbers in "3. 5" and words in "can, not".
	for i := 0; i < len(raw); {
		if !pause(raw[i]) {
			letters = append(letters, raw[i])
			offsets = append(offsets, i)
			i++
			continue
		}
		start := i
		for i < len(raw) && pause(raw[i]) {
			i++
		}
		if start == 0 || i == len(raw) || !wordRune(raw[start-1]) || !wordRune(raw[i]) {
			continue
		}
		for j := start; j < i; j++ {
			r := raw[j]
			if unicode.IsSpace(r) {
				if j > start && unicode.IsSpace(raw[j-1]) {
					continue
				}
				r = ' '
			}
			letters = append(letters, r)
			offsets = append(offsets, j)
		}
	}
	return letters, offsets
}

// A substring can start or end inside a sentence, not inside a word,
// decimal or code. Explicit audio links are retained even without spans.
func insideTerm(text []rune, pos int) bool {
	if pos <= 0 || pos >= len(text) {
		return false
	}
	left, right := text[pos-1], text[pos]
	const separators = ".,:/_'’‑-．，：／"
	return wordRune(left) && (wordRune(right) || strings.ContainsRune("+#%％", right)) ||
		unicode.IsNumber(right) && (unicode.Is(unicode.Sc, left) || strings.ContainsRune("+-−", left)) ||
		wordRune(right) && strings.ContainsRune(separators, left) && pos >= 2 && wordRune(text[pos-2]) ||
		wordRune(left) && strings.ContainsRune(separators, right) && pos+1 < len(text) && wordRune(text[pos+1])
}

type textPoint struct {
	key    string
	lo, hi int
}
type speechRun struct {
	scene, speaker string
	text           []rune
	points         []textPoint
}
type speechMatch []textPoint

func (x *shotScript) speechRuns() []speechRun {
	var runs []speechRun
	adjacent := false
	for _, b := range x.ordered {
		if b.Kind != "block" || !spokenBlock(str(b.Fields, "kind")) {
			adjacent = false
			continue
		}
		name := str(b.Fields, "speaker")
		if name == "" && b.Fields["kind"] == "narration" {
			name = "旁白"
		}
		text := str(b.Fields, "text")
		letters, offsets := normalized(text)
		if len(letters) == 0 {
			continue
		}
		if adjacent {
			last := &runs[len(runs)-1]
			adjacent = last.speaker == name && !(wordRune(letters[0]) && wordRune(last.text[len(last.text)-1]))
		}
		if !adjacent {
			runs = append(runs, speechRun{scene: x.byID[b.Parent].Key, speaker: name})
		}
		adjacent = true
		run := &runs[len(runs)-1]
		run.text = append(run.text, letters...)
		offsets[0] = 0
		offsets = append(offsets, len([]rune(text)))
		for i := range letters {
			run.points = append(run.points, textPoint{b.Key, offsets[i], offsets[i+1]})
		}
	}
	return runs
}

// Stop as soon as the caller knows the location is ambiguous. A repeated
// phrase need not allocate a list of every possible position.
func (run speechRun) find(text []rune) iter.Seq[speechMatch] {
	return func(yield func(speechMatch) bool) {
		if len(text) == 0 {
			return
		}
		for i := 0; i+len(text) <= len(run.text); i++ {
			if !slices.Equal(run.text[i:i+len(text)], text) || insideTerm(run.text, i) || insideTerm(run.text, i+len(text)) {
				continue
			}
			var m speechMatch
			for _, p := range run.points[i : i+len(text)] {
				if n := len(m); n > 0 && m[n-1].key == p.key {
					m[n-1].hi = p.hi
				} else {
					m = append(m, p)
				}
			}
			if !yield(m) {
				return
			}
		}
	}
}

// Only strip a complete numbering prefix, never arbitrary text up to a
// divider: "室内｜实验室" and "实验室外走廊" can be distinct places.
var sceneNumberPrefix = regexp.MustCompile("^[\\s　]*第[\\s　]*[0-9]+[\\s　]*集[\\s　]*·[\\s　]*第[\\s　]*[0-9]+[\\s　]*场[\\s　]*[｜|][\\s　]*")

type sceneSelection struct {
	keys       []string
	source     string
	candidates []string
}

func sceneKeys(sc M, scenes []*Object) sceneSelection {
	if keys, ok := sc["scriptScenes"]; ok {
		return sceneSelection{keys: as[[]string](keys), source: "scriptScenes"}
	}
	title := strings.TrimSpace(str(sc, "scene"))
	plain := sceneNumberPrefix.ReplaceAllString(title, "")
	var exact, partial []string
	for _, scene := range scenes {
		location := strings.TrimSpace(str(scene.Fields, "location"))
		if location == "" || !strings.Contains(title, location) {
			continue
		}
		partial = append(partial, scene.Key)
		when, where := strings.TrimSpace(str(scene.Fields, "time")), strings.TrimSpace(str(scene.Fields, "setting"))
		hit := title == location || plain == location
		if rest, ok := strings.CutPrefix(plain, location); ok {
			if detail, ok := strings.CutPrefix(strings.TrimSpace(rest), "·"); ok {
				detail = strings.TrimSpace(detail)
				if detail != "" && (detail == when || detail == where || detail == when+where ||
					when != "" && where != "" && detail == when+" · "+where) {
					hit = true
				}
			}
		}
		if hit {
			exact = append(exact, scene.Key)
		}
	}
	if len(exact) == 1 {
		return sceneSelection{keys: exact, source: "title"}
	}
	if len(exact) > 1 {
		partial = exact
	}
	return sceneSelection{keys: []string{}, source: "none", candidates: partial}
}

func matchKeys(m speechMatch) []string {
	keys := make([]string, len(m))
	for i, p := range m {
		keys[i] = p.key
	}
	return keys
}

// Explicit choices survive a script revision, even if the words now differ.
// For an ambiguous or rewritten cue, leave the original audio visible without
// guessing a source or turning absence of a match into a finding.
func matchCue(cue M, i int, scenes []string, links []M, runs []speechRun) M {
	var confirmed []string
	for _, link := range links {
		if link["cue"] != nil && integer(link, "cue") != i {
			continue
		}
		switch link["kind"] {
		case "added", "unlinked":
			return M{"cue": i, "status": link["kind"]}
		case "audio":
			confirmed = append(confirmed, str(link, "target"))
		}
	}
	var result M
	if len(confirmed) > 0 {
		result = M{"cue": i, "status": "confirmed", "targets": confirmed}
	}
	speaker := str(cue, "speaker")
	if speaker == "" || len(scenes) == 0 && len(confirmed) == 0 {
		return result
	}
	text, _ := normalized(str(cue, "text"))
	var unique speechMatch
	for _, run := range runs {
		if speaker != run.speaker || len(confirmed) == 0 && !slices.Contains(scenes, run.scene) {
			continue
		}
		for m := range run.find(text) {
			if len(confirmed) > 0 && !slices.Equal(matchKeys(m), confirmed) {
				continue
			}
			if unique != nil {
				return result
			}
			unique = m
		}
	}
	if unique == nil {
		return result
	}
	if result == nil {
		result = M{"cue": i, "status": "automatic", "targets": matchKeys(unique)}
	}
	ranges := make([]M, len(unique))
	for j, m := range unique {
		ranges[j] = M{"key": m.key, "span": []int{m.lo, m.hi}}
	}
	result["ranges"] = ranges
	return result
}

func (x *shotScript) locateCut(board *Object, shots []*Object) *cutSources {
	cut := &cutSources{cutReview: reviewCut(board, shots), script: x, byBlock: map[string]map[int]bool{}}
	runs := x.speechRuns()
	scenes := as[[]M](board.Fields["scenes"])
	headers := make([]*Object, 0, len(x.ordered[0].Children))
	for _, id := range x.ordered[0].Children {
		headers = append(headers, x.byID[id])
	}
	keys := make([]sceneSelection, len(scenes))
	for i, scene := range scenes {
		keys[i] = sceneKeys(scene, headers)
	}
	for i, row := range cut.rows {
		choice := keys[integer(row, "sceneNumber")-1]
		links := as[[]M](row["links"])
		sources, override := []string{}, []string{}
		sourceScenes := map[string]bool{}
		for _, link := range links {
			if link["kind"] == "source" || link["kind"] == "audio" {
				parent := x.byKey[str(link, "target")].Parent
				sourceScenes[x.byID[parent].Key] = true
			}
			switch link["kind"] {
			case "scene":
				override = append(override, str(link, "target"))
			case "source":
				key := str(link, "target")
				cut.mark(key, i+1, true)
				sources = append(sources, key)
			case "added", "unlinked":
				if link["cue"] == nil {
					row["linkStatus"] = link["kind"]
				}
			}
		}
		if len(sourceScenes) > 0 {
			row["sourceScenes"] = slices.Sorted(maps.Keys(sourceScenes))
		}
		if len(override) > 0 {
			choice = sceneSelection{keys: override, source: "link"}
		}
		scriptScenes := choice.keys
		row["scriptScenes"], row["sources"], row["sceneSource"] = scriptScenes, sources, choice.source
		if len(choice.candidates) > 0 {
			row["sceneCandidates"] = choice.candidates
		}
		matches := []M{}
		audio, _ := row["audio"].([]M)
		for j, cue := range audio {
			if match := matchCue(cue, j, scriptScenes, links, runs); match != nil {
				matches = append(matches, match)
				for _, key := range as[[]string](match["targets"]) {
					cut.mark(key, i+1, match["status"] == "confirmed")
				}
			}
		}
		row["matches"] = matches
	}
	return cut
}
