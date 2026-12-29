package docdb

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// A conflict may involve the destination, a displaced edit, or both.
// Return relative paths only, without the two versions of the document.
type RecoveryConflict struct {
	Path      string `json:"path"`
	External  bool   `json:"external"`
	Displaced string `json:"displaced,omitempty"`
}

// Counts cover all files in the batch, including evidence and metadata.
// RemainingCount excludes conflicts. InstalledCount measures only this call.
type RecoveryReport struct {
	State             string             `json:"state"`
	Pending           bool               `json:"pending"`
	Replayed          bool               `json:"replayed"`
	EntryCount        int                `json:"entryCount"`
	AlreadyInstalled  int                `json:"alreadyInstalled"`
	RemainingCount    int                `json:"remainingCount"`
	InstalledCount    int                `json:"installedCount"`
	Conflicts         []RecoveryConflict `json:"conflicts"`
	EmptyTransactions []string           `json:"emptyTransactions"`
}

var errRecoveryConflicts = fmt.Errorf("%w: external edits", ErrConflict)

// Empty scratch directories are advisory. Never clean up unknown entries or
// follow links, and never let an unrelated directory prevent recovery.
func emptyTransactions(root *os.Root) []string {
	empty := []string{}
	entries, err := fs.ReadDir(root.FS(), ".docdb")
	if err != nil {
		return empty
	}
	for _, d := range entries {
		name := d.Name()
		if !d.IsDir() || !strings.HasPrefix(name, "tx-") || len(name) != 35 {
			continue
		}
		if _, err := hex.DecodeString(name[3:]); err != nil {
			continue
		}
		p := ".docdb/" + name
		f, err := root.OpenFile(p, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
		if err != nil {
			continue
		}
		_, err = f.Readdirnames(1)
		f.Close()
		if err == io.EOF {
			empty = append(empty, p)
		}
	}
	return empty
}

// InspectRecovery holds a shared kernel lock without taking or extending a
// writer session. It never opens a partial DB or creates a lock file.
func InspectRecovery(dir string) (RecoveryReport, error) {
	return recovery(dir, "", false)
}

// RecoverWithReport repeats validation under the normal session and exclusive
// writer lock. Inspection results are never accepted as mutation authority.
func RecoverWithReport(dir, session string) (RecoveryReport, error) {
	return recovery(dir, session, true)
}

func recovery(dir, session string, apply bool) (RecoveryReport, error) {
	var report RecoveryReport
	dir, err := directory(dir)
	if err != nil {
		return report, err
	}
	if apply {
		lock, err := lockForWrite(dir, session)
		if err != nil {
			return report, err
		}
		defer lock.Close()
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return report, err
	}
	defer root.Close()
	if !apply {
		lock, err := sharedLock(root)
		if err != nil {
			return report, err
		}
		if lock != nil {
			defer lock.Close()
		}
	}

	b, err := plainRead(root, journalName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return report, err
	}
	report.EmptyTransactions = emptyTransactions(root)
	report.Conflicts = []RecoveryConflict{}
	if errors.Is(err, os.ErrNotExist) {
		report.State = "idle"
		return report, nil
	}
	var t intent
	if err = Decode(b, &t); err != nil {
		return report, errors.Join(ErrPending, err)
	}
	if err = t.checkJournalSlots(root); err != nil {
		return report, errors.Join(ErrPending, err)
	}
	want := digest(b)
	if err = t.checkManifest(root, journalName, want); err != nil {
		return report, errors.Join(ErrPending, err)
	}
	report.Pending = true
	report.EntryCount = len(t.Entries)
	if apply {
		err = t.finish(root, want, func(string) error { return nil }, &report)
	} else {
		err = t.validate(root, false, &report)
		if e := t.checkManifest(root, journalName, want); e != nil {
			return RecoveryReport{}, errors.Join(ErrPending, e)
		}
	}
	if errors.Is(err, errRecoveryConflicts) {
		report.State = "conflict"
		if !apply {
			return report, nil
		}
	}
	if err != nil {
		return report, errors.Join(ErrPending, err)
	}
	report.State = "ready"
	if apply {
		report.State = "replayed"
		report.Replayed = true
		report.Pending = false
		report.RemainingCount = 0
	}
	return report, nil
}
