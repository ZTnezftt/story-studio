package skill

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntakePackage(t *testing.T) {
	var help bytes.Buffer
	if err := Run([]string{"intake", "--help"}, &help); err != nil || !strings.Contains(help.String(), "reused") {
		t.Fatal("missing intake help", err)
	}
	pkg, project := t.TempDir(), t.TempDir()
	put := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(pkg, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const secret = "PRIVATE-INTAKE-MARKER"
	put("a.md", "台词\r\n"+secret+"\r\n")
	put("b.txt", "证据")
	item := func(id, file string, uses ...string) M {
		x := M{"id": id, "kind": "research", "intent": "preserve", "visibility": "private", "file": file}
		if len(uses) > 0 {
			x["uses"] = uses
		}
		return x
	}
	list := func(items ...M) string {
		return encode(M{"items": items})
	}
	first, second := item("a", "a.md", "b"), item("b", "b.txt")
	put("manifest.json", list(second, first))
	request, _, err := intakeRequest(pkg, "key")
	if err != nil {
		t.Fatal(err)
	}
	edits := rows(request, "edits")
	if len(edits) != 3 || str(object(edits[0], "set"), "text") != "台词\r\n"+secret+"\r\n" ||
		one(edits[0], "refs")["target"] != edits[1]["target"] || strings.Contains(encode(request), "b.txt") {
		t.Fatal("text, forward link or target mapping")
	}
	if err := os.Symlink(filepath.Join(pkg, "b.txt"), filepath.Join(pkg, "alias.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, filepath.Join(pkg, "escape")); err != nil {
		t.Fatal(err)
	}
	reject := func(manifest, reason string) {
		t.Helper()
		put("manifest.json", manifest)
		dst := filepath.Join(t.TempDir(), "new.json")
		var out bytes.Buffer
		err := Run([]string{"intake", project, pkg, "key", dst}, &out)
		if err == nil || !strings.Contains(err.Error(), reason) || strings.Contains(err.Error(), secret) || out.Len() != 0 {
			t.Fatalf("expected %q, got %v", reason, err)
		}
		if _, err := os.Lstat(dst); !os.IsNotExist(err) {
			t.Fatal("failed request left output")
		}
	}
	reject(`{"items":[],"items":[]}`, "重复字段")
	reject(`{"items":[]}`, "1 到 64")
	reject(encode(M{"items": []M{second}, "unresolved": "missing"}), "文本数组")
	reject(list(first, first), "id")
	reject(list(item("../b", "b.txt")), "id")
	reject(list(item("a", "b.txt"), second), "同一文件")
	reject(list(first), "uses")
	reject(list(item("a", "a.md", "b", "b"), second), "uses")
	reject(list(first, item("b", "b.txt", "a")), "循环")
	for _, test := range []struct{ key, bad, reason string }{
		{"visibility", "public", "private"}, {"intent", "adopt", "preserve"},
		{"kind", "asset", "research"}, {"command", "run", "字段"},
	} {
		x := item("b", "b.txt")
		x[test.key] = test.bad
		reject(list(x), test.reason)
	}
	for _, path := range []string{"../a.md", "/a.md", ".hidden.md", "d/../a.md", "missing.md", "alias.md", "escape/a.md", "C:\\file.md"} {
		reject(list(item("a", path)), "包内")
	}
	reject(list(item("b", "media.jpg")), ".md")
	for _, text := range []string{"", " \t", "\xff", "x\x00y"} {
		put("b.txt", text)
		reject(list(second), "UTF-8")
	}
	for _, text := range []string{"![图](p.jpg)", "[外部](../draft.md)", "[p]: /tmp/p", "<IMG src='p'>", "file:///a"} {
		put("b.txt", text)
		reject(list(second), "附件")
	}
	put("b.txt", strings.Repeat("x", 4<<20))
	reject(list(second), "4 MiB")
}

func TestIntakePendingFiles(t *testing.T) {
	// The CLI is the only project writer. Simulate uncommitted changes
	// without editing a project file behind the Store's back.
	target := "workspace/research/key/old.md"
	edits := []M{{"target": target}}
	m := manager{func(op string, fields M) (M, error) {
		if op != "status" {
			t.Fatal("unexpected operation", op)
		}
		return M{"commit": 1, "data": M{"files": []M{{"path": target}}}}, nil
	}}
	for _, test := range []struct {
		head   int
		reason string
	}{{1, "手改"}, {2, "变动"}} {
		func() {
			defer func() {
				failure, ok := recover().(invalid)
				if !ok || !strings.Contains(failure.message, test.reason) {
					t.Errorf("expected %s", test.reason)
				}
			}()
			checkIntakeFiles(m, edits, test.head)
		}()
	}
}
