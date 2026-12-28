//go:build darwin || linux

package docdb

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

func TestReviewDirectoryBudget(t *testing.T) {
	if dir := os.Getenv("REVIEW_FD_ROOT"); dir != "" {
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 256, Max: 256}); err != nil {
			t.Fatal(err)
		}
		db, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.RefreshCached(); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Reader().Get("book"); err != nil {
			t.Fatal(err)
		}
		ro, err := OpenReadOnly(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = ro.Reader().Get("book"); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docdb.json"), []byte(`{"version":1,"collections":{"books":{"files":"books/*.json"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 150; i++ {
		if err := os.Mkdir(filepath.Join(dir, strconv.Itoa(i)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "books"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "books", "b.json"), []byte(`{"id":"book"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestReviewDirectoryBudget$")
	cmd.Env = append(os.Environ(), "REVIEW_FD_ROOT="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
}
