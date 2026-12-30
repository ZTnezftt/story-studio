package studio

import (
	"slices"
	"strings"
)

// A scene chosen by title or an automatic cue position is useful for
// navigation, but must never inflate counts of registered dependencies.
func (x *shotScript) changedSource(row M, changes map[string]bool) (direct, suggested bool) {
	for _, key := range as[[]string](row["sourceScenes"]) {
		if changes[x.byKey[key].ID] {
			direct = true
		}
	}
	for _, key := range as[[]string](row["scriptScenes"]) {
		if changes[x.byKey[key].ID] {
			if row["sceneSource"] == "title" {
				suggested = true
			} else {
				direct = true
			}
		}
	}
	for _, match := range row["matches"].([]M) {
		for _, key := range as[[]string](match["targets"]) {
			if changes[x.byKey[key].ID] {
				if match["status"] == "automatic" {
					suggested = true
				} else {
					direct = true
				}
			}
		}
	}
	return
}

// Literal search uses exactly the fields returned by this view. A hit
// records only a location and the supplied term, never who is present or
// how many actions the actor must perform. Read the original field in situ.
func (q *shotReview) termHits(script, shots []M) []M {
	hits := []M{}
	scan := func(kind string, item M, cue int, fields M, names ...string) {
		for _, field := range names {
			text := str(fields, field)
			var cast []string
			if field == "cast" {
				cast = as[[]string](fields[field])
			}
			for _, term := range q.terms {
				if !strings.Contains(text, term) && !slices.ContainsFunc(cast, func(v string) bool { return strings.Contains(v, term) }) {
					continue
				}
				hit := M{"type": kind, "key": item["key"], "field": field, "term": term}
				if kind == "shot" {
					hit["shot"] = item["number"]
				}
				if cue >= 0 {
					hit["cue"] = cue
				}
				hits = append(hits, hit)
			}
		}
	}
	for _, node := range script {
		scan(str(node, "type"), node, -1, node, "location", "setting", "time", "cast", "text", "speaker", "delivery", "tone")
	}
	for _, row := range shots {
		scan("shot", row, -1, row, "scene", "start", "action", "end", "move", "size", "angle", "sound", "notes")
		audio, _ := row["audio"].([]M)
		for j, cue := range audio {
			scan("shot", row, j, cue, "speaker", "text", "note")
		}
	}
	return hits
}
