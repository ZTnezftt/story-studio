package docdb

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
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
	if e = checkComponents(r, lockName); e != nil {
		return false, e
	}
	f, e := r.Open(lockName)
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	defer f.Close()
	e = unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB)
	if errors.Is(e, unix.EWOULDBLOCK) {
		return true, nil
	}
	return false, e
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
	Change *ConfigChange `json:"configChange,omitempty"`
	// Decode only. Never emit the old operation in a new intent.
	LegacyExposure string         `json:"enableNoteReferences,omitempty"`
	ID             string         `json:"id"`
	Config         string         `json:"config"`
	Entries        []journalEntry `json:"entries"`
}

func (t intent) dir() string                    { return ".docdb/tx-" + t.ID }
func (t intent) part(j int, kind string) string { return fmt.Sprintf("%s/%05d.%s", t.dir(), j, kind) }
func uniqueID() string                          { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func writeSync(r *os.Root, p string, b []byte, mode fs.FileMode) error {
	if e := checkComponents(r, p); e != nil {
		return e
	}
	f, e := r.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, mode)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	return errors.Join(e, f.Close())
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
	if e = renameExclusive(int(a.Fd()), path.Base(src), int(b.Fd()), path.Base(dst), swap); e != nil {
		return e
	}
	return errors.Join(a.Sync(), b.Sync())
}
func diskRevision(r *os.Root, p string) (string, error) {
	b, e := plainRead(r, p)
	if errors.Is(e, os.ErrNotExist) {
		return "absent", nil
	}
	if e != nil {
		return "", e
	}
	return digest(b), nil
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
func (t intent) validate(r *os.Root) error {
	if b, e := hex.DecodeString(t.ID); e != nil || len(b) != 16 || len(t.Entries) == 0 {
		return errors.New("invalid recovery record")
	}
	raw, e := plainRead(r, configName)
	if e != nil {
		return e
	}
	// The config may already have been replaced before an interruption.
	// Re-derive the only permitted transition from the archived original.
	expected := t.Config
	if t.LegacyExposure != "" && t.Change != nil {
		return errors.New("ambiguous configuration change")
	}
	migrating := t.LegacyExposure != "" || t.Change != nil
	if migrating {
		found := false
		for j, x := range t.Entries {
			if x.Path != configName {
				continue
			}
			old, err := plainRead(r, t.part(j, "old"))
			if err != nil {
				return err
			}
			var next []byte
			if t.Change != nil {
				next, err = t.Change.apply(old)
			} else {
				next, err = legacyExposure(old, t.LegacyExposure)
			}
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
	for j, x := range t.Entries {
		if !cfg.managed(x.Path) || (x.Path == configName && !migrating) || seen[x.Path] || x.Before == x.After || x.Mode > 0777 {
			return fmt.Errorf("invalid recovery entry %q", x.Path)
		}
		seen[x.Path] = true
		if e = expectFile(r, t.part(j, "old"), x.Before); e != nil {
			return e
		}
		if e = expectFile(r, t.part(j, "new"), x.After); e != nil {
			return e
		}
		got, e := diskRevision(r, x.Path)
		if e != nil {
			return e
		}
		if got != x.Before && got != x.After {
			return fmt.Errorf("%w: %s has third-party edits; keep journal and both versions", ErrConflict, x.Path)
		}
		displaced, e := diskRevision(r, t.part(j, "swap"))
		if e != nil {
			return e
		}
		if displaced != "absent" && displaced != x.Before && displaced != x.After {
			return fmt.Errorf("%w: displaced external version kept at %s", ErrConflict, t.part(j, "swap"))
		}
	}
	return nil
}
func (t intent) applyOne(r *os.Root, j int) error {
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
	slot := t.part(j, "swap")
	prev, e := diskRevision(r, slot)
	if e != nil {
		return e
	}
	if prev != "" && prev != "absent" && prev != x.After {
		return fmt.Errorf("%w: inconsistent swap slot %s", ErrConflict, slot)
	}
	if x.After == "absent" {
		if e = moveFile(r, p, slot, false); e != nil {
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
	if prev == "absent" {
		b, e := plainRead(r, t.part(j, "new"))
		if e != nil {
			return e
		}
		if digest(b) != x.After {
			return ErrConflict
		}
		if e = writeSync(r, slot, b, fs.FileMode(x.Mode)); e != nil {
			return e
		}
	}
	if e = expectFile(r, p, x.Before); e != nil {
		return e
	}
	swap := x.Before != "absent"
	if e = moveFile(r, slot, p, swap); e != nil {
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
func (t intent) finish(r *os.Root, inject func(string) error) error {
	if e := t.validate(r); e != nil {
		return e
	}
	for j := range t.Entries {
		if e := t.applyOne(r, j); e != nil {
			return e
		}
		if e := inject(fmt.Sprintf("after-file-%d", j+1)); e != nil {
			return e
		}
	}
	for _, x := range t.Entries {
		if e := expectFile(r, x.Path, x.After); e != nil {
			return e
		}
	}
	if e := t.validate(r); e != nil {
		return e
	}
	// A scanner that started before this batch can detect crossing its boundary.
	if e := writeSync(r, t.dir()+"/epoch", []byte(t.ID), 0600); e != nil && !errors.Is(e, os.ErrExist) {
		return e
	}
	if e := r.Rename(t.dir()+"/epoch", ".docdb/epoch"); e != nil {
		return e
	}
	if e := syncDir(r, ".docdb"); e != nil {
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
func (d *DB) persist(old, next files, paths []string, upgrade *ConfigChange) error {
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
	for j, p := range paths {
		x := journalEntry{p, old.revision(p), next.revision(p), 0644}
		if e = expectFile(r, p, x.Before); e != nil {
			return e
		}
		if b, ok := old[p]; ok {
			info, e := r.Lstat(p)
			if e != nil {
				return e
			}
			x.Mode = uint32(info.Mode().Perm())
			if e = writeSync(r, t.part(j, "old"), b, 0600); e != nil {
				return e
			}
		}
		if b, ok := next[p]; ok {
			if e = writeSync(r, t.part(j, "new"), b, 0600); e != nil {
				return e
			}
		}
		t.Entries = append(t.Entries, x)
	}
	if e = writeSync(r, t.dir()+"/intent", pretty(t), 0600); e != nil {
		return e
	}
	if e = syncDir(r, t.dir()); e != nil {
		return e
	}
	if e = t.validate(r); e != nil {
		return e
	}
	if e = d.inject("before-intent"); e != nil {
		return e
	}
	if e = r.Link(t.dir()+"/intent", journalName); e != nil {
		return e
	}
	published = true
	if e = syncDir(r, ".docdb"); e == nil {
		e = d.inject("after-intent")
	}
	if e == nil {
		e = t.finish(r, d.inject)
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
	dir, e := directory(dir)
	if e != nil {
		return e
	}
	f, e := lockForWrite(dir, session)
	if e != nil {
		return e
	}
	defer f.Close()
	r, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer r.Close()
	b, e := plainRead(r, journalName)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	var t intent
	if e = Decode(b, &t); e != nil {
		return errors.Join(ErrPending, e)
	}
	if e = t.finish(r, func(string) error { return nil }); e != nil {
		return errors.Join(ErrPending, e)
	}
	return nil
}
func epoch(r *os.Root) (string, error) {
	b, e := plainRead(r, ".docdb/epoch")
	if errors.Is(e, os.ErrNotExist) {
		return "", nil
	}
	return string(b), e
}
