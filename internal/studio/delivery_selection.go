package studio

import "fmt"

// A choice belongs to this delivery only. Never infer adoption from creation
// time, and never let an unselected board contribute notes or warnings.
func selectBoards(script *Object, boards map[string][]*Object, at int, requested map[string]string) map[string]*Object {
	selected := make(map[string]*Object)
	if script == nil {
		if len(requested) > 0 {
			fail("INVALID_REFERENCE", "选定分镜需要对应的剧本。")
		}
		return selected
	}
	ambiguous := []M{}
	used := 0
	for i, ep := range script.Children {
		options := boards[ep]
		if id, ok := requested[ep]; ok {
			used++
			for _, board := range options {
				if board.ID == id {
					selected[ep] = board
					break
				}
			}
			if selected[ep] == nil {
				fail("INVALID_REFERENCE", fmt.Sprintf("第 %d 集在所选保存点没有这份分镜。", i+1), ep)
			}
			continue
		}
		switch len(options) {
		case 0:
			continue
		case 1:
			selected[ep] = options[0]
		default:
			choices := []M{}
			for _, b := range options {
				choices = append(choices, M{"id": b.ID, "shots": len(b.Children), "version": b.Version, "basisAt": b.Basis.At})
			}
			ambiguous = append(ambiguous, M{"episode": ep, "number": i + 1, "boards": choices})
		}
	}
	if len(requested) != used {
		fail("INVALID_REFERENCE", "boardByEpisode 的键需填写本剧本的单集对象 ID，值填写分镜对象 ID。请从预览的 episodes[].episode 和 boards[].id 取值，集号和短名无效。")
	}
	if len(ambiguous) > 0 {
		fail("AMBIGUOUS", "存在多份独立分镜，请用 boardByEpisode 逐集指定采用稿。键取 episodes[].episode，值取该集 boards[].id。", M{"target": script.ID, "at": at, "episodes": ambiguous})
	}
	return selected
}

func (s *session) scriptWarnings(o *Object, at int, current bool) []string {
	if !current || at != s.at {
		return nil
	}
	pending := func(n int) string {
		return fmt.Sprintf("第 %d 集剧本有未同步的外部修改，仍导出已保存稿。", n)
	}
	switch o.Kind {
	case "episode":
		if s.formalPending(o) {
			return []string{pending(position(s.get(o.Parent, at), o.ID))}
		}
	case "screenplay":
		if s.dirty(o.ID) {
			return []string{"剧本有未同步的外部修改，仍导出已保存稿。"}
		}
		var warnings []string
		for i, id := range o.Children {
			if s.formalPending(s.get(id, at)) {
				warnings = append(warnings, pending(i+1))
			}
		}
		return warnings
	}
	return nil
}

// All renderers use the episode position at the selected save. The script
// name, episode title and creative content stay on the board's own basis.
type deliveryBoard struct {
	*cutReview
	number, basisNumber       int
	episode                   *Object
	scriptTitle, episodeTitle string
	warnings                  []string
}

func (s *session) deliveryBoard(board *Object, at int, current bool) *deliveryBoard {
	b := board.Basis
	source := s.get(b.Target, b.At)
	parent := s.get(source.Parent, b.At)
	ep := s.get(b.Target, at)
	cut := &deliveryBoard{
		cutReview: s.boardReviewAt(board, at), episode: ep,
		number: position(s.get(ep.Parent, at), ep.ID), basisNumber: position(parent, source.ID),
		scriptTitle: str(parent.Fields, "title"), episodeTitle: str(source.Fields, "title"),
	}
	number := cut.number
	var warnings []string
	if cut.basisNumber != number {
		warnings = append(warnings, fmt.Sprintf("分镜依据的集号为第 %d 集，本次选稿为第 %d 集。", cut.basisNumber, number))
	}
	if current && at == s.at && s.formalPending(board) {
		warnings = append(warnings, fmt.Sprintf("第 %d 集分镜有未同步的外部修改，仍导出已保存稿。", number))
	}
	if b.At < at {
		old := b.Snapshot
		if old == "" {
			old = s.fingerprint(source, s.assemble(source, b.At, nil), b.At)
		}
		if old != s.fingerprint(ep, s.assemble(ep, at, nil), at) {
			warnings = append(warnings, fmt.Sprintf("第 %d 集剧本已改动，分镜仍按原依据呈现。分镜依据保存号 %d，本次导出保存号 %d。", number, b.At, at))
		}
	}
	issues := cut.issues
	for _, issue := range issues {
		issue["episode"] = number
	}
	if len(issues) > 0 {
		warnings = append(warnings, fmt.Sprintf("第 %d 集有 %d 处空场或画面、镜长、发声者缺项。", number, len(issues)))
	}
	cut.warnings = warnings
	return cut
}
