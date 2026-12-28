package docdb

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func historyFixture(t testing.TB) (*DB, []Version) {
	t.Helper()
	dir := t.TempDir()
	put := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(configName, []byte(`{"version":1,"collections":{"docs":{"files":"*.json"}},"attachments":["*.bin"]}`))
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var versions []Version
	for j, size := range []int{33, 0, -1, 256 << 10} {
		name := "a file.json"
		if j >= 2 {
			name = "新名字.json"
		}
		if j == 2 {
			for _, p := range []string{"a file.json", "media.bin"} {
				if err := os.Remove(filepath.Join(dir, p)); err != nil {
					t.Fatal(err)
				}
			}
		}
		put(name, encoded(Doc{"id": "item", "n": j}))
		if size >= 0 {
			put("media.bin", bytes.Repeat([]byte{byte(j)}, size))
		}
		put("ignored.bin", []byte{byte(j)})
		review, err := d.Review()
		if err != nil {
			t.Fatal(err)
		}
		saved, err := d.Commit(review.Token, "revision")
		if err != nil || saved.Warning != "" {
			t.Fatal(saved, err)
		}
		versions = append(versions, saved.Version)
	}
	return d, versions
}

func TestHistoryAcrossWindows(t *testing.T) {
	d, versions := historyFixture(t)
	g := repository{dir: d.dir}
	opts := OpenOptions{StreamAttachmentsAt: 32, ExcludeAttachments: []string{"ignored.bin"}}
	// Repeat a commit, skip a parent and walk backwards. No version may
	// silently assume HEAD, an implicit first parent or a nonempty diff.
	sequence := []int{0, 2, 2, 1, 3, 0, 1, 2, 3}
	var order []Version
	for j := range 2*historyWindow + 3 {
		v := versions[sequence[j%len(sequence)]]
		order = append(order, Version{fmt.Sprintf("v%d", j+1), v.Commit})
	}
	expected := map[string]fileSet{}
	for _, v := range versions {
		f, err := g.readTree(v.Commit, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		expected[v.Commit] = f
	}
	steps, err := g.historySteps(order[0], order[1:historyWindow])
	if err != nil || len(steps) != historyWindow-1 || len(steps[1].blobs)+len(steps[1].removed) != 0 {
		t.Fatalf("unexpected steps for duplicate refs: %v %v", steps, err)
	}
	var seen []Version
	var views []fileSet
	err = g.walkTrees(order, opts, func(v Version, f fileSet) error {
		seen = append(seen, v)
		views = append(views, f)
		return nil
	})
	if err != nil || !slices.Equal(seen, order) {
		t.Fatalf("visited %d of %d versions: %v", len(seen), len(order), err)
	}
	// Check after the entire walk to catch edits to any prior file map.
	for j, f := range views {
		want := expected[order[j].Commit]
		if !sameFiles(f.files, want.files) || !maps.Equal(f.streamed, want.streamed) {
			t.Fatalf("history disagrees with full tree at %s", order[j].Name)
		}
	}
	// Stop while Git is still writing a blob larger than a pipe buffer.
	stop := errors.New("stop walk")
	if err := g.walkTrees(versions, opts, func(Version, fileSet) error { return stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
}

func TestHistoryTagAndIndexChanges(t *testing.T) {
	d, versions := historyFixture(t)
	g := repository{dir: d.dir}
	p, err := d.HistoryPage("item", PageOptions{Limit: 1})
	if err != nil || p.Total != 4 || p.Next == "" {
		t.Fatal(p, err)
	}
	// An annotated tag is a valid tree-ish but not a raw commit ID for
	// diff-tree --stdin. Preserve the tag identity exposed by Versions.
	if _, err := g.run(nil, "tag", "-a", "annotated", versions[1].Commit, "-m", "annotation"); err != nil {
		t.Fatal(err)
	}
	id, err := g.line("rev-parse", "refs/tags/annotated")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.run(nil, "update-ref", tagPrefix+"2", id, versions[1].Commit); err != nil {
		t.Fatal(err)
	}
	if _, err := d.HistoryPage("item", PageOptions{Limit: 1, Cursor: p.Next}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("previous cursor accepted: %v", err)
	}
	if err := os.WriteFile(filepath.Join(d.dir, "新名字.json"), encoded(Doc{"id": "item", "n": 5}), 0600); err != nil {
		t.Fatal(err)
	}
	review, err := d.Review()
	if err != nil || review.Token == "" {
		t.Fatal(review, err)
	}
	// Historical reads do not depend on a usable native staging area.
	if err := os.WriteFile(filepath.Join(d.dir, ".git", "index"), []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := d.History("item")
	if err != nil || len(h) != 4 || h[1].Commit != id {
		t.Fatalf("lost historical version: %v %v", h, err)
	}
	if _, err := d.At("v2"); err != nil {
		t.Fatal(err)
	}
	archive, err := OpenHistory(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	pair := DiffOptions{From: "v1", To: "v2", ID: "item"}
	if delta, err := archive.Diff(pair); err != nil || delta.ObjectCount != 1 {
		t.Errorf("historical diff used Git index: %v %v", delta, err)
	}
	if delta, err := archive.ScopedDiff(pair, "public"); err != nil || delta.ObjectCount != 1 || !delta.Scoped {
		t.Errorf("scoped historical diff: %v %v", delta, err)
	}
	if fields, err := archive.DiffFields(pair); err != nil || fields.Total != 1 {
		t.Errorf("historical fields: %v %v", fields, err)
	}
	if raw, err := archive.RawDiff("a file.json", "v1", "v2"); err != nil || raw["before"] == nil || raw["after"] == nil {
		t.Errorf("historical bytes: %v %v", raw, err)
	}
	if raw, err := archive.RawConfig("v1", "base"); err != nil || raw["before"] == nil || raw["to"] != "v4" {
		t.Errorf("historical configuration: %v %v", raw, err)
	}
	if _, err := archive.Diff(DiffOptions{}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("history-only handle read worktree: %v", err)
	}
	if delta, err := d.Diff(DiffOptions{}); err != nil || delta.ObjectCount != 1 {
		t.Errorf("worktree comparison: %v %v", delta, err)
	}
	if _, err := d.Diff(DiffOptions{ReviewToken: review.Token}); err == nil || errors.Is(err, ErrConflict) {
		t.Errorf("review diff skipped native index validation: %v", err)
	}
	if _, err := d.Review(); err == nil {
		t.Fatal("review ignored broken Git index")
	}
	if _, err := g.run(nil, "update-ref", "-d", tagPrefix+"2", id); err != nil {
		t.Fatal(err)
	}
	if _, err := d.History("item"); err == nil || !strings.Contains(err.Error(), "formal tag sequence") {
		t.Fatalf("missing tag was not reported: %v", err)
	}
	// Invalid page bounds must be rejected before starting any Git walk.
	if _, err := d.HistoryPage("item", PageOptions{Limit: -1}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("history read before checking limit: %v", err)
	}
	if _, err := d.VersionsPage(PageOptions{MaxBytes: 1}); err == nil || !strings.Contains(err.Error(), "maxBytes") {
		t.Fatalf("versions read before checking budget: %v", err)
	}
}

func TestHistoryStepParsing(t *testing.T) {
	oid := strings.Repeat("a", 40)
	versions := []Version{{"v1", oid}}
	header := oid + "\x00"
	raw := header + ":100644 100644 " + oid + " " + oid + " M\x00a.json\x00"
	for _, input := range []string{
		"", raw + "extra", header + ":", raw[:len(raw)-1],
		strings.Replace(raw, "a.json", "../bad", 1),
		strings.Replace(raw, " 100644 ", " 120000 ", 1),
		strings.Replace(raw, " M\x00", " R\x00", 1),
	} {
		if _, err := parseHistorySteps([]byte(input), versions); err == nil {
			t.Fatalf("accepted malformed record %q", input)
		}
	}
}
