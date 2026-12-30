package studio

import (
	"errors"
	"maps"
	"slices"

	"story.studio/headless/third_party/docdb"
)

// Resolve positions in the same scoped reader as the impact result. In
// particular a historical page cannot borrow today's episode or shot order.
type impactLocator struct {
	reader *docdb.Reader
	boards map[string]*impactBoard
}
type impactBoard struct {
	episode, script string
	number          int
	shots           map[string]int
}

func (l *impactLocator) get(id, kind string) M {
	if id == "" {
		return nil
	}
	doc, err := l.reader.Get(id)
	if errors.Is(err, docdb.ErrNotFound) {
		return nil
	}
	must(err)
	if data, _ := doc["data"].(M); data["kind"] != kind {
		return nil
	}
	return doc
}

// Only an explicit, visible binding can give an asset a shot location.
func visibleTarget(doc M, kind string) string {
	links, _ := doc["references"].([]docdb.Link)
	id := ""
	for _, link := range links {
		if link.Kind != kind {
			continue
		}
		if id != "" && id != link.To {
			return ""
		}
		id = link.To
	}
	return id
}

func (l *impactLocator) board(id string) *impactBoard {
	if b, ok := l.boards[id]; ok {
		return b
	}
	l.boards[id] = nil
	board := l.get(id, "storyboard")
	ep := l.get(visibleTarget(board, "basis"), "episode")
	script := l.get(str(ep, "parent"), "screenplay")
	if script == nil {
		return nil
	}
	b := &impactBoard{episode: str(ep, "id"), script: str(script, "id"), shots: map[string]int{}}
	episodes, _ := script["data"].(M)["children"].([]any)
	for i, e := range episodes {
		if e == b.episode {
			b.number = i + 1
			break
		}
	}
	if b.number == 0 {
		return nil
	}
	shots, _ := board["data"].(M)["children"].([]any)
	for i, v := range shots {
		if shot, ok := v.(string); ok {
			b.shots[shot] = i + 1
		}
	}
	l.boards[id] = b
	return b
}

func (l *impactLocator) location(doc M) M {
	var shot M
	board := str(doc, "id")
	switch doc["collection"] {
	case "assets":
		shot = l.get(visibleTarget(doc, "of_shot"), "shot")
		if shot == nil {
			return nil
		}
	case "shots":
		shot = doc
	case "boards":
	default:
		return nil
	}
	if shot != nil {
		board = str(shot, "parent")
	}
	b := l.board(board)
	if b == nil {
		return nil
	}
	row := M{"screenplay": b.script, "episode": b.episode, "episodeNumber": b.number, "board": board}
	if shot != nil {
		num := b.shots[str(shot, "id")]
		if num == 0 {
			return nil
		}
		row["shot"], row["shotNumber"], row["key"] = shot["id"], num, shot["key"]
	}
	return row
}

type episodeImpact struct {
	row    M
	boards map[string]bool
	shots  map[string]map[string]bool
}

func (g *episodeImpact) add(loc, doc M) {
	g.boards[str(loc, "board")] = true
	id := str(loc, "shot")
	if id == "" {
		return
	}
	if g.shots[id] == nil {
		g.shots[id] = map[string]bool{}
	}
	if doc["collection"] == "assets" {
		g.shots[id]["assets"] = true
		return
	}
	links, _ := doc["references"].([]docdb.Link)
	for _, link := range links {
		if link.Status == "changed" {
			switch link.Kind {
			case "scene", "audio", "subtitles", "source":
				g.shots[id][link.Kind] = true
			}
		}
	}
}

// Group by episode ID, never by an ordinal shared by multiple screenplays.
// Page the result through the same DocDB reader to keep byte limits, cursor
// validation, visibility and incomplete-view signaling intact.
func (l *impactLocator) episodes(q docdb.Query, key string) M {
	groups := map[string]*episodeImpact{}
	scan := docdb.Query{Collection: q.Collection, Filter: q.Filter, Fields: []string{"id"}, Limit: 500, MaxBytes: docdb.MaxPageBytes}
	for {
		page, err := l.reader.Find(scan)
		must(err)
		for _, item := range page.Items {
			doc, err := l.reader.Get(str(item, "id"))
			must(err)
			loc := l.location(doc)
			if loc == nil {
				continue
			}
			ep := str(loc, "episode")
			if groups[ep] == nil {
				row := M{"episode": ep, "screenplay": loc["screenplay"], "episodeNumber": loc["episodeNumber"]}
				groups[ep] = &episodeImpact{row: row, boards: map[string]bool{}, shots: map[string]map[string]bool{}}
			}
			groups[ep].add(loc, doc)
		}
		if !page.HasMore {
			break
		}
		scan.Cursor = page.Next
	}
	key += "/episodes/" + q.Collection
	ids := slices.Sorted(maps.Keys(groups))
	if ids == nil {
		ids = []string{}
	}
	q.Collection = "episodes"
	q.Filter = M{"id": M{"$in": ids}}
	totalShots := 0
	for _, g := range groups {
		totalShots += len(g.shots)
	}
	return impactPage(l.reader, q, key, M{"unit": "episode", "totalShots": totalShots}, func(item docdb.Doc) (docdb.Doc, error) {
		g := groups[str(item, "id")]
		row := g.row
		row["boardCount"], row["shotCount"] = len(g.boards), len(g.shots)
		counts := map[string]int{"assets": 0, "scene": 0, "source": 0, "audio": 0, "subtitles": 0}
		for _, shot := range g.shots {
			for reason := range shot {
				counts[reason]++
			}
		}
		for reason, n := range counts {
			row[reason] = n
		}
		return row, nil
	})
}
