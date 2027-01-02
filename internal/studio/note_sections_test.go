package studio

import (
	"slices"
	"strings"
	"testing"
)

func TestNoteSections(t *testing.T) {
	const first = "## 沈栀\n### 基础设定 ###\n不知情\n\n#### 线索\n录音\n    ## 缩进代码"
	const last = "  ## 陆媛\n### 基础设定\n目击者"
	text := "\uFEFF# 人物\n" + first + "\n\n" + last + "\n"
	for _, doc := range []string{text, strings.ReplaceAll(text, "\n", "\r\n")} {
		for _, tc := range []struct{ names, want []string }{
			{[]string{"陆媛", "沈栀"}, []string{last, first}},
			{[]string{"沈栀/基础设定"}, []string{strings.TrimPrefix(first, "## 沈栀\n")}},
			{[]string{"人物/陆媛/基础设定"}, []string{"### 基础设定\n目击者"}},
		} {
			got, err := SelectNoteSections(doc, tc.names)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("sections %q = %q, %v", tc.names, got, err)
			}
		}
	}
	for _, names := range [][]string{nil, {"基础设定"}, {"沈栀", "人物/沈栀"}, {"陆媛", "陆媛"},
		{"沈栀/线索"}, {"缩进代码"}, {"/陆媛"}, {"人物//沈栀"}, {"陆媛/"}, {" "}, {"线索\n###"}} {
		if _, err := SelectNoteSections(text, names); err == nil {
			t.Errorf("accepted %q", names)
		}
	}
	mixed, err := SelectNoteSections(text, []string{"基础设定", "陆媛", "失踪"})
	if err == nil || !slices.Equal(mixed, []string{"", last, ""}) {
		t.Fatalf("misidentified affected selectors: %q, %v", mixed, err)
	}
}

func TestNoteSectionBoundaries(t *testing.T) {
	const section = "# 甲\n#非标题\n````md\n# 乙\n```\n# 甲\n````\n~~~\n# 乙\n~~~~\n####### 超过六级"
	doc := section + "\n# 乙\n###### 小标题\n正文\n#\n不在乙中"
	got, err := SelectNoteSections(doc, []string{"甲", "乙"})
	if err != nil || !slices.Equal(got, []string{section, "# 乙\n###### 小标题\n正文"}) {
		t.Fatalf("heading or fence boundaries: %q, %v", got, err)
	}
}

func TestNoteChangeClassification(t *testing.T) {
	note := func(v int, text string) *Object {
		return &Object{Version: v, Fields: M{"text": text}}
	}
	for _, tc := range []struct{ before, after, kind string }{
		{"甲", "甲\n乙", "appendedOnly"}, {"甲\n", "甲\n乙", "appendedOnly"},
		{"甲", "甲\r\n乙", "appendedOnly"}, {"甲", "甲乙", "modifiedExisting"},
		{"甲\n乙", "甲", "modifiedExisting"}, {"甲", "甲", "unchangedText"},
	} {
		change, review := noteChange(note(1, tc.before), note(2, tc.after), nil, nil, nil, false)
		if !review || change["kind"] != tc.kind {
			t.Errorf("%q got %v review=%v", tc, change, review)
		}
	}
}
