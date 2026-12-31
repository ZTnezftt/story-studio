package asset

import (
	"maps"
	"slices"
	"strings"
)

// Index normalized names so unrelated locations aren't compared pairwise.
func (l *library) locations(out M, used set, summary bool) {
	owners := map[string][]int{}
	pairs := []M{}
	count := 0
	for i, k := range l.cardIDs {
		c := l.cards[k]
		if data(c)["kind"] != "location" || parent(c) != "" || used != nil && !used[k] {
			continue
		}
		names := set{}
		matched := map[int]bool{}
		for _, label := range labels(c) {
			name := foldName(strings.Join(strings.Fields(label), ""))
			if name == "" || names[name] {
				continue
			}
			names[name] = true
			for _, j := range owners[name] {
				matched[j] = true
			}
			owners[name] = append(owners[name], i)
		}
		count += len(matched)
		if !summary {
			for _, j := range slices.Sorted(maps.Keys(matched)) {
				pairs = append(pairs, M{"keys": []string{short(l.cardIDs[j]), short(k)}, "reason": "sameNameOrAlias"})
			}
		}
	}
	out["locationCandidateCount"] = count
	if !summary {
		out["locationCandidates"] = pairs
	}
}
func (l *library) selectionAudit(out M, coverage, reviews []M, issues []string, summary bool) {
	byBoard := keyed(coverage, "board")
	emptyScenes := map[int]int{}
	emptyCount := 0
	for _, r := range rows(l.selection["review"]) {
		if r["issue"] == "emptyScene" {
			emptyScenes[num(r["episode"])]++
			emptyCount++
		}
	}
	chosen := []M{}
	missingBoards := []int{}
	empty := []string{}
	missing := 0
	for _, ep := range rows(l.selection["episodeIndex"]) {
		n := num(ep["number"])
		if ep["missingBoard"] == true {
			missingBoards = append(missingBoards, n)
			continue
		}
		id := str(ep, "board")
		r := byBoard[id]
		need(num(r["episode"]) == n && num(r["total"]) == num(ep["shots"]) && l.boards[id]["episodeId"] == ep["episode"], "入选分镜与交付索引不符")
		missing += len(r["missing"].([]int))
		if num(r["total"]) == 0 {
			empty = append(empty, id)
		}
		chosen = append(chosen, merge(r, M{"episodeId": ep["episode"], "boardVersion": ep["boardVersion"], "emptySceneCount": emptyScenes[n]}))
	}
	shots := num(l.selection["shots"])
	status := "registered"
	switch {
	case missing+len(missingBoards)+len(issues) > 0 || shots > 0 && len(empty) > 0:
		status = "incomplete"
	case shots == 0:
		status = "noShots"
	case len(reviews) > 0:
		status = "needsReview"
	}
	maps.Copy(out, M{"status": status, "registrationStatus": status, "emptyBoards": empty, "emptySceneCount": emptyCount, "boardCount": len(chosen), "excludedBoardCount": len(l.boards) - len(chosen), "missingBoardCount": len(missingBoards), "shotCount": shots, "mapped": shots - missing, "missingShotCount": missing, "totalReviewShotCount": len(reviews), "issueCount": len(issues)})
	if !summary {
		out["coverage"], out["missingBoards"], out["issues"], out["reviewShots"] = chosen, missingBoards, issues, reviews
	}
}
func (l *library) pendingReview(assignments []M) ([]string, []M, int) {
	cards := set{}
	edges := []M{}
	if pending(l.head) {
		for _, f := range rows(l.head["pendingFiles"]) {
			if k := str(f, "path"); l.cards[k] != nil {
				cards[k] = true
			}
		}
		cursor := ""
		for {
			page := wire(l.call("impact", M{"collection": "assets", "cursor": cursor, "limit": 100}))
			for _, r := range rows(page["items"]) {
				if len(stringsOf(r["pendingTargets"])) == 0 {
					continue
				}
				edges = append(edges, M{"owner": r["id"], "targets": r["pendingTargets"]})
				if k := str(r, "id"); l.cards[k] != nil {
					cards[k] = true
				}
			}
			if page["hasMore"] != true {
				break
			}
			next := str(page, "next")
			need(next != "" && next != cursor, "无效的影响清单游标")
			cursor = next
		}
	}
	// Topological order propagates all pending changes in a single pass.
	review, shots := set{}, set{}
	for _, k := range l.dependencies().order {
		for _, r := range deps(l.cards[k]) {
			if cards[str(r, "target")] {
				cards[k] = true
				break
			}
		}
		if cards[k] {
			review[short(k)] = true
		}
	}
	for _, o := range assignments {
		for _, r := range refs(o, roles...) {
			if cards[str(r, "target")] {
				for _, pin := range refs(o, "of_shot") {
					shots[str(pin, "target")] = true
				}
				break
			}
		}
	}
	return review.sorted(), edges, len(shots)
}
func (l *library) audit(summary bool) M {
	l.loadBoards()
	selected := l.selection != nil
	issues := []string{}
	changes, coverage, reviews, reference := []M{}, []M{}, []M{}, []M{}
	used := set{}
	assignments := l.catalog(M{"type": usageType, "fields": []string{"id", "refs", "data"}})
	links := keyed(assignments, "id")
	consumed := set{}
	seen := func(o M) {
		if selected {
			return
		}
		for _, r := range changed(o) {
			changes = append(changes, merge(r, M{"owner": o["id"]}))
		}
	}
	if !selected {
		for _, k := range l.cardIDs {
			c := l.cards[k]
			seen(c)
			if len(refs(c, "evidence")) == 0 && str(data(c), "origin") == "" {
				issues = append(issues, "no evidence "+k)
			}
		}
	}
	mapped, lost := 0, 0
	for _, id := range l.boardIDs {
		if selected && !l.chosen[id] {
			continue
		}
		info := l.boards[id]
		seen(l.boardRows[id])
		missing, review, invalid := []int{}, []int{}, []int{}
		for i, s := range l.shots(id, "key", "refs", "version", "data") {
			seen(s)
			sid := str(s, "id")
			k := usage(sid)
			o := links[k]
			if o == nil {
				missing = append(missing, i+1)
				continue
			}
			consumed[k] = true
			change := l.binding(s, o)
			if len(stringsOf(change["impacts"])) > 0 {
				item := merge(change, M{"episode": info["episode"], "board": id, "no": i + 1, "key": s["key"], "id": sid})
				if len(stringsOf(change["reasons"])) > 0 {
					review = append(review, i+1)
					reviews = append(reviews, item)
				} else {
					reference = append(reference, item)
				}
			}
			seen(o)
			before := len(issues)
			if !validBinding(o, id, sid) {
				issues = append(issues, "wrong binding "+k)
			}
			elements := refs(o, roles...)
			if msg := roleError(elements, l.cards, "镜头"); msg != "" {
				issues = append(issues, k+" "+msg)
			}
			if len(issues) > before {
				invalid = append(invalid, i+1)
			}
			for _, r := range elements {
				used[str(r, "target")] = true
			}
		}
		row := M{"episode": info["episode"], "board": id, "total": info["shots"], "missing": missing}
		lost += len(missing)
		mapped += num(info["shots"]) - len(missing)
		if selected {
			row["review"], row["invalid"] = review, invalid
		}
		coverage = append(coverage, row)
	}
	g := l.dependencies()
	for _, k := range slices.Backward(g.order) {
		if used[k] {
			for _, r := range deps(l.cards[k]) {
				used[str(r, "target")] = true
			}
		}
	}
	evidence := []M{}
	for _, k := range l.cardIDs {
		if selected && !used[k] {
			continue
		}
		for _, r := range changed(l.cards[k]) {
			if r["kind"] == "evidence" {
				evidence = append(evidence, M{"asset": short(k), "target": r["target"], "used": r["version"], "current": r["observedVersion"]})
			}
		}
	}
	out := M{"referenceOnlyShotCount": len(reference), "evidenceChangeCount": len(evidence)}
	if !summary {
		out["referenceOnlyShots"], out["evidenceChanges"] = reference, evidence
	}
	for _, o := range assignments {
		k := str(o, "id")
		if !consumed[k] && (!selected || l.chosen[str(data(o), "boardId")]) {
			issues = append(issues, "orphan "+k)
		}
	}
	if selected {
		l.selectionAudit(out, coverage, reviews, issues, summary)
		out["accuracy"] = l.compareAll(M{"summary": summary}, links, 8)
		l.locations(out, used, summary)
		return out
	}
	l.locations(out, nil, summary)
	pendingCards, pendingEdges, pendingShots := l.pendingReview(assignments)
	counts := map[string]int{}
	for _, r := range reviews {
		for _, reason := range stringsOf(r["reasons"]) {
			counts[reason]++
		}
	}
	groups, usedRoles := M{}, M{}
	roots, components, depth, selections := 0, 0, 0, 0
	review, changedCards, unused := set{}, set{}, set{}
	for _, k := range l.cardIDs {
		c := l.cards[k]
		if parent(c) == "" {
			roots++
			add(groups, str(data(c), "kind"), 1)
		}
		components += len(refs(c, "component"))
		depth = max(depth, g.depth[k])
		if g.review[k] {
			changedCards[short(k)] = true
			if l.cardReview(k) {
				review[short(k)] = true
			}
		}
		if !used[k] {
			unused[short(k)] = true
		}
	}
	for _, o := range assignments {
		for _, r := range refs(o, roles...) {
			add(usedRoles, str(r, "kind"), 1)
			selections++
		}
	}
	maps.Copy(out, M{"pendingReviewShotCount": pendingShots, "directBindingShotCount": counts["binding"], "reviewShotCount": counts["dependency"], "sourceChangedShotCount": counts["source"], "totalReviewShotCount": len(reviews), "roots": roots, "kinds": groups, "variants": len(l.cards) - roots, "roles": usedRoles, "selections": selections, "components": components, "maxDepth": depth, "mapped": mapped})
	if summary {
		maps.Copy(out, M{"boardCount": len(coverage), "missingShotCount": lost, "issueCount": len(issues), "unusedCount": len(unused), "changeCount": len(changes), "reviewAssetCount": len(review), "referenceChangedAssetCount": len(changedCards), "pendingReviewAssetCount": len(pendingCards), "pendingEdgeCount": len(pendingEdges)})
	} else {
		maps.Copy(out, M{"coverage": coverage, "issues": issues, "unused": unused.sorted(), "changes": changes, "review": review.sorted(), "referenceChanged": changedCards.sorted(), "pendingReview": pendingCards, "pendingEdges": pendingEdges, "reviewShots": reviews})
	}
	return out
}
