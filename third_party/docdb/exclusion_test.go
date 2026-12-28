package docdb

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exclusionProject(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	for name, raw := range map[string]string{
		configName:    `{"version":1,"collections":{"docs":{"files":"docs.json","schema":"schema.json"}},"attachments":["**"]}`,
		"docs.json":   `{"id":"one"}`,
		"schema.json": `{"type":"object"}`,
		"clip.bin":    content,
		"empty.bin":   "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestExactAttachmentExclusions(t *testing.T) {
	dir := exclusionProject(t, "untouched")
	paths := []string{"clip.bin", "docs.json", "schema.json", configName, "*.bin"}
	db, err := OpenWithOptions(dir, OpenOptions{ExcludeAttachments: paths})
	if err != nil {
		t.Fatal(err)
	}
	paths[0] = "empty.bin"
	info, err := AcquireSession(dir, SessionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer ReleaseSession(dir, info.SessionToken)
	if err := db.RefreshPath("clip.bin"); err == nil || !strings.Contains(err.Error(), "unmanaged path") {
		t.Fatal("excluded path was managed", err)
	}
	for _, refresh := range []func() error{db.RefreshCached, db.Refresh, db.Rebuild} {
		if err := refresh(); err != nil {
			t.Fatal(err)
		}
		w, err := db.Worktree()
		if err != nil {
			t.Fatal(err)
		}
		if n := w.Revisions(); len(n) != 4 || n["clip.bin"] != "" || n["empty.bin"] == "" || n["docs.json"] == "" || n["schema.json"] == "" {
			t.Fatal(n)
		}
		if _, err := db.SaveFilesInSession(info.SessionToken, w, FileBatch{Files: map[string]FileWrite{
			"clip.bin": {IfMatch: "absent", Data: []byte("bad")},
		}}); err == nil || !strings.Contains(err.Error(), "unmanaged or reserved path clip.bin") {
			t.Fatal("excluded path not explicitly rejected", err)
		}
	}
	ordinary, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w, err := ordinary.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if b, err := w.Read("clip.bin"); err != nil || string(b) != "untouched" {
		t.Fatal(err, string(b))
	}
}

func TestExcludedAttachmentInHistoricalTree(t *testing.T) {
	dir := exclusionProject(t, "already tracked")
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	ordinary, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	review, err := ordinary.Review()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ordinary.Commit(review.Token, "before exclusions"); err != nil {
		t.Fatal(err)
	}

	db, err := OpenWithOptions(dir, OpenOptions{
		ExcludeAttachments: []string{"clip.bin", "docs.json", configName},
	})
	if err != nil {
		t.Fatal(err)
	}
	v, err := db.WorktreeAt("v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Read("clip.bin"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if b, err := v.Read("docs.json"); err != nil || len(b) == 0 {
		t.Fatal("collection hidden", err)
	}
	if diff, err := db.Diff(DiffOptions{}); err != nil || diff.FileCount != 0 {
		t.Fatal(diff, err)
	}
}
