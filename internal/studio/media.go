package studio

import (
	"maps"
	"sort"
	"strings"

	"story.studio/headless/internal/asset/v4"
)

// Candidates and selections are internal records, never editable asset cards.
// Their IDs cannot collide with any user-assigned card or attachment path.
const (
	mediaCandidate  = "mediaCandidate"
	mediaSelection  = "mediaSelection"
	originalPrefix  = "media/originals/"
	candidatePrefix = "media-candidate/"
)

type mediaSlot struct {
	owner, purpose string
}

func requestedSlot(r M) mediaSlot {
	slot := mediaSlot{need(r, "owner"), need(r, "purpose")}
	ensure(slug.MatchString(slot.owner), "owner must be a base character key")
	ensure(slot.purpose == "body" || slot.purpose == "voice", "purpose must be body or voice")
	return slot
}

func (slot mediaSlot) selectionID() string {
	return "media-selection/" + slot.owner + "/" + slot.purpose
}

func (slot mediaSlot) candidates() string {
	return candidatePrefix + slot.owner + "/" + slot.purpose + "/"
}

func originalID(metadata M) string {
	return originalPrefix + str(metadata, "digest") + "." + str(metadata, "format")
}

func (s *session) candidateIDs(slot mediaSlot, at int) []string {
	ids := s.log.mediaCandidates[slot.candidates()]
	n := sort.Search(len(ids), func(i int) bool { return s.log.versions[ids[i]][0].seq > at })
	return ids[:n]
}

func (s *session) mediaOwner(slot mediaSlot, at int) *Object {
	card := s.find(v4.ElementID(slot.owner), at, 0)
	if card == nil {
		failAt("NOT_FOUND", "/owner", "unknown character, check asset overview")
	}
	data, _ := card.Fields["data"].(M)
	if data["kind"] != "character" || data["base"] != nil {
		failAt("INVALID_REQUEST", "/owner", "media belongs to the base character, not a variant, prop or location")
	}
	for _, link := range card.Refs {
		if link.Kind == "variant_of" {
			fail("INVALID_REFERENCE", "base character has an unexpected variant_of reference", card.ID)
		}
	}
	return card
}

func (s *session) candidate(id string, at int) *Object {
	if strings.HasPrefix(id, candidatePrefix) {
		if c := s.find(id, at, 0); c != nil && c.Kind == mediaCandidate {
			return c
		}
	}
	failAt("NOT_FOUND", "/candidate", "unknown candidate at this save, check media-list")
	return nil
}

func (s *session) originalFor(c *Object) *Object {
	checkArchive(len(c.Refs) == 1 && c.Refs[0].Kind == "original", "missing original reference: "+c.ID)
	l := c.Refs[0]
	f := s.find(l.Target, l.At, l.Version)
	checkArchive(f != nil && f.Kind == "file" && f.Version == 1 && f.ID == originalID(f.Fields) && f.Commit == l.At, "invalid original: "+c.ID)
	return f
}

func originalInfo(f *Object) M {
	info := maps.Clone(f.Fields)
	info["id"], info["path"], info["version"] = f.ID, f.ID, f.Version
	return info
}

// The digest binds the bytes to the fully decoded upload. A later file
// with a valid format but a different digest is never a replacement.
func (s *session) originalState(f *Object) string {
	switch s.actual[f.ID] {
	case "":
		return "missingFile"
	case str(f.Fields, "digest"):
		return "ready"
	default:
		return "invalidContent"
	}
}

func (s *session) readOriginal(f *Object) ([]byte, string) {
	if state := s.originalState(f); state != "ready" {
		return nil, state
	}
	b, err := s.view.Read(f.ID)
	if err != nil || len(b) != integer(f.Fields, "size") || sum(b) != str(f.Fields, "digest") {
		return nil, "invalidContent"
	}
	return b, "ready"
}

func requireOriginal(state string, f *Object) {
	switch state {
	case "missingFile":
		fail("MEDIA_MISSING", "original is missing, restore the matching bytes with media-upload", originalInfo(f))
	case "invalidContent":
		fail("MEDIA_INVALID", "original does not match its saved digest, restore or explicitly select another candidate", originalInfo(f))
	}
}

func (s *session) candidateInfo(c, f *Object) M {
	out := maps.Clone(c.Fields)
	out["candidate"], out["original"], out["state"] = c.ID, originalInfo(f), s.originalState(f)
	return out
}

func (s *session) mediaRead(r M, at int) M {
	c := s.candidate(need(r, "candidate"), at)
	f := s.originalFor(c)
	b, state := s.readOriginal(f)
	requireOriginal(state, f)
	out := s.candidateInfo(c, f)
	out["content"], out["at"] = b, at
	return out
}

// A missing object represents selection version zero. An explicit clear
// after a choice is itself a version and must survive subsequent uploads.
func (s *session) selectionInfo(slot mediaSlot, ownerVersion, at int) (M, *Object) {
	var f *Object
	result := M{"id": slot.selectionID(), "version": 0, "candidate": nil, "basisChanged": false}
	if choice := s.find(slot.selectionID(), at, 0); choice != nil {
		result["version"], result["commit"] = choice.Version, choice.Commit
		result["ownerVersion"] = integer(choice.Fields, "ownerVersion")
		result["basisChanged"] = result["ownerVersion"] != ownerVersion
		if id := str(choice.Fields, "candidate"); id != "" {
			c := s.candidate(id, at)
			f = s.originalFor(c)
			result["candidate"], result["original"], result["state"] = id, originalInfo(f), s.originalState(f)
		}
	}
	return result, f
}

func (s *session) mediaList(r M, at, limit int) M {
	slot := requestedSlot(r)
	if r["version"] != nil {
		version := integer(r, "version")
		ensure(version > 0 && r["at"] == nil, "choose a positive selection version or at")
		v := s.revision(slot.selectionID(), at, version)
		if v == nil {
			failAt("NOT_FOUND", "/version", "unknown selection version")
		}
		at = v.seq
	}
	owner := s.mediaOwner(slot, at)
	offset := integer(r, "offset")
	ensure(offset >= 0, "offset must be nonnegative")
	ids := s.candidateIDs(slot, at)
	start := min(offset, len(ids))
	items := []M{}
	for _, id := range ids[start:min(start+limit+1, len(ids))] {
		c := s.candidate(id, at)
		row := s.candidateInfo(c, s.originalFor(c))
		row["basisChanged"] = integer(row, "ownerVersion") != owner.Version
		items = append(items, row)
	}
	out := s.page(at, offset, limit, items)
	out["owner"], out["ownerVersion"], out["purpose"] = slot.owner, owner.Version, slot.purpose
	out["selection"], _ = s.selectionInfo(slot, owner.Version, at)
	out["candidateCount"] = len(ids)
	return out
}
