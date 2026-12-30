package studio

import (
	"maps"
	"unicode/utf8"
)

// An optional literal comparison, independent of source links or scene
// inference. Keep punctuation, spaces and speaker changes. Splitting a cue
// into consecutive shots without changing its contents adds no characters.
type speechLine struct {
	speaker, text string
}
type speechPart struct {
	speechLine
	start int
	where M
}
type speechStream struct {
	parts []speechPart
	text  []rune
	part  []int
}

func (s *speechStream) add(fields, where M) {
	line := speechLine{str(fields, "speaker"), str(fields, "text")}
	if line.text == "" {
		return
	}
	for _, r := range line.text {
		s.part = append(s.part, len(s.parts))
		s.text = append(s.text, r)
	}
	s.parts = append(s.parts, speechPart{line, len(s.text) - utf8.RuneCountInString(line.text), where})
}

func (s *speechStream) portion(start, end int) []M {
	rows := []M{}
	for start < end {
		i := s.part[start]
		item := s.parts[i]
		next := end
		if i+1 < len(s.parts) {
			next = min(end, s.parts[i+1].start)
		}
		row := maps.Clone(item.where)
		row["span"] = []int{start - item.start, next - item.start}
		row["text"] = string(s.text[start:next])
		if item.speaker != "" {
			row["speaker"] = item.speaker
		}
		rows = append(rows, row)
		start = next
	}
	return rows
}

// Anchor on whole equal lines in reading order. Repetitions are paired
// from left to right solely for display. Trim common text within each
// unmatched region. This is a linear traversal, not a claim of a unique
// edit, deletion, omission or a source relationship.
func compareSpeech(script, audio *speechStream) []M {
	rows := []M{}
	same := func(i, j int) bool {
		return script.text[i] == audio.text[j] && script.parts[script.part[i]].speaker == audio.parts[audio.part[j]].speaker
	}
	a, b, hi, stop := 0, 0, len(script.text), len(audio.text)
	for a < hi && b < stop && same(a, b) {
		a++
		b++
	}
	for a < hi && b < stop && same(hi-1, stop-1) {
		hi--
		stop--
	}
	if a == hi && b == stop {
		return rows
	}
	emit := func(i, j int) {
		for a < i && b < j && same(a, b) {
			a++
			b++
		}
		for a < i && b < j && same(i-1, j-1) {
			i--
			j--
		}
		if a == i && b == j {
			return
		}
		row := M{"script": script.portion(a, i), "audio": audio.portion(b, j)}
		if b == j {
			if b > 0 {
				row["previousShot"] = audio.parts[audio.part[b-1]].where["shot"]
			}
			if b < len(audio.text) {
				row["nextShot"] = audio.parts[audio.part[b]].where["shot"]
			}
		}
		rows = append(rows, row)
	}
	positions := map[speechLine][]int{}
	for _, p := range audio.parts {
		if p.start >= b && p.start < stop {
			positions[p.speechLine] = append(positions[p.speechLine], p.start)
		}
	}
	for _, p := range script.parts {
		if p.start < a || p.start >= hi {
			continue
		}
		options := positions[p.speechLine]
		for len(options) > 0 && options[0] < b {
			options = options[1:]
		}
		positions[p.speechLine] = options
		if len(options) == 0 {
			continue
		}
		n := utf8.RuneCountInString(p.text)
		if p.start+n > hi || options[0]+n > stop {
			continue
		}
		emit(p.start, options[0])
		a, b = p.start+n, options[0]+n
	}
	emit(hi, stop)
	return rows
}

func (x *shotScript) speechDiff(rows []M) []M {
	var original, cut speechStream
	for _, n := range x.ordered {
		if n.Kind == "block" && (n.Fields["kind"] == "dialogue" || n.Fields["kind"] == "narration") {
			original.add(n.Fields, M{"scene": x.byID[n.Parent].Key, "key": n.Key})
		}
	}
	for _, shot := range rows {
		cues, _ := shot["audio"].([]M)
		for index, cue := range cues {
			cut.add(cue, M{"shot": shot["number"], "key": shot["key"], "cue": index})
		}
	}
	return compareSpeech(&original, &cut)
}
