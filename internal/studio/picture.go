package studio

import (
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

func visualText(f M) string {
	var parts []string
	for _, k := range []string{"start", "action", "end"} {
		if v := str(f, k); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " → ")
}

// The merged display text cannot distinguish moving the same words from
// a first frame to the action, or a literal arrow in the original text.
func pictureChanged(a, b M) bool {
	return a["start"] != b["start"] || a["action"] != b["action"] || a["end"] != b["end"]
}

func shotParts(f M) (string, string, string) {
	return str(f, "start"), str(f, "action"), str(f, "end")
}

// Decimal seconds are the interchange unit. Store and sum integer ms only.
// Never silently round a partial millisecond or turn an absent estimate into zero.
const maxDurationMs = 9007199254740991

// DurationMillis accepts positive decimal seconds with exact millisecond
// precision in both offline drafts and project writes.
func DurationMillis(v any) (int, bool) {
	r, valid := new(big.Rat).SetString(enc(v))
	if !valid || r.Sign() <= 0 {
		return 0, false
	}
	r.Mul(r, big.NewRat(1000, 1))
	if !r.IsInt() || !r.Num().IsInt64() || r.Num().Int64() > maxDurationMs {
		return 0, false
	}
	return int(r.Num().Int64()), true
}

func storeDuration(p M, path string) {
	if v, ok := p["duration"]; ok {
		if _, other := p["durationMs"]; other {
			failAt("INVALID_FORMAT", path+"/duration", "choose duration (seconds) or durationMs")
		}
		delete(p, "duration")
		if v == nil {
			p["durationMs"] = nil
			return
		}
		ms, valid := DurationMillis(v)
		if !valid {
			failAt("INVALID_FORMAT", path+"/duration", "expected positive seconds with millisecond precision")
		}
		p["durationMs"] = ms
	}
	if ms := p["durationMs"]; ms != nil {
		var n int
		if json.Unmarshal([]byte(enc(ms)), &n) != nil || n < 1 || n > maxDurationMs {
			failAt("INVALID_FORMAT", path+"/durationMs", "expected positive integer milliseconds")
		}
	}
}
func exchangeShot(p M) {
	if _, ok := p["durationMs"]; ok {
		n := integer(p, "durationMs")
		p["duration"] = json.Number(seconds(n))
		delete(p, "durationMs")
	}
}

// The board owns the scene boundaries. Its ordered children remain ordinary
// shots, so IDs, comments, read positions, and asset assignments survive moves.
func flattenBoard(p M) {
	var shots []M
	scenes := as[[]M](p["scenes"])
	seen := map[string]bool{}
	for i, sc := range scenes {
		key := str(sc, "key")
		if key == "" {
			key = "sc_" + id()
			sc["key"] = key
		}
		if seen[key] {
			failAt("INVALID_FORMAT", fmt.Sprintf("/product/scenes/%d/key", i), "duplicate scene key")
		}
		seen[key] = true
		items := as[[]M](sc["shots"])
		for j, shot := range items {
			path := fmt.Sprintf("/product/scenes/%d/shots/%d", i, j)
			storeDuration(shot, path)
			if k := str(shot, "key"); k != "" {
				if seen[k] {
					failAt("INVALID_FORMAT", path+"/key", "duplicate shot key")
				}
				seen[k] = true
			}
		}
		sc["count"] = len(items)
		delete(sc, "shots")
		shots = append(shots, items...)
	}
	p["shots"], p["scenes"] = shots, scenes
}
func expandBoard(p M, items []M) {
	scenes := as[[]M](p["scenes"])
	for i, sc := range scenes {
		n := integer(sc, "count")
		if sc["count"] == nil || n < 0 || n > len(items) || sc["shots"] != nil {
			failAt("INVALID_FORMAT", fmt.Sprintf("/scenes/%d/count", i), "invalid scene boundary")
		}
		delete(sc, "count")
		sc["shots"] = items[:n]
		items = items[n:]
	}
	ensure(len(items) == 0, "scene counts must cover every shot")
	p["scenes"] = scenes
}

func boardShotPath(board *Object, number int) string {
	for i, sc := range as[[]M](board.Fields["scenes"]) {
		if n := integer(sc, "count"); number <= n {
			return fmt.Sprintf("/scenes/%d/shots/%d", i, number-1)
		}
		number -= integer(sc, "count")
	}
	fail("INVALID_FORMAT", "missing storyboard scene")
	return ""
}

func shotReceipt(shots []*Object) []M {
	rows := make([]M, len(shots))
	for i, o := range shots {
		rows[i] = M{"id": o.ID, "key": o.Key, "number": i + 1, "version": o.Version}
	}
	return rows
}

func (board *Object) sceneLinks(idx map[string]*Object, at int) {
	board.Refs = slices.DeleteFunc(board.Refs, func(l Link) bool { return l.Kind == "scene" && !isWorkspaceNote(l.Target) })
	seen := map[string]bool{}
	for i, sc := range as[[]M](board.Fields["scenes"]) {
		k := str(sc, "key")
		if k == "" || seen[k] {
			failAt("INVALID_FORMAT", fmt.Sprintf("/scenes/%d/key", i), "expected unique stable scene key")
		}
		seen[k] = true
		for j, key := range as[[]string](sc["scriptScenes"]) {
			node := idx[key]
			if node == nil || node.Kind != "scene" {
				failAt("INVALID_REFERENCE", fmt.Sprintf("/scenes/%d/scriptScenes/%d", i, j), "expected a scene from this episode")
			}
			board.link("scene", node, at)
		}
	}
}

// Only explicit decisions produce reference edges. Inference is a read-only
// comparison against the pinned episode, never a publishable source.
func (o *Object) shotLinks(idx map[string]*Object, at int, path string) {
	o.Refs = nil
	audio := as[[]M](o.Fields["audio"])
	decisions := map[int]string{}
	for j, l := range as[[]M](o.Fields["links"]) {
		p := path + "/links/" + strconv.Itoa(j)
		k, key := str(l, "kind"), str(l, "target")
		cue := -1
		if l["cue"] != nil {
			cue = integer(l, "cue")
			if cue < 0 || cue >= len(audio) {
				failAt("INVALID_REFERENCE", p+"/cue", "expected an audio index on this shot")
			}
		}
		d := "confirmed"
		if k == "added" || k == "unlinked" {
			d = k
		}
		if prev := decisions[cue]; prev != "" && prev != d {
			failAt("INVALID_REFERENCE", p+"/kind", "conflicting decisions")
		}
		if cue >= 0 && (decisions[-1] == "added" || decisions[-1] == "unlinked") ||
			cue == -1 && d != "confirmed" && len(decisions) > 0 {
			failAt("INVALID_REFERENCE", p+"/kind", "choose a whole-shot decision or individual links")
		}
		decisions[cue] = d
		if d != "confirmed" {
			continue
		}
		b := idx[key]
		if b == nil || k == "scene" && b.Kind != "scene" || k != "scene" && b.Kind != "block" ||
			k == "audio" && b.Fields["kind"] != "dialogue" && b.Fields["kind"] != "narration" {
			failAt("INVALID_REFERENCE", p+"/target", "invalid "+k+" reference in this episode")
		}
		o.link(k, b, at)
	}
}

// Editing a cue cannot silently transfer its manual decision to another
// speaker or line. Note-only changes preserve the original confirmation.
func reconcileAudioLinks(fields, before, patch M) {
	if _, changed := patch["audio"]; !changed {
		return
	}
	if _, explicit := patch["links"]; explicit {
		return
	}
	old := as[[]M](before["audio"])
	var next []M
	if decodeNumbers([]byte(enc(fields["audio"])), &next) != nil {
		return
	} // reported by schema validation
	links := as[[]M](before["links"])
	retained := slices.DeleteFunc(links, func(l M) bool {
		if l["cue"] == nil {
			return false
		}
		i := integer(l, "cue")
		return i >= len(next) || str(old[i], "speaker") != str(next[i], "speaker") || old[i]["text"] != str(next[i], "text")
	})
	if len(retained) == len(links) {
		return
	}
	if len(retained) == 0 {
		delete(fields, "links")
	} else {
		fields["links"] = retained
	}
}

// Validate the boundary representation before expanding it to a product.
// In particular, a null shots field must never be silently discarded.
func (s *session) checkedScenes(board *Object, input any, path string) []M {
	var scenes []M
	if decodeNumbers([]byte(enc(input)), &scenes) != nil || len(scenes) == 0 {
		failAt("INVALID_FORMAT", path, "expected a nonempty array of scene boundaries")
	}
	remaining := len(board.Children)
	keys := map[string]bool{}
	for _, id := range board.Children {
		keys[s.get(id, s.at).Key] = true
	}
	for i, sc := range scenes {
		p := path + "/" + strconv.Itoa(i)
		if sc == nil {
			failAt("INVALID_FORMAT", p, "expected a scene boundary")
		}
		saveKeys(sc, p, "key scene count scriptScenes")
		if _, ok := sc["key"]; !ok {
			sc["key"] = "sc_" + id()
		}
		k := str(sc, "key")
		if strings.TrimSpace(k) == "" || keys[k] {
			failAt("INVALID_FORMAT", p+"/key", "expected a unique scene key")
		}
		keys[k] = true
		var count int
		if sc["count"] == nil || json.Unmarshal([]byte(enc(sc["count"])), &count) != nil || count < 0 || count > remaining {
			failAt("INVALID_FORMAT", p+"/count", "expected an integer within the remaining shot count")
		}
		remaining -= count
	}
	if remaining != 0 {
		failAt("INVALID_FORMAT", path, "scene counts must cover every shot")
	}
	for _, sc := range as[[]M](board.Fields["scenes"]) {
		if !keys[str(sc, "key")] {
			failAt("INVALID_FORMAT", path, "keep existing scene keys")
		}
	}
	return scenes
}

func (s *session) numberedShots(board *Object, shots []*Object) []M {
	rows := shotReceipt(shots)
	for i, o := range shots {
		rows[i]["number"] = position(board, o.ID)
	}
	return rows
}

// Insert at a stable anchor, including in an empty scene. Copy is a new
// shot without comments or asset assignments. Pin the source version.
func (s *session) insertShots(board *Object, input any, path string) []*Object {
	p := as[M](input)
	saveKeys(p, path, "scene before shots")
	key := need(p, "scene")
	scenes := as[[]M](board.Fields["scenes"])
	first := 0
	var scene M
	for _, sc := range scenes {
		if sc["key"] == key {
			scene = sc
			break
		}
		first += integer(sc, "count")
	}
	if scene == nil {
		failAt("INVALID_REFERENCE", path+"/scene", "unknown storyboard scene key")
	}
	end := first + integer(scene, "count")
	pos := end
	index := map[string]*Object{}
	for _, sc := range scenes {
		index[str(sc, "key")] = board
	}
	for j, cid := range board.Children {
		o := s.get(cid, s.at)
		index[o.Key] = o
		if j >= first && j < end && o.Key == p["before"] {
			pos = j
		}
	}
	if p["before"] != nil && pos == end {
		failAt("INVALID_REFERENCE", path+"/before", "expected an existing shot key in this scene")
	}
	idx := s.basisIndex(board.Basis, false)
	items := as[[]M](p["shots"])
	ensure(len(items) > 0, "insert.shots requires at least one shot")
	ids := []string{}
	var created []*Object
	for j, shot := range items {
		where := path + "/shots/" + strconv.Itoa(j)
		if key := str(shot, "key"); key != "" && index[key] != nil {
			failAt("INVALID_FORMAT", where+"/key", "duplicate shot or scene key")
		}
		if raw, ok := shot["copy"]; ok {
			saveKeys(shot, where, "copy key")
			pin := as[M](raw)
			saveKeys(pin, where+"/copy", "key ifMatch")
			source := index[need(pin, "key")]
			if source == nil || source.Kind != "shot" || source.Version == 0 || source.Commit > s.at {
				failAt("INVALID_REFERENCE", where+"/copy/key", "unknown shot in board")
			}
			if matchToken(source) != need(pin, "ifMatch") {
				fail("VERSION_CONFLICT", source.ID)
			}
			fields := as[M](source.Fields)
			exchangeShot(fields)
			if k, ok := shot["key"]; ok {
				fields["key"] = k
			}
			shot = fields
		}
		validateAt("shot", shot, where)
		storeDuration(shot, where)
		o := build("shot", shot, board.Root, board.ID, index, &created)
		o.shotLinks(idx, board.Basis.At, where)
		o.Protected = strings.HasPrefix(s.actor, "human/")
		s.save(o, "create")
		ids = append(ids, o.ID)
	}
	scene["count"] = end - first + len(ids)
	board.Fields["scenes"] = scenes
	board.Children = slices.Insert(board.Children, pos, ids...)
	return created
}
