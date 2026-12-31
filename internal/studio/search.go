package studio

import (
	"slices"
	"strings"
)

// Positions follow the selected revision of the owning document. A shot can
// still be based on an older script, so its scene uses the board's own basis.
type searchLocations struct {
	s          *session
	at         int
	parents    map[string]*Object
	paragraphs map[string]int
	layouts    map[string]layout
}

func (l *searchLocations) parent(id string) *Object {
	if l.parents[id] == nil {
		l.parents[id] = l.s.get(id, l.at)
	}
	return l.parents[id]
}

func (l *searchLocations) shot(o *Object) childPosition {
	if l.layouts[o.Root] == nil {
		l.layouts[o.Root] = positions(l.parent(o.Root))
	}
	return l.layouts[o.Root][o.ID]
}

// Group the same bounded page of matches, without merging alternative
// cuts. Offsets are always in matching shots, including a split board.
func (l *searchLocations) boards(matches []*Object) []M {
	rows, groups := []M{}, map[string]M{}
	for _, o := range matches {
		group := groups[o.Root]
		if group == nil {
			loc := l.locate(o)
			group = M{"board": o.Root, "episodeNumber": loc["episodeNumber"], "basisAt": loc["basisAt"], "shots": []int{}}
			groups[o.Root] = group
			rows = append(rows, group)
		}
		group["shots"] = append(group["shots"].([]int), l.shot(o).number)
	}
	for _, row := range rows {
		slices.Sort(row["shots"].([]int))
	}
	return rows
}

func (l *searchLocations) locate(o *Object) M {
	loc := M{}
	if o.Key != "" {
		loc["key"] = o.Key
	}
	switch o.Kind {
	case "episode", "scene", "block", "storyboard", "shot":
		var ep *Object
		switch o.Kind {
		case "storyboard", "shot":
			b := l.parent(o.Root)
			ep = l.parent(b.Basis.Target)
			loc["board"], loc["basisAt"] = b.ID, b.Basis.At
			if o.Kind == "shot" {
				pos := l.shot(o)
				loc["shotNumber"], loc["sceneKey"] = pos.number, pos.scene
				for _, ref := range o.Refs {
					if ref.Kind == "scene" {
						loc["scene"], loc["sceneNumber"] = ref.Target, position(l.s.get(ep.ID, b.Basis.At), ref.Target)
						break
					}
				}
			}
		case "episode":
			ep = o
		default:
			scene := o
			if o.Kind == "block" {
				scene = l.parent(o.Parent)
				loc["blockNumber"] = position(scene, o.ID)
			}
			ep = l.parent(scene.Parent)
			loc["scene"], loc["sceneNumber"] = scene.ID, position(ep, scene.ID)
		}
		loc["episode"], loc["episodeNumber"], loc["screenplay"] = ep.ID, position(l.parent(ep.Parent), ep.ID), ep.Parent
	case "paragraph", "chapter":
		book := l.parent(o.Root)
		ch := o
		if o.Kind == "paragraph" {
			ch = l.parent(o.Parent)
			if l.paragraphs[o.ID] == 0 {
				n := 0
				for _, id := range book.Children {
					for _, p := range l.parent(id).Children {
						n++
						l.paragraphs[p] = n
					}
				}
			}
			loc["paragraphNumber"], loc["inChapter"] = l.paragraphs[o.ID], position(ch, o.ID)
		}
		loc["chapter"], loc["chapterNumber"] = ch.ID, position(book, ch.ID)
	case "note":
		if n := draftNumber(o.ID); n > 0 {
			loc["draftNumber"] = n
		}
	}
	return loc
}

// Include every independent version of the storyboard, never just the latest
// board for an episode. One shot may use the same line in multiple ways.
func (l *searchLocations) linkShots(rows []M) {
	blocks, eps := map[string]M{}, map[string]bool{}
	for _, row := range rows {
		if row["kind"] == "block" {
			blocks[str(row, "id")] = row
			eps[str(row["location"].(M), "episode")] = true
			row["shotCount"] = 0
		}
	}
	if len(blocks) == 0 {
		return
	}
	for _, id := range l.s.log.order {
		v := l.s.log.versions[id][0]
		if v.seq > l.at || v.Kind != "storyboard" {
			continue
		}
		board := l.parent(id)
		if !eps[board.Basis.Target] {
			continue
		}
		for i, sid := range board.Children {
			shot := l.s.get(sid, l.at)
			linked := map[string]M{}
			for _, ref := range shot.Refs {
				row := blocks[ref.Target]
				if row == nil {
					continue
				}
				item := linked[ref.Target]
				if item == nil {
					n := integer(row, "shotCount") + 1
					row["shotCount"] = n
					item = M{"board": id, "shot": sid, "key": shot.Key, "shotNumber": i + 1, "basisAt": board.Basis.At,
						"blockVersion": ref.Version, "olderVersion": ref.Version != integer(row, "version")}
					linked[ref.Target] = item
					if n <= 8 {
						examples, _ := row["shots"].([]M)
						row["shots"] = append(examples, item)
					} else {
						row["shotsTruncated"] = true
					}
				}
				uses, _ := item["uses"].([]string)
				if !slices.Contains(uses, ref.Kind) {
					item["uses"] = append(uses, ref.Kind)
				}
			}
		}
	}
}

// Exact groups have a bounded sample. No fuzzy matching or automatic edits.
func (l *searchLocations) duplicates(r, out M, space string, offset, limit int) M {
	kind := str(r, "kind")
	ensure(kind == "block" || kind == "shot", "duplicates=true requires kind=block (dialogue) or kind=shot (picture)")
	if kind == "shot" {
		out["pictureMatch"] = "fields"
		if r["pictureMatch"] == "text" {
			out["pictureMatch"] = "text"
		}
	}
	order := []picture{}
	query := str(r, "q")
	groups := map[picture][]*Object{}
	for _, id := range l.s.log.order {
		v := l.s.log.versions[id][0]
		if v.seq > l.at || v.Kind != kind || space != "both" && space != v.Space || str(r, "root") != "" && v.Root != r["root"] {
			continue
		}
		o := l.s.get(id, l.at)
		key := picture{str(o.Fields, "text")}
		if kind == "shot" {
			key = shotPicture(o.Fields)
			if r["pictureMatch"] == "text" {
				key = picture{key.text()}
			}
		} else if o.Fields["kind"] != "dialogue" {
			continue
		}
		// Only text mode treats the display separator as searchable text.
		if strings.TrimSpace(key.text()) == "" || !slices.ContainsFunc(key[:], func(v string) bool { return strings.Contains(v, query) }) {
			continue
		}
		if groups[key] == nil {
			order = append(order, key)
		}
		groups[key] = append(groups[key], o)
	}
	rows := []M{}
	total := 0
	for _, key := range order {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		total++
		if total <= offset || len(rows) >= limit {
			continue
		}
		examples := []M{}
		for _, o := range group[:min(len(group), 8)] {
			loc := l.locate(o)
			loc["id"] = o.ID
			if o.Fields["speaker"] != nil {
				loc["speaker"] = o.Fields["speaker"]
			}
			examples = append(examples, loc)
		}
		rows = append(rows, M{"count": len(group), "excerpt": excerptAround(key.text(), query), "examples": examples, "examplesTruncated": len(group) > len(examples)})
	}
	if total > offset+len(rows) {
		out["nextOffset"] = offset + len(rows)
	}
	out["items"], out["total"], out["unit"] = rows, total, "group"
	return out
}
