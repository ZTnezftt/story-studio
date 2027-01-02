package studio

import (
	"maps"
	"slices"
	"strings"

	"story.studio/headless/internal/asset/v4"
)

// Follow the versions actually used by the binding, including each
// variant_of pin. A later change to a variant must not silently recast
// an old shot. Components, voice and names in prose do not imply visibility.
func (s *session) bodyOwner(link Link, cache map[Link]string) string {
	var chain []Link
	seen := map[string]bool{}
	for {
		if owner, ok := cache[link]; ok {
			return owner
		}
		_, typ := typedID(link.Target)
		if typ != v4.Element || seen[link.Target] {
			fail("INVALID_REFERENCE", "invalid or cyclic character reference", link.Target)
		}
		seen[link.Target] = true
		chain = append(chain, link)
		card := s.find(link.Target, link.At, link.Version)
		if card == nil {
			fail("INVALID_REFERENCE", "missing pinned element", link)
		}
		data, _ := card.Fields["data"].(M)
		if data["kind"] != "character" {
			if len(chain) == 1 && (data["kind"] == "prop" || data["kind"] == "location") {
				cache[link] = ""
				return ""
			}
			fail("INVALID_REFERENCE", "invalid character base", card.ID)
		}
		var parent Link
		for _, ref := range card.Refs {
			if ref.Kind == "variant_of" {
				if parent.Target != "" {
					fail("INVALID_REFERENCE", "multiple variant_of links", card.ID)
				}
				parent = ref
			}
		}
		base := str(data, "base")
		if base == "" && parent.Target == "" {
			owner := strings.TrimSuffix(strings.TrimPrefix(card.ID, "assets/"+v4.Element+"/"), ".json")
			for _, pin := range chain {
				cache[pin] = owner
			}
			return owner
		}
		if !slug.MatchString(base) || parent.Target != v4.ElementID(base) {
			fail("INVALID_REFERENCE", "base and variant_of disagree", card.ID)
		}
		link = parent
	}
}

func (s *session) mediaCheck(r M, at int) M {
	target := s.get(need(r, "target"), at)
	ensure(target.Kind == "episode" || target.Kind == "storyboard" || target.Kind == "shot",
		"target must be an episode, storyboard or shot ID")
	sceneKey := ""
	if r["sceneKey"] != nil {
		sceneKey = need(r, "sceneKey")
		ensure(target.Kind == "storyboard" && r["shotKey"] == nil, "sceneKey requires a storyboard target without shotKey")
	}
	// Use the same board ambiguity and shot-key rules as shot-context.
	q := shotReview{s: s, at: at, selection: "all"}
	board := q.boards(r, M{})[0].board
	owners := map[string][]M{}
	cache := map[Link]string{}
	unregistered := []M{}
	offset, total := 0, 0
	foundScene := false
	for _, scene := range boardScenes(board) {
		first := offset
		offset += integer(scene, "count")
		if sceneKey != "" && scene["key"] != sceneKey {
			continue
		}
		foundScene = true
		for i := first; i < offset; i++ {
			id := board.Children[i]
			if q.focus != "" && id != q.focus {
				continue
			}
			total++
			shot := s.get(id, at)
			where := M{"id": id, "key": shot.Key, "number": i + 1, "sceneKey": scene["key"]}
			use := s.find(v4.ShotUseID(id), at, 0)
			if use == nil {
				unregistered = append(unregistered, where)
				continue
			}
			data, _ := use.Fields["data"].(M)
			valid := false
			seen := map[string]bool{}
			for _, link := range use.Refs {
				switch link.Kind {
				case "of_shot":
					if valid || link.Target != id {
						fail("INVALID_REFERENCE", "shot binding has inconsistent of_shot", use.ID)
					}
					valid = true
				case "visible", "screen":
					owner := s.bodyOwner(link, cache)
					if owner != "" && !seen[owner] {
						owners[owner] = append(owners[owner], where)
						seen[owner] = true
					}
				}
			}
			if !valid || data["boardId"] != board.ID {
				fail("INVALID_REFERENCE", "shot binding does not match this storyboard", use.ID)
			}
		}
	}
	if sceneKey != "" && !foundScene {
		failAt("NOT_FOUND", "/sceneKey", "unknown scene key in this storyboard")
	}

	missing, available := []M{}, []M{}
	checked := map[string]string{}
	for _, owner := range slices.Sorted(maps.Keys(owners)) {
		slot := mediaSlot{owner, "body"}
		card := s.mediaOwner(slot, at)
		data := card.Fields["data"].(M)
		selection, original := s.selectionInfo(slot, card.Version, at)
		row := M{"owner": owner, "name": data["name"], "ownerVersion": card.Version, "shots": owners[owner], "selection": selection}
		state := "notUploaded"
		if original != nil {
			if checked[original.ID] == "" {
				_, checked[original.ID] = s.readOriginal(original)
			}
			state = checked[original.ID]
			selection["state"] = state
		} else if len(s.candidateIDs(slot, at)) != 0 {
			state = "notSelected"
		}
		if state == "ready" {
			available = append(available, row)
		} else {
			row["reason"] = state
			missing = append(missing, row)
		}
	}
	return M{"project": s.uid, "at": at, "board": board.ID, "episode": board.Basis.Target, "shotCount": total,
		"ready": len(missing) == 0, "ownerCount": len(owners), "available": available, "missing": missing,
		"unregisteredShots": unregistered}
}

// The ordinary archive check already validates all file bytes and evidence.
// Also verify the meaning of each historical media edge, including cleared
// choices. Count a shared original once, even if several roles use it.
type mediaAudit struct {
	originals  map[string]bool // digest -> currently selected by at least one role
	candidates int
	selected   int
}

func (a *mediaAudit) verify(s *session, o *Object, current bool) {
	slot := mediaSlot{str(o.Fields, "owner"), str(o.Fields, "purpose")}
	card := s.revision(v4.ElementID(slot.owner), o.Commit, 0)
	checkArchive(card != nil && card.After == integer(o.Fields, "ownerVersion") &&
		(slot.purpose == "body" || slot.purpose == "voice"), "invalid media basis: "+o.ID)
	if o.Kind == mediaCandidate {
		f := s.originalFor(o)
		digest, format := str(f.Fields, "digest"), str(f.Fields, "format")
		valid := (format == "png" || format == "jpeg" || format == "webp") &&
			integer(f.Fields, "width") > 0 && integer(f.Fields, "height") > 0
		if slot.purpose == "voice" {
			valid = (format == "wav" || format == "mp3") && integer(f.Fields, "durationMs") > 0
		}
		checkArchive(valid && validDigest(digest) && integer(f.Fields, "size") > 0 &&
			o.ID == slot.candidates()+digest && o.Version == 1, "invalid media candidate: "+o.ID)
		if _, seen := a.originals[digest]; !seen {
			a.originals[digest] = false
		}
		a.candidates++
		return
	}
	value, present := o.Fields["candidate"]
	checkArchive(present && o.ID == slot.selectionID(), "invalid media selection: "+o.ID)
	if value == nil {
		checkArchive(len(o.Refs) == 0, "cleared selection still has a candidate: "+o.ID)
		return
	}
	id := str(o.Fields, "candidate")
	digest, owned := strings.CutPrefix(id, slot.candidates())
	c := s.revision(id, o.Commit, 1)
	checkArchive(owned && validDigest(digest) && c != nil && c.Kind == mediaCandidate && len(o.Refs) == 1 &&
		o.Refs[0] == (Link{"candidate", id, 1, c.seq}), "invalid media selection reference: "+o.ID)
	if current {
		a.originals[digest] = true
		a.selected++
	}
}

func (a *mediaAudit) counts() M {
	used := 0
	for _, selected := range a.originals {
		if selected {
			used++
		}
	}
	return M{"candidates": a.candidates, "selectedCandidates": a.selected, "originals": len(a.originals),
		"selectedOriginals": used, "unselectedOriginals": len(a.originals) - used}
}
