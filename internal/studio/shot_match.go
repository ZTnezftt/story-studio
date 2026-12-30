package studio

import (
	"iter"
	"slices"
	"strings"
	"unicode"
)

// Source locations are computed for shot-context and rebind preview only.
// They are navigation aids, never saved links or judgments about a cut.
type cutSources struct {
	*cutReview
	script  *shotScript
	byBlock map[string][]int
}

func (c *cutSources) mark(key string, shot int) {
	shots := c.byBlock[key]
	if len(shots) == 0 || shots[len(shots)-1] != shot {
		c.byBlock[key] = append(shots, shot)
	}
}

// Refer to display numbers in the requested cut, including after an insert
// or a move. An old unique match may no longer match the revised dialogue.
func (c *cutSources) locateChange(delta M, previous *cutSources) {
	x := c.script
	key := str(delta, "key")
	shots := slices.Clone(c.byBlock[key])
	if previous != nil && len(previous.byBlock[key]) > 0 {
		ids := map[string]bool{}
		for _, n := range previous.byBlock[key] {
			ids[str(previous.rows[n-1], "id")] = true
		}
		for i, row := range c.rows {
			if ids[str(row, "id")] {
				shots = append(shots, i+1)
			}
		}
		slices.Sort(shots)
		shots = slices.Compact(shots)
	}
	if len(shots) > 0 {
		delta["scope"], delta["shots"] = "shots", shots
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

func normalized(text string) ([]rune, []int) {
	var letters []rune
	var offsets []int
	for i, r := range []rune(text) {
		if !unicode.IsSpace(r) && !unicode.IsPunct(r) {
			letters = append(letters, r)
			offsets = append(offsets, i)
		}
	}
	return letters, offsets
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
		if b.Kind != "block" || b.Fields["kind"] != "dialogue" && b.Fields["kind"] != "narration" {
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
		if !adjacent || runs[len(runs)-1].speaker != name {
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
			if !slices.Equal(run.text[i:i+len(text)], text) {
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

func (x *shotScript) sceneKeys(sc M) []string {
	if keys, ok := sc["scriptScenes"]; ok {
		return as[[]string](keys)
	}
	var keys []string
	for _, id := range x.ordered[0].Children {
		scene := x.byID[id]
		if strings.Contains(str(sc, "scene"), str(scene.Fields, "location")) {
			keys = append(keys, scene.Key)
		}
	}
	if len(keys) == 1 {
		return keys
	}
	return []string{}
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
	cut := &cutSources{cutReview: reviewCut(board, shots), script: x, byBlock: map[string][]int{}}
	runs := x.speechRuns()
	scenes := as[[]M](board.Fields["scenes"])
	keys := make([][]string, len(scenes))
	for i, scene := range scenes {
		keys[i] = x.sceneKeys(scene)
	}
	for i, row := range cut.rows {
		scriptScenes := keys[integer(row, "sceneNumber")-1]
		links := as[[]M](row["links"])
		sources, override := []string{}, []string{}
		for _, link := range links {
			switch link["kind"] {
			case "scene":
				override = append(override, str(link, "target"))
			case "source":
				key := str(link, "target")
				cut.mark(key, i+1)
				sources = append(sources, key)
			case "added", "unlinked":
				if link["cue"] == nil {
					row["linkStatus"] = link["kind"]
				}
			}
		}
		if len(override) > 0 {
			scriptScenes = override
		}
		row["scriptScenes"], row["sources"] = scriptScenes, sources
		matches := []M{}
		audio, _ := row["audio"].([]M)
		for j, cue := range audio {
			if match := matchCue(cue, j, scriptScenes, links, runs); match != nil {
				matches = append(matches, match)
				for _, key := range as[[]string](match["targets"]) {
					cut.mark(key, i+1)
				}
			}
		}
		row["matches"] = matches
	}
	return cut
}
