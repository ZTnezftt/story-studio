package studio

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// The CLI can replay a committed request even after its local source has
// disappeared. transact checks the receipt before opening the source here.
func (s *session) mediaWrite(op string, r M, dry bool) M {
	slot := requestedSlot(r)
	card := s.mediaOwner(slot, s.at)
	base := integer(r, "ownerVersion")
	ensure(base > 0, "supply a positive ownerVersion from media-list")
	if card.Version != base {
		fail("VERSION_CONFLICT", "character card changed", M{"expected": base, "actual": card.Version})
	}
	if s.dirty(card.ID) {
		fail("INPUT_CHANGED", "pending character edit: "+card.ID)
	}
	var plan M
	if op == "media-upload" {
		plan = s.mediaUpload(slot, base, r)
	} else {
		plan = s.mediaSelect(slot, base, r)
	}
	// The planned result includes the digest, not just the source path.
	// For repairs also cover the bytes that would be replaced.
	proof := s.previewKey(op, plan)
	if dry {
		plan["previewId"] = proof
	} else {
		checkPreview(r, proof)
	}
	return plan
}

func readUpload(path string) []byte {
	const maxBytes = 64 << 20
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		failAt("INVALID_REQUEST", "/file", "expected a readable local file")
	}
	if info.Size() <= 0 || info.Size() > maxBytes {
		failAt("INVALID_FORMAT", "/file", "expected a nonempty media file up to 64 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		failAt("INVALID_REQUEST", "/file", "cannot open local file")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || int64(len(b)) != info.Size() {
		failAt("FILE_CONFLICT", "/file", "file changed or could not be read")
	}
	return b
}

func (s *session) mediaUpload(slot mediaSlot, base int, r M) M {
	path := need(r, "file")
	if _, supplied := r["note"]; supplied {
		need(r, "note")
	}
	b := readUpload(path)
	metadata := inspectMedia(b, slot.purpose)
	digest := sum(b)
	metadata["digest"], metadata["size"] = digest, len(b)
	p := originalID(metadata)
	original := s.find(p, s.at, 0)
	reused := original != nil
	if !reused {
		if s.actual[p] != "" {
			fail("FILE_CONFLICT", "unexpected file at managed original path", p)
		}
		original = &Object{Kind: "file", ID: p, Root: p, Fields: metadata}
		s.save(original, "file")
	} else {
		checkArchive(original.Kind == "file" && str(original.Fields, "digest") == digest && s.log.paths[p].Now == digest, "unexpected original registration: "+p)
	}
	repair := reused && s.actual[p] != digest
	if !reused || repair {
		s.put(p, b)
		s.register(p, p, digest)
		if repair {
			// Restoring identical bytes changes neither the pinned file
			// version nor any selection, even for shared originals.
			s.change(p, "internal", "repair", 0, 0)
		}
	}

	id := slot.candidates() + digest
	c := s.find(id, s.at, 0)
	reusedCandidate := c != nil
	if c == nil {
		fields := M{"owner": slot.owner, "ownerVersion": base, "purpose": slot.purpose, "fileName": filepath.Base(path)}
		if note := str(r, "note"); note != "" {
			fields["note"] = note
		}
		c = &Object{Kind: mediaCandidate, ID: id, Root: id, Fields: fields}
		c.link("original", original, original.Commit)
		s.save(c, "upload")
	} else {
		checkArchive(c.Kind == mediaCandidate && s.originalFor(c).ID == p, "unexpected candidate: "+id)
	}
	out := maps.Clone(c.Fields)
	out["candidate"], out["original"] = id, originalInfo(original)
	out["reused"], out["reusedOriginal"], out["repaired"] = reusedCandidate, reused, repair
	if repair {
		out["previousDigest"] = s.actual[p]
	}
	return out
}

func (s *session) mediaSelect(slot mediaSlot, base int, r M) M {
	value, supplied := r["candidate"]
	if !supplied {
		failAt("INVALID_REQUEST", "/candidate", "supply a candidate ID or explicit null to clear")
	}
	expected := integer(r, "expectedVersion")
	ensure(r["expectedVersion"] != nil && expected >= 0, "expectedVersion is required, use 0 for the first selection")
	id := slot.selectionID()
	choice := s.find(id, s.at, 0)
	if choice == nil {
		choice = &Object{Kind: mediaSelection, ID: id, Root: id}
	}
	if choice.Version != expected {
		fail("VERSION_CONFLICT", "selection changed", M{"expected": expected, "actual": choice.Version})
	}
	var candidate *Object
	if value != nil {
		key := need(r, "candidate")
		candidate = s.candidate(key, s.at)
		if !strings.HasPrefix(key, slot.candidates()) || candidate.Fields["owner"] != slot.owner || candidate.Fields["purpose"] != slot.purpose {
			failAt("INVALID_REFERENCE", "/candidate", "candidate belongs to another owner or purpose")
		}
		f := s.originalFor(candidate)
		_, state := s.readOriginal(f)
		requireOriginal(state, f)
	}
	old := str(choice.Fields, "candidate")
	affected := []M{}
	if old != "" && old != value {
		// Only direct consumers of this slot's previous image/recording.
		// Multiple confirmations can pin the same candidate to different
		// card versions. A shot's text-only binding is never a media use.
		links := map[string][]M{id: nil}
		s.incomingRefs(links, "both", s.at)
		for _, link := range links[id] {
			used := s.find(id, s.at, integer(link, "usesVersion"))
			if used != nil && str(used.Fields, "candidate") == old {
				affected = append(affected, link)
			}
		}
	}
	changed := choice.Fields["candidate"] != value || choice.Version != 0 && integer(choice.Fields, "ownerVersion") != base
	if changed {
		choice.Fields = M{"owner": slot.owner, "ownerVersion": base, "purpose": slot.purpose, "candidate": value}
		choice.Refs = nil
		if candidate != nil {
			choice.link("candidate", candidate, candidate.Commit)
		}
		s.save(choice, "select")
	}
	selection, _ := s.selectionInfo(slot, base, s.seq)
	return M{"owner": slot.owner, "ownerVersion": base, "purpose": slot.purpose,
		"selection": selection, "changed": changed, "affected": affected}
}
