package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

const native = ".tickets/native/"
const legacy = ".tickets/"

type FileSet map[string][]byte
type Board struct {
	Tickets map[string]Ticket
	States  map[string]State
	Legacy  map[string]string
}

func safeDir(root string) error {
	for _, p := range []string{root, filepath.Join(root, ".tickets")} {
		x, e := os.Lstat(p)
		if e != nil || !x.IsDir() || x.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("require explicit QA directory with real .tickets directory: %s", p)
		}
	}
	p := filepath.Join(root, ".tickets", "native")
	if x, e := os.Lstat(p); e == nil && (!x.IsDir() || x.Mode()&os.ModeSymlink != 0) {
		return fmt.Errorf("unsafe native ticket directory")
	} else if e != nil && !os.IsNotExist(e) {
		return e
	}
	return nil
}
func diskFiles(root string) (FileSet, error) {
	if err := safeDir(root); err != nil {
		return nil, err
	}
	files := FileSet{}
	err := filepath.WalkDir(filepath.Join(root, ".tickets"), func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected ticket file %s", rel)
		}
		if strings.HasSuffix(rel, ".md") {
			b, e := os.ReadFile(p)
			if e != nil {
				return e
			}
			files[rel] = b
			return nil
		}
		// The short-lived exclusive writer lock is not a ticket.
		if rel == native+".write.lock" {
			return nil
		}
		return fmt.Errorf("unexpected ticket file %s", rel)
	})
	return files, err
}
func git(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	b, err := cmd.Output()
	if err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			return nil, fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(x.Stderr)))
		}
		return nil, err
	}
	return b, nil
}
func gitFiles(root, ref string, staged bool) (FileSet, error) {
	var names []byte
	var err error
	if staged {
		names, err = git(root, "ls-files", "-z", "--", ".tickets/")
	} else {
		// Resolve to an unambiguous commit before using it in object expressions.
		if strings.HasPrefix(ref, "-") {
			return nil, fmt.Errorf("invalid base ref")
		}
		b, e := git(root, "rev-parse", "--verify", ref+"^{commit}")
		if e != nil {
			return nil, e
		}
		ref = strings.TrimSpace(string(b))
		names, err = git(root, "ls-tree", "-r", "--name-only", "-z", ref, "--", ".tickets/")
	}
	if err != nil {
		return nil, err
	}
	files := FileSet{}
	for _, name := range strings.Split(string(names), "\x00") {
		if name == "" {
			continue
		}
		if !strings.HasSuffix(name, ".md") {
			return nil, fmt.Errorf("unexpected tracked ticket path %s", name)
		}
		if _, ok := files[name]; ok {
			return nil, fmt.Errorf("unmerged ticket %s", name)
		}
		object := ref + ":" + name
		if staged {
			object = ":" + name
		}
		contents, e := git(root, "show", object)
		if e != nil {
			return nil, e
		}
		files[name] = contents
	}
	return files, nil
}
func legacyStatus(b []byte) (string, error) {
	lines := strings.Split(string(b), "\n")
	if len(lines) < 3 || lines[0] != "---" {
		return "", fmt.Errorf("invalid old front matter")
	}
	for _, line := range lines[1:] {
		if line == "---" {
			break
		}
		if strings.HasPrefix(line, "status: ") {
			s := strings.TrimSpace(strings.TrimPrefix(line, "status: "))
			if oneOf(s, "open", "in_progress", "closed") {
				return s, nil
			}
			break
		}
	}
	return "", fmt.Errorf("invalid legacy status")
}
func load(files FileSet) (Board, error) {
	b := Board{map[string]Ticket{}, map[string]State{}, map[string]string{}}
	for p, data := range files {
		id := strings.TrimSuffix(path.Base(p), ".md")
		if !idRE.MatchString(id) {
			return b, fmt.Errorf("invalid ticket path %s", p)
		}
		switch {
		case p == native+id+".md":
			t, e := parseTicket(data)
			if e != nil {
				return b, fmt.Errorf("%s: %w", p, e)
			}
			if t.ID != id {
				return b, fmt.Errorf("%s: mismatched ID", p)
			}
			s, _ := replay(t)
			b.Tickets[id] = t
			b.States[id] = s
		case p == legacy+id+".md":
			s, e := legacyStatus(data)
			if e != nil {
				return b, fmt.Errorf("%s: %w", p, e)
			}
			b.Legacy[id] = s
		default:
			return b, fmt.Errorf("unexpected ticket path %s", p)
		}
	}
	for id, t := range b.Tickets {
		old, exists := files[legacy+id+".md"]
		if exists != (t.LegacyHash != "") || exists && (digest(old) != t.LegacyHash || b.Legacy[id] == "closed") {
			return b, fmt.Errorf("%s: invalid archived legacy reference", id)
		}
		for _, d := range b.States[id].Issue.Dependencies {
			if _, ok := b.States[d]; !ok && b.Legacy[d] == "" {
				return b, fmt.Errorf("%s: unknown dependency %s", id, d)
			}
		}
	}
	// DFS rejects cycles across current native dependencies.
	color := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if color[id] == 1 {
			return fmt.Errorf("dependency cycle at %s", id)
		}
		if color[id] == 2 {
			return nil
		}
		color[id] = 1
		for _, d := range b.States[id].Issue.Dependencies {
			if _, ok := b.States[d]; ok {
				if e := visit(d); e != nil {
					return e
				}
			}
		}
		color[id] = 2
		return nil
	}
	for id := range b.Tickets {
		if err := visit(id); err != nil {
			return b, err
		}
	}
	return b, nil
}
func (b Board) blocked(id string) []string {
	blocked := []string{}
	for _, d := range b.States[id].Issue.Dependencies {
		if s, ok := b.States[d]; ok {
			if s.Status != "closed" {
				blocked = append(blocked, d)
			}
		} else if b.Legacy[d] != "closed" {
			blocked = append(blocked, d)
		}
	}
	return blocked
}
func verifyDelta(before, after FileSet, role, actor string) error {
	if _, err := load(before); err != nil {
		return fmt.Errorf("base: %w", err)
	}
	if _, err := load(after); err != nil {
		return err
	}
	for p, old := range before {
		now, ok := after[p]
		if !ok {
			return fmt.Errorf("deleted historical ticket %s", p)
		}
		if !strings.HasPrefix(p, native) {
			if !bytes.Equal(old, now) {
				return fmt.Errorf("legacy archive changed: %s", p)
			}
			continue
		}
		a, _ := parseTicket(old)
		b, _ := parseTicket(now)
		if a.ID != b.ID || a.Version != b.Version || a.LegacyHash != b.LegacyHash || len(a.Events) > len(b.Events) || !reflect.DeepEqual(a.Events, b.Events[:len(a.Events)]) {
			return fmt.Errorf("non-append-only history: %s", p)
		}
	}
	for p, raw := range after {
		if !strings.HasPrefix(p, native) {
			if _, ok := before[p]; !ok {
				return fmt.Errorf("new legacy ticket prohibited: %s", p)
			}
			continue
		}
		t, _ := parseTicket(raw)
		count := 0
		if prior, ok := before[p]; ok {
			a, _ := parseTicket(prior)
			count = len(a.Events)
		}
		for _, event := range t.Events[count:] {
			if event.Role != role || event.Actor != actor {
				return fmt.Errorf("%s: new event actor/role does not match commit verifier", p)
			}
		}
	}
	return nil
}
func ids(b Board) []string {
	out := []string{}
	for id := range b.Tickets {
		out = append(out, id)
	}
	for id := range b.Legacy {
		if _, ok := b.Tickets[id]; !ok {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
func locked(root string, fn func() error) error {
	if err := safeDir(root); err != nil {
		return err
	}
	d := filepath.Join(root, ".tickets", "native")
	if err := os.Mkdir(d, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	p := filepath.Join(d, ".write.lock")
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return fmt.Errorf("QA directory busy (or interrupted writer): %w; verify no writer then remove lock", e)
	}
	f.Close()
	defer os.Remove(p)
	return fn()
}
func persist(root string, t Ticket, body []byte, create bool) error {
	dir := filepath.Join(root, ".tickets", "native")
	f, e := os.CreateTemp(dir, ".pending-")
	if e != nil {
		return e
	}
	p := f.Name()
	defer os.Remove(p)
	if e = f.Chmod(0644); e == nil {
		_, e = f.Write(body)
	}
	if e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	target := filepath.Join(dir, t.ID+".md")
	if create {
		return os.Link(p, target)
	} // exclusive creation, never overwrite
	return os.Rename(p, target)
}
