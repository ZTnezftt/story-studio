package studio

import (
	"fmt"
	"slices"
	"strings"
)

// SelectNoteSections matches a unique ATX heading or a suffix of its title
// path. A section includes the heading and its children. Preserve the caller's
// order even when siblings move. On error, unresolved entries are empty so
// review can identify each affected selector without guessing a match.
func SelectNoteSections(text string, selectors []string) ([]string, error) {
	if len(selectors) == 0 {
		return nil, fmt.Errorf("请指定笔记标题")
	}
	type span struct {
		level, start, end int
		title             string
	}
	wanted := make(map[string][]int)
	paths := make([][]string, len(selectors))
	for i, name := range selectors {
		parts := strings.Split(name, "/")
		if len(parts) > 6 || slices.ContainsFunc(parts, func(s string) bool {
			return s == "" || strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n")
		}) {
			return nil, fmt.Errorf("笔记标题路径 %q 无效，请用 / 分隔各级标题", name)
		}
		paths[i] = parts
		leaf := parts[len(parts)-1]
		wanted[leaf] = append(wanted[leaf], i)
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(text, "\uFEFF"), "\r\n", "\n"), "\n")
	stack := make([]*span, 0, 6)
	matches := make([]*span, len(selectors))
	ambiguous := make([]bool, len(selectors))
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		if len(line)-len(trimmed) > 3 || trimmed == "" {
			continue
		}
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) && strings.TrimSpace(strings.TrimLeft(trimmed, fence[:1])) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			tail := strings.TrimLeft(trimmed, trimmed[:1])
			if trimmed[0] != '`' || !strings.Contains(tail, "`") {
				fence = trimmed[:len(trimmed)-len(tail)]
			}
			continue
		}
		rest := strings.TrimLeft(trimmed, "#")
		level := len(trimmed) - len(rest)
		if level == 0 || level > 6 || rest != "" && rest[0] != ' ' && rest[0] != '\t' {
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= level {
			stack[len(stack)-1].end = i
			stack = stack[:len(stack)-1]
		}
		rest = strings.TrimRight(rest, " \t")
		if title := strings.TrimRight(rest, "#"); strings.HasSuffix(title, " ") || strings.HasSuffix(title, "\t") {
			rest = title
		}
		h := &span{level, i, len(lines), strings.TrimSpace(rest)}
		stack = append(stack, h)
		for _, j := range wanted[h.title] {
			start := len(stack) - len(paths[j])
			if start >= 0 && slices.EqualFunc(stack[start:], paths[j], func(s *span, t string) bool { return s.title == t }) {
				ambiguous[j] = matches[j] != nil
				matches[j] = h
			}
		}
	}
	out := make([]string, len(selectors))
	used := make(map[*span]bool)
	var err error
	for i, h := range matches {
		switch {
		case h == nil:
			err = fmt.Errorf("未找到笔记标题 %q", selectors[i])
		case ambiguous[i]:
			err = fmt.Errorf("笔记标题 %q 重名，请用上级标题/子标题消歧或改名", selectors[i])
		case used[h]:
			err = fmt.Errorf("重复选择同一笔记标题 %q", selectors[i])
		default:
			used[h] = true
			end := h.end
			for end > h.start+1 && strings.TrimSpace(lines[end-1]) == "" {
				end--
			}
			out[i] = strings.Join(lines[h.start:end], "\n")
		}
	}
	return out, err
}
