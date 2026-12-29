package docdb

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// Writer is a nonblocking, cross-process project lease. Closing (or process
// exit) releases the kernel lock. The existence of writer.lock is not a lease.
type Writer struct {
	mu   sync.Mutex
	db   *DB
	lock *os.File
}

func lockProject(dir string) (*os.File, error) {
	r, e := os.OpenRoot(dir)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	if e = checkComponents(r, lockName); e != nil {
		return nil, e
	}
	if e = r.MkdirAll(".docdb", 0700); e != nil {
		return nil, e
	}
	f, e := r.OpenFile(lockName, os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); e != nil {
		f.Close()
		if errors.Is(e, unix.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, e
	}
	return f, nil
}
func kernelBusy(dir string) (bool, error) {
	r, e := os.OpenRoot(dir)
	if e != nil {
		return false, e
	}
	defer r.Close()
	f, e := sharedLock(r)
	if errors.Is(e, ErrBusy) {
		return true, nil
	}
	if f != nil {
		f.Close()
	}
	return false, e
}

// Inspection must not create .docdb or writer.lock in a pristine backup.
func sharedLock(r *os.Root) (*os.File, error) {
	if e := checkComponents(r, lockName); e != nil {
		return nil, e
	}
	f, e := r.OpenFile(lockName, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB); e != nil {
		f.Close()
		if errors.Is(e, unix.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, e
	}
	return f, nil
}
func (d *DB) AcquireWriter() (*Writer, error) {
	return d.acquireWriter("")
}
func (d *DB) acquireWriter(session string) (*Writer, error) {
	f, e := lockForWrite(d.dir, session)
	if e != nil {
		return nil, e
	}
	r, e := os.OpenRoot(d.dir)
	if e == nil {
		e = pending(r)
		r.Close()
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	return &Writer{db: d, lock: f}, nil
}
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.lock == nil {
		return nil
	}
	e := w.lock.Close()
	w.lock = nil
	return e
}

type journalEntry struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
	Mode   uint32 `json:"mode"`
}
type intent struct {
	Change  *ConfigChange  `json:"configChange,omitempty"`
	ID      string         `json:"id"`
	Config  string         `json:"config"`
	Entries []journalEntry `json:"entries"`
}

func (t intent) dir() string                    { return ".docdb/tx-" + t.ID }
func (t intent) part(j int, kind string) string { return fmt.Sprintf("%s/%05d.%s", t.dir(), j, kind) }
func uniqueID() string                          { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func writeSync(r *os.Root, p string, b []byte, mode fs.FileMode) error {
	return writeSyncFrom(r, p, mode, func(dst io.Writer) error {
		_, err := dst.Write(b)
		return err
	})
}
func writeSyncFrom(r *os.Root, p string, mode fs.FileMode, write func(io.Writer) error) error {
	if e := checkComponents(r, p); e != nil {
		return e
	}
	f, e := r.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, mode)
	if e != nil {
		return e
	}
	e = write(f)
	if e == nil {
		e = f.Sync()
	}
	return errors.Join(e, f.Close())
}
func (i *index) writeContent(p string, dst io.Writer) error {
	if a, stream := i.streamed[p]; stream {
		return a.copyTo(p, dst)
	}
	_, err := dst.Write(i.files[p])
	return err
}

// Build two independent copies before publishing intent. A streamed Git
// blob is read and checked once here. Validation checks each file again.
func (t intent) stageNew(r *os.Root, j int, x journalEntry, next *index) error {
	return writeSyncFrom(r, t.part(j, "new"), 0600, func(journal io.Writer) error {
		return writeSyncFrom(r, t.part(j, "swap"), fs.FileMode(x.Mode), func(install io.Writer) error {
			return next.writeContent(x.Path, io.MultiWriter(journal, install))
		})
	})
}

const maxStagingWorkers = 16

// Only independent tasks in an unpublished journal can run concurrently.
// Report failures in input order and always join every worker before cleanup.
func runStaging(n int, fn func(int) error) error {
	if n == 1 {
		return fn(0)
	}
	workers := min(n, maxStagingWorkers)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for j := w; j < n; j += workers {
				if err := fn(j); err != nil {
					errs[j] = err
					return
				}
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// Resolve modes before encoding the manifest. Only the private journal
// directory exists at this point. Worktree files are checked again after
// staging and the transaction remains unpublished until all checks pass.
func (t intent) stage(r *os.Root, paths []string, old, next *index) (string, error) {
	err := runStaging(len(paths), func(j int) error {
		p := paths[j]
		x := journalEntry{p, old.revision(p), next.revision(p), 0644}
		if err := expectFile(r, p, x.Before); err != nil {
			return err
		}
		if x.Before != "absent" {
			info, err := r.Lstat(p)
			if err != nil {
				return err
			}
			x.Mode = uint32(info.Mode().Perm())
		}
		t.Entries[j] = x
		return nil
	})
	if err != nil {
		return "", err
	}

	if err := t.checkNewPaths(r); err != nil {
		return "", err
	}
	writes := make([]func() error, 0, 2*len(paths)+2)
	for j, x := range t.Entries {
		if x.Before != "absent" {
			writes = append(writes, func() error {
				return writeSyncFrom(r, t.part(j, "old"), 0600, func(w io.Writer) error {
					return old.writeContent(x.Path, w)
				})
			})
		}
		if x.After == "absent" {
			continue
		}
		// For streams, both outputs must share one verified read. For
		// big batches, keeping each pair on one worker avoids extra I/O
		// contention. Otherwise use spare workers to overlap both syncs.
		if _, stream := next.streamed[x.Path]; stream || len(paths) >= maxStagingWorkers {
			writes = append(writes, func() error { return t.stageNew(r, j, x, next) })
			continue
		}
		b := next.files[x.Path]
		writes = append(writes,
			func() error { return writeSync(r, t.part(j, "new"), b, 0600) },
			func() error { return writeSync(r, t.part(j, "swap"), b, fs.FileMode(x.Mode)) },
		)
	}
	// Separate files ensure in-place edits to pending.json cannot also
	// modify the record used to check its completeness during recovery.
	raw := pretty(t)
	writes = append(writes,
		func() error { return writeSync(r, t.dir()+"/intent", raw, 0600) },
		func() error { return writeSync(r, t.dir()+"/publish", raw, 0600) },
	)
	err = runStaging(len(writes), func(j int) error { return writes[j]() })
	return digest(raw), err
}

// Install copies must be independent of the retained journal bytes.
func copySync(r *os.Root, src, dst, expected string, mode fs.FileMode) error {
	if err := checkComponents(r, src); err != nil {
		return err
	}
	in, err := r.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeSyncFrom(r, dst, mode, func(w io.Writer) error {
		sum, _, err := streamDigest(io.TeeReader(in, w))
		if err != nil {
			return err
		}
		if hex.EncodeToString(sum[:]) != expected {
			return ErrConflict
		}
		return nil
	})
}
func syncDir(r *os.Root, p string) error {
	f, e := r.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func moveFile(r *os.Root, src, dst string, swap bool) error {
	return renameFile(r, src, dst, swap, true)
}

// Standalone moves and compensation must flush immediately. A published
// transaction can instead flush all affected directories before it retires
// its journal. Its .old and .new files never participate in these renames.
func renameFile(r *os.Root, src, dst string, swap, syncNow bool) error {
	if e := checkComponents(r, src); e != nil {
		return e
	}
	if e := checkComponents(r, dst); e != nil {
		return e
	}
	a, e := r.Open(path.Dir(src))
	if e != nil {
		return e
	}
	defer a.Close()
	b, e := r.Open(path.Dir(dst))
	if e != nil {
		return e
	}
	defer b.Close()
	if e = renameExclusive(int(a.Fd()), path.Base(src), int(b.Fd()), path.Base(dst), swap); e != nil || !syncNow {
		return e
	}
	return errors.Join(a.Sync(), b.Sync())
}

// The journal verifies the same files several times. Stream each digest
// with bounded scratch space even for a large managed attachment.
func diskRevision(r *os.Root, p string) (string, error) {
	if e := checkComponents(r, p); e != nil {
		return "", e
	}
	f, e := r.Open(p)
	if errors.Is(e, os.ErrNotExist) {
		return "absent", nil
	}
	if e != nil {
		return "", e
	}
	defer f.Close()
	sum, _, e := streamDigest(f)
	if e != nil {
		return "", e
	}
	return hex.EncodeToString(sum[:]), nil
}
func expectFile(r *os.Root, p, expected string) error {
	got, e := diskRevision(r, p)
	if e != nil {
		return e
	}
	if got != expected {
		return fmt.Errorf("%w: %s", ErrConflict, p)
	}
	return nil
}

// Probe new names on the project's filesystem before publishing a batch.
// Two distinct strings can alias via case folding or Unicode normalization.
// A file can also collide with another entry's parent directory. Empty
// exclusive probes check these names before preparing any durable copies.
func (t intent) checkNewPaths(r *os.Root) error {
	tree := t.dir() + "/names"
	dirs := map[string]bool{}
	var ensureDir func(string) error
	ensureDir = func(dir string) error {
		if dirs[dir] {
			return nil
		}
		if dir != "." {
			parent := path.Dir(dir)
			if err := ensureDir(parent); err != nil {
				return err
			}
		}
		if err := r.Mkdir(path.Join(tree, dir), 0700); err != nil {
			return err
		}
		dirs[dir] = true
		return nil
	}
	for _, x := range t.Entries {
		if x.Before != "absent" {
			continue
		}
		if err := ensureDir(path.Dir(x.Path)); err != nil {
			return fmt.Errorf("%w: cannot stage parent for %s: %w", ErrConflict, x.Path, err)
		}
		f, err := r.OpenFile(path.Join(tree, x.Path), os.O_CREATE|os.O_EXCL|os.O_WRONLY|unix.O_NOFOLLOW, 0600)
		if err != nil {
			return fmt.Errorf("%w: cannot stage %s: %w", ErrConflict, x.Path, err)
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	if len(dirs) != 0 {
		return r.RemoveAll(tree)
	}
	return nil
}

func (t intent) checkHeader() error {
	if len(t.ID) != 32 || len(t.Entries) == 0 {
		return errors.New("invalid recovery record")
	}
	if _, err := hex.DecodeString(t.ID); err != nil {
		return errors.New("invalid recovery record")
	}
	return nil
}

// Recovery reconstructs the batch from disk. Two matching manifests can
// still omit a suffix of the transaction. Check the reverse direction too:
// every numbered backup or install slot must have a manifest entry.
func (t intent) checkJournalSlots(r *os.Root) error {
	if err := t.checkHeader(); err != nil {
		return err
	}
	if err := checkComponents(r, t.dir()+"/intent"); err != nil {
		return err
	}
	dir, err := r.Open(t.dir())
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		names, err := dir.Readdirnames(256)
		for _, name := range names {
			stem, kind, ok := strings.Cut(name, ".")
			if !ok || (kind != "old" && kind != "new" && kind != "swap") {
				continue
			}
			if j, e := strconv.Atoi(stem); e == nil && j >= len(t.Entries) && name == path.Base(t.part(j, kind)) {
				return fmt.Errorf("%w: unlisted recovery file %s/%s", ErrConflict, t.dir(), name)
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (t intent) validate(r *os.Root, installed bool, report *RecoveryReport) error {
	if err := t.checkHeader(); err != nil {
		return err
	}
	raw, e := plainRead(r, configName)
	if e != nil {
		return e
	}
	// The config may already have been replaced before an interruption.
	// Re-derive the only permitted transition from the archived original.
	expected := t.Config
	if t.Change != nil {
		found := false
		for j, x := range t.Entries {
			if x.Path != configName {
				continue
			}
			old, err := plainRead(r, t.part(j, "old"))
			if err != nil {
				return err
			}
			next, err := t.Change.apply(old)
			if err != nil || digest(old) != t.Config || x.Before != t.Config || x.After != digest(next) {
				return fmt.Errorf("%w: invalid config migration", ErrConflict)
			}
			expected = x.After
			found = true
		}
		if !found {
			return errors.New("missing migration entry")
		}
	}
	if got := digest(raw); got != t.Config && got != expected {
		return fmt.Errorf("%w: project config changed during recovery", ErrConflict)
	}
	cfg, e := config(raw)
	if e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, x := range t.Entries {
		if !cfg.managed(x.Path) || (x.Path == configName && t.Change == nil) || seen[x.Path] || x.Before == x.After || x.Mode > 0777 {
			return fmt.Errorf("invalid recovery entry %q", x.Path)
		}
		seen[x.Path] = true
	}
	// Verify the independent archive and live installation in parallel.
	// Both checks finish before any write, even when either one fails.
	copies := make(chan error, 1)
	go func() { copies <- t.verifyCopies(r) }()
	live := t.verifyInstallation(r, installed, report)
	if err := errors.Join(<-copies, live); err != nil {
		return err
	}
	if report != nil && len(report.Conflicts) > 0 {
		return fmt.Errorf("%w: %s (%d conflicting paths), keep journal and both versions", errRecoveryConflicts, report.Conflicts[0].Path, len(report.Conflicts))
	}
	return nil
}

func (t intent) verifyCopies(r *os.Root) error {
	for j, x := range t.Entries {
		if err := expectFile(r, t.part(j, "old"), x.Before); err != nil {
			return err
		}
		if err := expectFile(r, t.part(j, "new"), x.After); err != nil {
			return err
		}
	}
	return nil
}

// A case-folding or normalizing filesystem may resolve a different name
// to the expected bytes. Collection scans use actual directory entries.
// Check each affected directory once per verification pass, including
// during recovery and after the final rename.
type installNames map[string]map[string]bool

func (names installNames) require(p string) {
	for p != "." {
		dir, name := path.Dir(p), path.Base(p)
		if names[dir] != nil {
			names[dir][name] = true
			return // the ancestors of this directory were already added
		}
		names[dir] = map[string]bool{name: true}
		p = dir
	}
}

func (names installNames) check(r *os.Root, parents map[string]bool) error {
	// A create may need directories that do not exist yet. Match the
	// nearest existing parent and all of its ancestors exactly.
	for _, dir := range keys(parents) {
		for dir != "." && names[dir] == nil {
			info, err := r.Lstat(dir)
			if errors.Is(err, os.ErrNotExist) {
				dir = path.Dir(dir)
				continue
			}
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("%w: expected directory %s", ErrConflict, dir)
			}
			names.require(dir)
			break
		}
	}
	for _, dir := range keys(names) {
		if err := checkDirectoryNames(r, dir, names[dir]); err != nil {
			return err
		}
	}
	return nil
}

// Consume matching names in bounded chunks. A single edit need not
// retain every entry in a large directory.
func checkDirectoryNames(r *os.Root, dir string, want map[string]bool) error {
	f, err := r.OpenFile(dir, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	for len(want) != 0 {
		entries, err := f.Readdirnames(256)
		for _, entry := range entries {
			delete(want, entry)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if len(want) != 0 {
		return fmt.Errorf("%w: path spelling differs from disk: %s", ErrConflict, path.Join(dir, keys(want)[0]))
	}
	return nil
}

func (t intent) verifyInstallation(r *os.Root, installed bool, report *RecoveryReport) error {
	names := installNames{}
	parents := map[string]bool{}
	for j, x := range t.Entries {
		got, e := diskRevision(r, x.Path)
		if e != nil {
			return e
		}
		external := got != x.After && (installed || got != x.Before)
		if external && report == nil {
			return fmt.Errorf("%w: %s has third-party edits; keep journal and both versions", ErrConflict, x.Path)
		}
		if got != "absent" {
			names.require(x.Path)
		} else if x.After != "absent" {
			parents[path.Dir(x.Path)] = true
		}
		displaced, e := diskRevision(r, t.part(j, "swap"))
		if e != nil {
			return e
		}
		foreign := displaced != "absent" && displaced != x.Before && displaced != x.After
		if foreign && report == nil {
			return fmt.Errorf("%w: displaced external version kept at %s", ErrConflict, t.part(j, "swap"))
		}
		if report != nil {
			switch {
			case external || foreign:
				c := RecoveryConflict{Path: x.Path, External: external}
				if foreign {
					c.Displaced = t.part(j, "swap")
				}
				report.Conflicts = append(report.Conflicts, c)
			case got == x.After:
				report.AlreadyInstalled++
			default:
				report.RemainingCount++
			}
		}
	}
	return names.check(r, parents)
}

func (t intent) applyOne(r *os.Root, j int, report *RecoveryReport) (err error) {
	x := t.Entries[j]
	p := x.Path
	got, e := diskRevision(r, p)
	if e != nil {
		return e
	}
	if got == x.After {
		return nil
	}
	if got != x.Before {
		return fmt.Errorf("%w: %s", ErrConflict, p)
	}
	if report != nil {
		defer func() {
			if err == nil {
				report.InstalledCount++
			}
		}()
	}
	slot := t.part(j, "swap")
	prev, e := diskRevision(r, slot)
	if e != nil {
		return e
	}
	if prev != "absent" && prev == x.Before {
		// A completed swap/delete was interrupted, then the original
		// bytes were put back at the destination. The journal has a
		// verified .old copy. Recheck the displaced inode before freeing
		// its slot, just as we do for the worktree path below.
		duplicate := slot + "-duplicate-" + uniqueID()
		if err := moveFile(r, slot, duplicate, false); err != nil {
			return err
		}
		if err := expectFile(r, duplicate, x.Before); err != nil {
			return errors.Join(err, moveFile(r, duplicate, slot, false))
		}
		if err := r.Remove(duplicate); err != nil {
			return err
		}
		prev = "absent"
	}
	if prev == "absent" && x.After != "absent" {
		// Reconstruct a missing install copy from the verified backup.
		// Never write directly into the published slot or replace a file
		// that arrived since validation.
		tmp := slot + "-" + uniqueID()
		if err := copySync(r, t.part(j, "new"), tmp, x.After, fs.FileMode(x.Mode)); err != nil {
			return err
		}
		if err := moveFile(r, tmp, slot, false); err != nil {
			return err
		}
	} else if prev != x.After {
		return fmt.Errorf("%w: inconsistent swap slot %s", ErrConflict, slot)
	}
	if x.After == "absent" {
		if e = renameFile(r, p, slot, false, false); e != nil {
			return e
		}
		if e = expectFile(r, slot, x.Before); e != nil {
			return errors.Join(e, moveFile(r, slot, p, false))
		}
		return nil
	}
	if e = r.MkdirAll(path.Dir(p), 0755); e != nil {
		return e
	}
	if e = expectFile(r, p, x.Before); e != nil {
		return e
	}
	swap := x.Before != "absent"
	if e = renameFile(r, slot, p, swap, false); e != nil {
		return e
	}
	if swap {
		// A non-cooperating editor might have written between check and rename.
		// Inspect the displaced inode before considering the change successful.
		if e = expectFile(r, slot, x.Before); e != nil {
			if expectFile(r, p, x.After) == nil {
				return errors.Join(e, moveFile(r, slot, p, true))
			}
			return e
		}
	}
	return expectFile(r, p, x.After)
}

// Include entries already installed by a previous process. It may have
// stopped anywhere between a rename and this barrier. Descendants go
// first so the directory entries naming them are persisted last.
func (t intent) syncInstalled(flush func(string) error) error {
	// A directory is required unless it only occurs in deletion paths.
	required := map[string]bool{t.dir(): true}
	for _, x := range t.Entries {
		for dir := path.Dir(x.Path); ; dir = path.Dir(dir) {
			required[dir] = required[dir] || x.After != "absent"
			if dir == "." || (x.Before != "absent" && x.After != "absent") {
				break
			}
		}
	}
	_, root := required["."]
	delete(required, ".")
	for _, dir := range slices.Backward(keys(required)) {
		// An empty parent may have been removed after a deletion.
		// Its surviving ancestors still need to be flushed.
		if err := flush(dir); err != nil && (required[dir] || !errors.Is(err, os.ErrNotExist)) {
			return fmt.Errorf("sync directory %s: %w", dir, err)
		}
	}
	if root {
		return flush(".")
	}
	return nil
}

func (t intent) checkManifest(r *os.Root, published, want string) error {
	if err := expectFile(r, t.dir()+"/intent", want); err != nil {
		return err
	}
	return expectFile(r, published, want)
}

func (t intent) finish(r *os.Root, want string, inject func(string) error, report *RecoveryReport) error {
	if e := t.validate(r, false, report); e != nil {
		return e
	}
	if e := t.checkManifest(r, journalName, want); e != nil {
		return e
	}
	for j := range t.Entries {
		if e := t.applyOne(r, j, report); e != nil {
			return e
		}
		if e := inject(fmt.Sprintf("after-file-%d", j+1)); e != nil {
			return e
		}
	}
	if e := t.syncInstalled(func(dir string) error { return syncDir(r, dir) }); e != nil {
		return e
	}
	if e := inject("after-install-sync"); e != nil {
		return e
	}
	// One final pass verifies both the journal and the exact installed
	// state. At this point a return to Before is no longer success.
	if e := t.validate(r, true, nil); e != nil {
		return e
	}
	if e := t.checkManifest(r, journalName, want); e != nil {
		return e
	}
	// A scanner that started before this batch can detect crossing its boundary.
	// Never promote a partial marker left behind by an interrupted attempt.
	marker := t.dir() + "/epoch-" + uniqueID()
	if e := writeSync(r, marker, []byte(t.ID), 0600); e != nil {
		return e
	}
	if e := r.Rename(marker, ".docdb/epoch"); e != nil {
		return e
	}
	if e := syncDir(r, ".docdb"); e != nil {
		return e
	}
	if e := expectFile(r, journalName, want); e != nil {
		return e
	}
	if e := r.Remove(journalName); e != nil {
		return e
	}
	if e := syncDir(r, ".docdb"); e != nil {
		return e
	}
	// Only our generated scratch files may be removed, never arbitrary descendants.
	for j := range t.Entries {
		for _, k := range []string{"old", "new", "swap"} {
			_ = r.Remove(t.part(j, k))
		}
	}
	_ = r.Remove(t.dir() + "/intent")
	_ = r.Remove(t.dir())
	return nil
}
func (d *DB) persist(old, next *index, paths []string, upgrade *ConfigChange) error {
	r, e := os.OpenRoot(d.dir)
	if e != nil {
		return e
	}
	defer r.Close()
	if e = pending(r); e != nil {
		return e
	}
	t := intent{ID: uniqueID(), Config: old.revision(configName), Change: upgrade}
	if e = r.Mkdir(t.dir(), 0700); e != nil {
		return e
	}
	published := false
	defer func() {
		if !published {
			_ = r.RemoveAll(t.dir())
		}
	}()
	t.Entries = make([]journalEntry, len(paths))
	want, e := t.stage(r, paths, old, next)
	if e != nil {
		return e
	}
	if e = syncDir(r, t.dir()); e != nil {
		return e
	}
	if e = t.validate(r, false, nil); e != nil {
		return e
	}
	if e = d.inject("before-intent"); e != nil {
		return e
	}
	if e = t.checkManifest(r, t.dir()+"/publish", want); e != nil {
		return e
	}
	// Publish atomically without overwriting an unexpected pending file.
	// Once renamed, an error flushing .docdb must leave the archive intact.
	if e = renameFile(r, t.dir()+"/publish", journalName, false, false); e != nil {
		return e
	}
	published = true
	if e = syncDir(r, ".docdb"); e == nil {
		e = d.inject("after-intent")
	}
	if e == nil {
		e = t.finish(r, want, d.inject, nil)
	}
	if e != nil {
		return errors.Join(ErrPending, e)
	}
	return nil
}

// Recover resumes a durable intent, provided every affected file matches the
// old or new digest. Third-party content is never replaced during recovery.
func Recover(dir string) error { return RecoverInSession(dir, "") }
func RecoverInSession(dir, session string) error {
	_, err := RecoverWithReport(dir, session)
	return err
}
func epoch(r *os.Root) (string, error) {
	b, e := plainRead(r, ".docdb/epoch")
	if errors.Is(e, os.ErrNotExist) {
		return "", nil
	}
	return string(b), e
}
