package skill

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type node struct {
	anchor string
	item   M
}

func attributes(m M, fields ...string) {
	if has(m, "extra") {
		object(m, "extra")
	}
	for _, k := range fields {
		if has(m, k) {
			required(m, k)
		}
	}
}
func episodeNodes(ep M, n int) []node {
	only(ep, "key title summary scenes extra", "只接受单个 episode 对象")
	attributes(ep, "key", "title", "summary")
	scenes := rows(ep, "scenes")
	check(len(scenes) > 0, "单集草稿缺少场次")
	name := fmt.Sprintf("ep%d", n)
	nodes := []node{{name, ep}}
	for j, scene := range scenes {
		only(scene, "key location time setting cast blocks extra", "请只提供剧本场次")
		attributes(scene, "key", "location", "time", "setting")
		optionalStrings(scene, "cast")
		blocks := rows(scene, "blocks")
		check(len(blocks) > 0, "场次缺少内容块")
		sceneID := fmt.Sprintf("%s_s%d", name, j+1)
		nodes = append(nodes, node{sceneID, scene})
		for i, b := range blocks {
			only(b, "key kind text speaker delivery tone extra from", "请只提供剧本内容块")
			switch required(b, "kind") {
			case "dialogue", "sound", "narration", "subtitle", "action", "transition":
			default:
				check(false, "未知剧本内容块类型")
			}
			required(b, "text")
			attributes(b, "key", "speaker", "delivery", "tone")
			optionalStrings(b, "from")
			nodes = append(nodes, node{fmt.Sprintf("%s_b%d", sceneID, i+1), b})
		}
	}
	return nodes
}

func assignKeys(eps []M, first int) M {
	var nodes []node
	used := map[string]bool{}
	for i, ep := range eps {
		for _, v := range episodeNodes(ep, first+i) {
			if key := str(v.item, "key"); key != "" {
				check(!used[key], "重复 key "+key)
				used[key] = true
			} else {
				nodes = append(nodes, v)
			}
		}
	}
	// Reserve all explicit anchors before filling gaps, including later episodes.
	added := M{}
	for _, node := range nodes {
		key := node.anchor
		for i := 2; used[key]; i++ {
			key = fmt.Sprintf("%s_%d", node.anchor, i)
		}
		node.item["key"] = key
		used[key] = true
		added[node.anchor] = key
	}
	return added
}

func paragraphRanges(list []int) string {
	slices.Sort(list)
	spans := []string{}
	for i := 0; i < len(list); {
		j := i + 1
		for j < len(list) && list[j] == list[j-1]+1 {
			j++
		}
		span := strconv.Itoa(list[i])
		if j > i+1 {
			span += "-" + strconv.Itoa(list[j-1])
		}
		spans = append(spans, span)
		i = j
	}
	return strings.Join(spans, ",")
}

func prepareScript(src selection, plan M, o draftOptions) ([]M, M) {
	required(plan, "title")
	episodes := rows(plan, "episodes")
	report := M{"episodes": len(episodes), "sourceParagraphs": len(src.allowed)}
	if generated := assignKeys(episodes, max(1, o.number)); len(generated) > 0 {
		report["generatedKeys"] = generated
	}
	used := map[string]bool{}
	links, stats := []M{}, []M{}
	unlinked := []string{}
	var outside []string
	owners := map[string][]string{}
	sizes := map[int]int{}
	total := 0
	for i, ep := range episodes {
		before, missing, start := len(links), len(unlinked), total
		for _, scene := range rows(ep, "scenes") {
			for _, b := range rows(scene, "blocks") {
				total++
				key := str(b, "key")
				refs := optionalStrings(b, "from")
				if o.number == 0 {
					delete(b, "from")
				}
				if len(refs) == 0 {
					unlinked = append(unlinked, key)
					continue
				}
				check(src.product != nil, key+" 未选择原文素材，请省略 from 或先选章段核实引用")
				seen := map[string]bool{}
				for _, source := range refs {
					if seen[source] {
						continue
					}
					seen[source] = true
					if !src.allowed[source] {
						if owners[source] == nil {
							outside = append(outside, source)
						}
						owners[source] = append(owners[source], key)
						continue
					}
					links = append(links, M{"owner": key, "kind": "adapted_from", "target": source})
					used[source] = true
				}
			}
		}
		row := o.scriptStats(ep)
		row["blocks"], row["linkedBlocks"], row["sourceLinks"] = total-start, total-start-(len(unlinked)-missing), len(links)-before
		sizes[i+1] = row["spokenChars"].(int)
		stats = append(stats, row)
	}
	if len(outside) > 0 {
		var missing, more, issues []string
		var positions []int
		for _, ref := range outside {
			name := ref + "（" + strings.Join(owners[ref], ",") + "）"
			if n, ok := src.positions[ref]; ok {
				more = append(more, name)
				positions = append(positions, n)
			} else {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			issues = append(issues, "段落不存在，核对原检出短名 "+strings.Join(missing, "、"))
		}
		if len(more) > 0 {
			issues = append(issues, "取材超出选区 "+strings.Join(more, "、"), "确认授权后只补读 --paragraphs "+paragraphRanges(positions)+"，核对后合并原范围重取 context。勿直接扩到全书")
		}
		check(false, strings.Join(issues, "。"))
	}
	report["blocks"], report["linkedBlocks"], report["sourceLinks"] = total, total-len(unlinked), len(links)
	report["episodeStats"], report["linkedParagraphs"], report["unlinkedBlocks"] = stats, len(used), unlinked
	if o.short {
		report["paceWindows"] = []M{paceWindow(sizes, 1, len(episodes))}
	}
	return links, report
}
