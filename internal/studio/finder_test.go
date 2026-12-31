package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFinderMetadataExcludedFromProject(t *testing.T) {
	s := project(t)
	book := call(t, s, "import", M{"product": fixture(t, "novel")})
	before := call(t, s, "project-diff", nil)
	paths := []string{"studio/meta/.DS_Store", "studio/meta/events/.DS_Store"}
	for _, p := range paths {
		putFile(t, s, p, "Finder")
	}
	s.Close()
	call(t, s, "brief", nil)
	call(t, s, "checkout", M{"target": book["id"]})
	call(t, s, "check", nil)
	if after := call(t, s, "project-diff", nil); enc(after) != enc(before) {
		t.Fatal(after)
	}
	if files := call(t, s, "status", nil)["files"]; enc(files) != "[]" {
		t.Fatal(files)
	}
	call(t, s, "submit", edit(t, s, "workspace/after.md", 0, "text", "可写"))
	key := claim(t, s, "agent/test")
	token := call(t, s, "review", nil)["token"]
	putFile(t, s, paths[1], "updated")
	page := call(t, s, "project-diff", M{"reviewToken": token})
	if page["hasMore"] != false || strings.Contains(enc(page), ".DS_Store") {
		t.Fatal(page)
	}
	rawOK(t, s, M{"op": "snapshot", "session": key, "message": "test", "reviewToken": token, "confirm": true})
	if diff := call(t, s, "project-diff", nil); integer(diff, "fileCount") != 0 {
		t.Fatal(diff)
	}
	dest := filepath.Join(t.TempDir(), "copy")
	rawOK(t, s, M{"op": "backup", "session": key, "destination": dest})
	rawOK(t, s, M{"op": "unlock", "session": key})
	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(dest, p)); !os.IsNotExist(err) {
			t.Fatal("Finder file entered backup", p, err)
		}
		if _, err := os.Stat(filepath.Join(s.dir, p)); err != nil {
			t.Fatal("source file lost", err)
		}
	}
	clone := Open(dest)
	defer clone.Close()
	call(t, clone, "check", nil)
	for _, p := range []string{"studio/meta/.other", "studio/meta/other/.DS_Store", journalPath(sum([]byte("orphan")))} {
		putFile(t, s, p, "orphan")
		bad(t, s, "CORRUPT_ARCHIVE", "brief", nil)
		if err := os.Remove(filepath.Join(s.dir, p)); err != nil {
			t.Fatal(err)
		}
	}
	putFile(t, s, journalPath(s.cacheHead), "altered")
	bad(t, s, "CORRUPT_ARCHIVE", "status", nil)
	if err := os.Symlink("project.json", filepath.Join(dest, paths[0])); err != nil {
		t.Fatal(err)
	}
	bad(t, clone, "STORAGE_ERROR", "brief", nil)
}
