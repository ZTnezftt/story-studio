package studio

import (
	"strings"
	"testing"
)

func TestCompactReplyDoesNotMaskProblemsOrChangeReceipts(t *testing.T) {
	req := M{"op": "preview", "edits": []any{
		M{"target": "workspace/one.md", "set": M{"text": "新稿。"}},
		M{"target": "workspace/two.md", "set": M{"text": "续写"}},
		M{"target": "workspace/three.md", "set": M{"text": "不同"}},
	}}
	rows := []M{
		{"id": "workspace/one.md", "version": 1, "after": M{"text": "新稿。", "refs": []string{"first"}}, "protected": true, "warning": "check first"},
		{"id": "workspace/two.md", "version": 2, "before": M{"text": "旧稿"}, "after": M{"text": "续写"}, "baseHash": "digest"},
		{"id": "workspace/three.md", "version": 1, "after": M{"text": "实际写入"}},
	}
	full := reply(9, M{"preview": true, "changes": 3, "plan": M{"written": rows}})
	full["warning"] = "review"
	original := enc(full)
	view := CompactReply(req, full)
	if enc(full) != original || view["warning"] != full["warning"] || view["commit"] != 9 {
		t.Fatal(full, view)
	}
	got := view["data"].(M)["plan"].(M)["written"].([]M)
	if got[0]["verifiedTextChars"] != 3 || got[0]["protected"] != true || got[0]["warning"] != "check first" ||
		enc(got[0]["after"]) != `{"refs":["first"]}` || enc(got[1:]) != enc(rows[1:]) {
		t.Fatal(got)
	}
	err := M{"ok": false, "error": M{"code": "VERSION_CONFLICT", "detail": rows}}
	if enc(CompactReply(req, err)) != enc(err) {
		t.Fatal("lost conflict details")
	}
}

func TestCompactReadCitedNotesAndLeafMetadata(t *testing.T) {
	paragraph := M{"key": "p1", "text": "一\n二", "extra": M{"marks": []any{"【", "】"}}}
	p := M{"format": "novel/1", "title": "原书", "chapters": []M{
		{"title": "引子", "key": "c1", "paragraphs": []M{paragraph}},
	}}
	full := reply(10, M{"object": &Object{ID: "id", Kind: "novel", Version: 2, Protected: true}, "product": p,
		"basis": checkoutBasis{Basis: Basis{At: 5}, EditHead: "secret"},
		"referencedNotes": []M{{"path": "workspace/引子.md", "version": 2, "text": "完整笔记", "hash": "hash",
			"currentVersion": 3, "currentHash": "current", "stale": true, "pending": true}}})
	original := enc(full)
	got := CompactReply(M{"op": "checkout"}, full)["data"].(M)
	if enc(full) != original || got["at"] != 5 || got["protected"] != true || strings.Contains(enc(got), "secret") ||
		strings.Contains(enc(got), "完整笔记") || enc(got["referencedNotes"]) != `[{"currentVersion":3,"path":"workspace/引子.md","pending":true,"stale":true,"version":2}]` {
		t.Fatal(got)
	}
	if enc(got["content"].(M)["chapters"]) != `[{"key":"c1","paragraphs":[["p1","一\n二",{"extra":{"marks":["【","】"]}}]],"title":"引子"}]` {
		t.Fatal(got)
	}
}
