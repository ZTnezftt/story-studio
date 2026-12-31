package studio

// The cut itself is sufficient for saving and exporting. Only a requested
// script comparison needs to resolve source locations.
type cutReview struct {
	rows   []M
	issues []M
	timing M
}

func (s *session) shotsAt(board *Object, at int) []*Object {
	shots := make([]*Object, len(board.Children))
	for i, id := range board.Children {
		shots[i] = s.get(id, at)
	}
	return shots
}

func (s *session) boardReviewAt(board *Object, at int) *cutReview {
	return reviewCut(board, s.shotsAt(board, at))
}

func reviewCut(board *Object, shots []*Object) *cutReview {
	cut := &cutReview{rows: make([]M, 0, len(shots)), issues: []M{}}
	elapsed, timed, spoken, voiced := 0, 0, 0, 0
	clock := true
	ensure(len(shots) == len(board.Children), "incomplete shot list")
	for sceneIndex, sc := range boardScenes(board) {
		if integer(sc, "count") == 0 {
			cut.issues = append(cut.issues, M{"issue": "emptyScene", "scene": sc["scene"], "sceneKey": sc["key"]})
		}
		for range integer(sc, "count") {
			n := len(cut.rows) + 1
			shot := shots[n-1]
			row := shotRow(shot, n)
			row["scene"], row["sceneKey"], row["sceneNumber"] = sc["scene"], sc["key"], sceneIndex+1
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
				timed++
			} else {
				clock = false
				issue("missingDuration", M{})
			}
			spoken += integer(row, "spokenChars")
			audio, _ := row["audio"].([]M)
			if len(audio) > 0 {
				voiced++
			}
			for j, cue := range audio {
				if str(cue, "speaker") == "" {
					issue("unknownSpeaker", M{"cue": j, "text": cue["text"]})
				}
			}
			cut.rows = append(cut.rows, row)
		}
	}
	cut.timing = timingTotals{shots: len(shots), timed: timed, ms: elapsed, voiced: voiced, spoken: spoken}.summary()
	return cut
}

// A missing or empty episode has unknown duration, even when every shot
// in the other episodes was timed. Keep the known subtotal independently.
type timingTotals struct {
	shots, timed, ms, voiced, spoken int
	incomplete                       bool
}

func (t *timingTotals) addEpisode(timing M) {
	ms := integer(timing, "knownDurationMs")
	ensure(ms <= maxDurationMs-t.ms, "total duration exceeds exact millisecond range")
	t.ms += ms
	t.shots += integer(timing, "shots")
	t.timed += integer(timing, "estimatedShots")
	t.voiced += integer(timing, "voicedShots")
	t.spoken += integer(timing, "spokenChars")
	t.incomplete = t.incomplete || timing["durationMs"] == nil
}

func (t timingTotals) summary() M {
	result := M{"shots": t.shots, "estimatedShots": t.timed, "missingDurations": t.shots - t.timed,
		"knownDurationMs": t.ms, "voicedShots": t.voiced, "spokenChars": t.spoken}
	if !t.incomplete && t.timed == t.shots && t.shots > 0 {
		result["durationMs"] = t.ms
	}
	return result
}

// TimingSummary calculates coverage for a single board, including incomplete timings.
func TimingSummary(count, timed, ms, voiced, spoken int) M {
	return timingTotals{shots: count, timed: timed, ms: ms, voiced: voiced, spoken: spoken}.summary()
}
