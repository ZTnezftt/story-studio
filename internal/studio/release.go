package studio

import "fmt"

// Freeze the review summary with the selected cut. No proposal text, reasons
// or future edits belong to the released content.
func (s *session) releaseManifest(o *Object, r M, at int, format string, warnings []string) M {
	cut, review := s.formalCut(o.ID, at, releaseCut)
	m := M{"project": s.uid, "target": o.ID, "at": at, "format": format, "basis": o.Basis,
		"manifestHash": cut.ManifestHash, "revision": cut.Revision}
	if r["formalVersion"] != nil {
		m["source"], m["formalVersion"], m["hasDraft"] = "formal", r["formalVersion"], false
	} else {
		m["source"] = "work"
		if r["at"] != nil && r["at"] != "current" {
			m["source"] = "historical"
		}
		versions := s.log.formalAt(o.ID, at)
		draft := len(versions) == 0 || versions[len(versions)-1].Finalization.ContentHash != cut.ContentHash
		m["latestFormalVersion"], m["hasDraft"] = len(versions), draft
		if draft {
			warnings = append(warnings, "本次选用的内容尚未定稿。")
		}
	}
	open, stale := 0, 0
	for _, w := range review {
		if w["openCandidate"] != nil {
			open++
		} else if w["currentRevision"] != w["version"] {
			stale++
		}
	}
	m["openCandidateCount"], m["staleReferenceCount"] = open, stale
	if open > 0 {
		warnings = append(warnings, fmt.Sprintf("所选范围有 %d 份候选待处理，签发内容未采用这些改动。", open))
	}
	if stale > 0 {
		warnings = append(warnings, fmt.Sprintf("有 %d 处引用仍使用旧修订，请核对依据。", stale))
	}
	if cut.DraftDependencies > 0 {
		warnings = append(warnings, fmt.Sprintf("有 %d 处资产依赖尚未定稿。", cut.DraftDependencies))
	}
	if len(warnings) > 0 {
		m["warnings"] = warnings
	}
	return m
}
