package studio

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"story.studio/headless/third_party/docdb"
)

// A backup includes both the formal Git history and the uncommitted worktree.
// Never copy a lease, transaction journal, process-local label or an unrelated
// untracked file. Publish the directory only after independent re-opening.
func (s *session) backup(dest string) M {
	if dirty := s.status(); len(dirty) > 0 {
		fail("BACKUP_INCOMPLETE", "missing or pending files; inspect status", dirty)
	}
	dst, e := filepath.Abs(dest)
	must(e)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		fail("EXISTS", "choose a new backup directory")
	}
	src, e := filepath.Abs(s.root.Name())
	must(e)
	src, e = filepath.EvalSymlinks(src)
	must(e)
	outside := func(p string) {
		ensure(p != src && !strings.HasPrefix(p, src+string(os.PathSeparator)), "backup destination must be outside project")
	}
	outside(dst)
	must(os.MkdirAll(filepath.Dir(dst), 0755))
	parent, e := filepath.EvalSymlinks(filepath.Dir(dst))
	must(e)
	outside(parent)
	var hold *docdb.Writer
	if s.token == "" {
		hold, e = s.db.AcquireWriter()
	} else {
		hold, e = s.db.AcquireWriterInSession(s.token)
	}
	must(e)
	defer hold.Close()
	st, e := s.db.FullStatus()
	must(e)
	if st.Git.External || !st.Git.Repository || st.Git.InProgress != "" || st.Git.StagedCount != 0 {
		fail("BACKUP_INCOMPLETE", "resolve changes in native Git first")
	}
	tmp, e := os.MkdirTemp(parent, ".studio-backup-")
	must(e)
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, "project")
	must(os.Mkdir(stage, 0755))
	root, e := os.OpenRoot(stage)
	must(e)
	defer root.Close()
	put := func(p string, b []byte) {
		must(root.MkdirAll(filepath.Dir(p), 0755))
		must(root.WriteFile(p, b, 0644))
	}
	for p := range s.actual {
		raw, err := s.view.Read(p)
		must(err)
		put(p, raw)
	}
	gitManifest := func(copyFiles bool) map[string]string {
		paths := map[string]string{}
		must(fs.WalkDir(s.root.FS(), ".git", func(p string, d fs.DirEntry, e error) error {
			must(e)
			if d.IsDir() {
				if p == ".git/hooks" {
					return fs.SkipDir
				}
				if copyFiles {
					must(root.MkdirAll(p, 0755))
				}
				return nil
			}
			ensure(d.Type().IsRegular() && !strings.HasSuffix(p, ".lock") && p != ".git/objects/info/alternates", "non-portable Git entry: "+p)
			b := disk(s.root, p)
			paths[p] = sum(b)
			if copyFiles {
				put(p, b)
			}
			return nil
		}))
		return paths
	}
	before := gitManifest(true)
	copy := Open(stage)
	defer copy.Close()
	clone := copy.session(root, "")
	proof := clone.verify()
	latest, e := clone.db.FullStatus()
	must(e)
	for p, h := range before {
		if hash(disk(root, p)) != h {
			fail("BACKUP_INCOMPLETE", "Git copy mismatch: "+p)
		}
	}
	must(s.db.Rebuild())
	now, e := s.db.Worktree()
	must(e)
	if enc(before) != enc(gitManifest(false)) || enc(latest.Git) != enc(st.Git) || s.view.Fingerprint() != now.Fingerprint() || s.view.Fingerprint() != clone.view.Fingerprint() {
		fail("BACKUP_INCOMPLETE", "files changed while copying")
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		fail("EXISTS", "destination changed during backup")
	}
	must(os.Rename(stage, dst))
	proof["directory"] = dest
	proof["file"] = filepath.Join(dest, "docdb.json")
	return proof
}
