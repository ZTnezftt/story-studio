package studio

import (
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Alignment is a projection of a cut and its own pinned script. A new
// script, a candidate or a re-cut never supplies the spoken words.
type cutReview struct {
	script   *shotScript
	rows     []M
	coverage map[string]*blockCoverage
	issues   []M
	timing   M
}

// Refer to display numbers in the requested cut, including after an insert
// or a move. An old unique match may no longer match the revised dialogue.
func (c *cutReview) locateChange(delta M, previous *cutReview) {
	x := c.script
	key := str(delta, "key")
	var shots []int
	if block := c.coverage[key]; block != nil {
		shots = slices.Clone(block.shots)
	}
	if previous != nil && previous.coverage[key] != nil {
		ids := map[string]bool{}
		for _, n := range previous.coverage[key].shots {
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

func (run speechRun) find(text []rune) []speechMatch {
	var matches []speechMatch
	if len(text) == 0 {
		return nil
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
		matches = append(matches, m)
	}
	return matches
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

// A manual choice can disambiguate a repeated line. Never infer a
// cross-scene edge, a different speaker or the position of a repeated word.
func matchCue(cue M, i int, scenes []string, links []M, runs []speechRun) (M, speechMatch) {
	row := M{"cue": i, "status": "unlinked"}
	var confirmed []string
	for _, l := range links {
		if l["cue"] != nil && integer(l, "cue") != i {
			continue
		}
		switch l["kind"] {
		case "added", "unlinked":
			row["status"] = l["kind"]
			return row, nil
		case "audio":
			confirmed = append(confirmed, str(l, "target"))
		}
	}
	text, _ := normalized(str(cue, "text"))
	speaker := str(cue, "speaker")
	var matches []speechMatch
	candidates := map[string]bool{}
	for _, run := range runs {
		sameScene := slices.Contains(scenes, run.scene)
		sameSpeaker := speaker != "" && speaker == run.speaker
		for _, m := range run.find(text) {
			keys := matchKeys(m)
			if len(confirmed) > 0 && !slices.Equal(keys, confirmed) {
				continue
			}
			for _, key := range keys {
				candidates[key] = true
			}
			if sameSpeaker && (sameScene || len(confirmed) > 0) {
				matches = append(matches, m)
			}
		}
	}
	if len(confirmed) > 0 {
		row["status"], row["targets"] = "confirmed", confirmed
		if len(matches) != 1 {
			row["status"] = "changed"
			return row, nil
		}
	} else if len(matches) == 1 {
		row["status"], row["targets"] = "automatic", matchKeys(matches[0])
	} else {
		if len(candidates) == 0 && speaker != "" { // Possible rewrite, no literal match.
			for _, run := range runs {
				if speaker == run.speaker && slices.Contains(scenes, run.scene) {
					for _, p := range run.points {
						candidates[p.key] = true
					}
				}
			}
		}
		if len(candidates) > 0 {
			row["status"], row["candidates"] = "pending", slices.Sorted(maps.Keys(candidates))
		}
		return row, nil
	}
	spans := []M{}
	for _, m := range matches[0] {
		spans = append(spans, M{"key": m.key, "span": []int{m.lo, m.hi}})
	}
	row["ranges"] = spans
	return row, matches[0]
}

func (x *shotScript) reviewCut(board *Object, shots []*Object, rate float64) *cutReview {
	cut := &cutReview{script: x, coverage: map[string]*blockCoverage{}, issues: []M{}, timing: M{}}
	for key, obj := range x.byKey {
		if obj.Kind == "block" {
			b := &blockCoverage{length: len([]rune(str(obj.Fields, "text")))}
			if obj.Fields["kind"] == "dialogue" || obj.Fields["kind"] == "narration" {
				b.channel = "audio"
			}
			cut.coverage[key] = b
		}
	}
	runs := x.speechRuns()
	elapsed, estimated, spoken := 0, 0, 0
	clock := true
	for sceneIndex, sc := range as[[]M](board.Fields["scenes"]) {
		sceneKeys := x.sceneKeys(sc)
		if integer(sc, "count") == 0 {
			cut.issues = append(cut.issues, M{"issue": "emptyScene", "scene": sc["scene"], "sceneKey": sc["key"]})
		}
		for range integer(sc, "count") {
			n := len(cut.rows) + 1
			shot := shots[n-1]
			row := x.shot(shot, n, rate)
			row["scene"], row["sceneKey"], row["sceneNumber"] = sc["scene"], sc["key"], sceneIndex+1
			scriptScenes := sceneKeys
			links := as[[]M](shot.Fields["links"])
			sources, override := []string{}, []string{}
			for _, l := range links {
				switch l["kind"] {
				case "scene":
					override = append(override, str(l, "target"))
				case "source", "audio":
					k := str(l, "target")
					cut.coverage[k].mark(n)
					if l["kind"] == "source" {
						sources = append(sources, k)
					}
				case "added", "unlinked":
					if l["cue"] == nil {
						row["linkStatus"] = l["kind"]
					}
				}
			}
			if len(override) > 0 {
				scriptScenes = override
			}
			row["scriptScenes"], row["sources"] = scriptScenes, sources
			issue := func(kind string, detail M) {
				detail["issue"], detail["shot"], detail["key"] = kind, n, shot.Key
				cut.issues = append(cut.issues, detail)
			}
			if visualText(row) == "" {
				issue("missingPicture", M{})
			}
			if ms := integer(row, "durationMs"); ms > 0 {
				if ms > maxDurationMs-elapsed {
					failAt("INVALID_FORMAT", boardShotPath(board, n)+"/duration", "total duration exceeds exact millisecond range")
				}
				if clock {
					row["startMs"], row["endMs"] = elapsed, elapsed+ms
				}
				elapsed += ms
				estimated++
			} else {
				clock = false
				issue("missingDuration", M{})
			}
			spoken += integer(row, "spokenChars")
			matches := []M{}
			for j, cue := range as[[]M](row["audio"]) {
				if str(cue, "speaker") == "" {
					issue("unknownSpeaker", M{"cue": j, "text": cue["text"]})
				}
				match, spans := matchCue(cue, j, scriptScenes, links, runs)
				matches = append(matches, match)
				for _, span := range spans {
					cut.coverage[span.key].add(span, n)
				}
				switch match["status"] {
				case "pending", "changed", "unlinked":
					detail := maps.Clone(match)
					detail["text"] = cue["text"]
					issue("reviewAudio", detail)
				}
			}
			row["matches"] = matches
			cut.rows = append(cut.rows, row)
		}
	}
	cut.timing = timingSummary(len(shots), estimated, elapsed)
	cut.timing["spokenChars"] = spoken
	if rate > 0 {
		cut.timing["readMs"] = readTime(spoken, rate)
		cut.timing["charsPerSecond"] = rate
	}
	return cut
}

func timingSummary(count, estimated, ms int) M {
	result := M{"shots": count, "estimatedShots": estimated, "missingDurations": count - estimated, "knownDurationMs": ms}
	if estimated == count && count > 0 {
		result["durationMs"] = ms
	}
	return result
}

func readTime(spoken int, rate float64) int {
	estimate := math.Ceil(float64(spoken) * 1000 / rate)
	ensure(estimate <= maxDurationMs, "charsPerSecond too small for an estimate")
	return int(estimate)
}
