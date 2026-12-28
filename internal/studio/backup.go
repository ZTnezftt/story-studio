package studio

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"story.studio/headless/third_party/docdb"
)

// Check the nearest existing directory before creating anything. A symlink
// or case-insensitive alias can put a supposedly external path in the source.
func backupParent(src *os.Root, dir string) string {
	source, err := src.Stat(".")
	must(err)
	existing := dir
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if os.IsNotExist(err) && existing != filepath.Dir(existing) {
			existing = filepath.Dir(existing)
			continue
		}
		must(err)
		for path := resolved; ; path = filepath.Dir(path) {
			info, err := os.Stat(path)
			must(err)
			ensure(!os.SameFile(source, info), "backup destination must be outside project")
			if path == filepath.Dir(path) {
				break
			}
		}
		tail, err := filepath.Rel(existing, dir)
		must(err)
		return filepath.Join(resolved, tail)
	}
}

// Stream directly into an unpublished staging directory. Hash the exact
// bytes copied, including large media, Git packs and zero-length files.
func backupDigest(src, dst *os.Root, path string, buf []byte) string {
	info, err := src.Lstat(path)
	must(err)
	ensure(info.Mode().IsRegular(), "expected a regular file: "+path)
	in, err := src.Open(path)
	must(err)
	defer in.Close()
	actual, err := in.Stat()
	must(err)
	if !os.SameFile(info, actual) {
		fail("BACKUP_INCOMPLETE", "file replaced during backup: "+path)
	}
	h := sha256.New()
	var target io.Writer = h
	var out *os.File
	if dst != nil {
		must(dst.MkdirAll(filepath.Dir(path), 0755))
		out, err = dst.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		must(err)
		target = io.MultiWriter(h, out)
	}
	n, readErr := io.CopyBuffer(target, struct{ io.Reader }{in}, buf)
	if out != nil {
		must(out.Close())
	}
	must(readErr)
	if n != info.Size() {
		fail("BACKUP_INCOMPLETE", "file size changed during backup: "+path)
	}
	return hex.EncodeToString(h.Sum(nil))
}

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
	parent := backupParent(s.root, filepath.Dir(dst))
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
	must(os.MkdirAll(parent, 0755))
	if backupParent(s.root, filepath.Dir(dst)) != parent {
		fail("BACKUP_INCOMPLETE", "destination changed during backup")
	}
	tmp, e := os.MkdirTemp(parent, ".studio-backup-")
	must(e)
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, "project")
	must(os.Mkdir(stage, 0755))
	root, e := os.OpenRoot(stage)
	must(e)
	defer root.Close()
	buf := make([]byte, 64<<10)
	for p, expected := range s.actual {
		if backupDigest(s.root, root, p, buf) != expected {
			fail("BACKUP_INCOMPLETE", "file changed during backup: "+p)
		}
	}
	gitManifest := func(to *os.Root) map[string]string {
		paths := map[string]string{}
		must(fs.WalkDir(s.root.FS(), ".git", func(p string, d fs.DirEntry, e error) error {
			must(e)
			if d.IsDir() {
				if p == ".git/hooks" {
					return fs.SkipDir
				}
				if to != nil {
					must(to.MkdirAll(p, 0755))
				}
				return nil
			}
			ensure(d.Type().IsRegular() && !strings.HasSuffix(p, ".lock") && p != ".git/objects/info/alternates", "non-portable Git entry: "+p)
			paths[p] = backupDigest(s.root, to, p, buf)
			return nil
		}))
		return paths
	}
	before := gitManifest(root)
	copy := Open(stage)
	defer copy.Close()
	clone := copy.session(root, "")
	proof := clone.verify()
	latest, e := clone.db.FullStatus()
	must(e)
	for p, h := range before {
		if backupDigest(root, nil, p, buf) != h {
			fail("BACKUP_INCOMPLETE", "Git copy mismatch: "+p)
		}
	}
	must(s.db.Rebuild())
	now, e := s.db.Worktree()
	must(e)
	if enc(before) != enc(gitManifest(nil)) || enc(latest.Git) != enc(st.Git) || s.view.Fingerprint() != now.Fingerprint() || s.view.Fingerprint() != clone.view.Fingerprint() {
		fail("BACKUP_INCOMPLETE", "files changed while copying")
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		fail("EXISTS", "destination changed during backup")
	}
	if backupParent(s.root, filepath.Dir(dst)) != parent {
		fail("BACKUP_INCOMPLETE", "destination changed during backup")
	}
	must(os.Rename(stage, filepath.Join(parent, filepath.Base(dst))))
	proof["directory"] = dest
	proof["file"] = filepath.Join(dest, "docdb.json")
	return proof
}
