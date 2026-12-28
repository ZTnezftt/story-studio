package docdb

import (
	"errors"
	"fmt"
	"os"
	"unicode/utf8"
)

var ErrConfig = errors.New("missing or invalid docdb.json")

// OpenHistory does not open the working tree. Use At/AdminAt, VersionsPage,
// HistoryPage and formal-to-formal comparisons even with a broken config.
// Ordinary working reads remain unavailable until a successful Refresh.
func OpenHistory(dir string) (*DB, error) {
	path, err := directory(dir)
	if err != nil {
		return nil, err
	}
	return &DB{dir: path}, nil
}

func (d *DB) configAt(s GitState, name string) (files, error) {
	id, e := s.resolve(name)
	if e != nil {
		return nil, e
	}
	switch id {
	case "":
		return files{}, nil
	case "work":
		r, e := os.OpenRoot(d.dir)
		if e != nil {
			return nil, e
		}
		defer r.Close()
		if e = pending(r); e != nil {
			return nil, e
		}
		raw, e := plainRead(r, configName)
		if errors.Is(e, os.ErrNotExist) {
			return files{}, nil
		}
		if e != nil {
			return nil, e
		}
		return files{configName: raw}, nil
	default:
		b, e := (repository{dir: d.dir}).run(nil, "cat-file", "blob", id+":"+configName)
		if e != nil {
			return nil, e
		}
		return files{configName: b}, nil
	}
}

func (d *DB) configPair(from, to string) (files, files, string, string, error) {
	s, e := (repository{dir: d.dir}).state()
	if e != nil {
		return nil, nil, "", "", e
	}
	if from == "" {
		from = "base"
	}
	if to == "" {
		to = "work"
	}
	a, e := d.configAt(s, from)
	if e != nil {
		return nil, nil, "", "", e
	}
	b, e := d.configAt(s, to)
	label := func(n string) string {
		if n != "base" {
			return n
		}
		if s.Version == "" {
			return "empty"
		}
		return s.Version
	}
	return a, b, label(from), label(to), e
}

// RawConfig is restricted to one fixed path and never enumerates unmanaged files.
func (d *DB) RawConfig(from, to string) (Doc, error) {
	a, b, x, y, e := d.configPair(from, to)
	if e != nil {
		return nil, e
	}
	item := func(f files) any {
		raw, ok := f[configName]
		if !ok {
			return nil
		}
		m := Doc{"bytes": len(raw), "digest": digest(raw)}
		if utf8.Valid(raw) {
			m["text"] = string(raw)
		}
		return m
	}
	return Doc{"path": configName, "from": x, "to": y, "before": item(a), "after": item(b)}, nil
}

func (d *DB) ConfigDiff(o DiffOptions) (Diff, error) {
	if o.ID != "" || o.Collection != "" || o.Subtree || o.ReviewToken != "" || o.Path != "" && o.Path != configName {
		return Diff{}, ErrConfig
	}
	a, b, x, y, e := d.configPair(o.From, o.To)
	if e != nil {
		return Diff{}, e
	}
	part := func(f files) *index {
		return &index{files: f, fingerprint: f.hash(), objects: map[string]*record{}, bad: map[string]bool{configName: true}}
	}
	o.From, o.To = x, y
	p, e := compareIndexes(part(a), part(b), o)
	p.ConfigOnly = true
	return p, e
}
func (d *DB) ConfigStatus() (Doc, error) {
	s, e := (repository{dir: d.dir}).state()
	if e != nil {
		return nil, e
	}
	f, e := d.configAt(s, "work")
	if e != nil {
		return nil, e
	}
	_, cause := config(f[configName])
	if cause == nil {
		return nil, ErrConflict
	}
	reason := short(cause.Error(), 240)
	if _, ok := f[configName]; !ok {
		reason = "missing docdb.json"
	}
	busy, e := isBusy(d.dir)
	if e != nil {
		return nil, e
	}
	return Doc{"incomplete": true, "configOnly": true, "busy": busy, "version": s.Version, "revision": f.revision(configName),
		"diagnosticCount": 1, "diagnostics": []Diagnostic{{Code: "config", Path: configName, Reason: reason}}}, nil
}

type ConfigRepair struct {
	Version string `json:"version"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Token   string `json:"token,omitempty"`
	Saved   bool   `json:"saved"`
	Backup  string `json:"backup,omitempty"`
}

// repairPlan never substitutes a working file or an arbitrary Git ref for a
// formal version. The token is invalidated by changes to either endpoint.
func (d *DB) repairPlan(version string) (ConfigRepair, []byte, error) {
	var out ConfigRepair
	s, e := (repository{dir: d.dir}).state()
	if e != nil {
		return out, nil, e
	}
	if version == "" || version == "base" {
		version = s.Version
	}
	if version == "" || version == "work" || version == "empty" {
		return out, nil, errors.New("select a formal version with a valid docdb.json")
	}
	current, e := d.configAt(s, "work")
	if e != nil {
		return out, nil, e
	}
	if _, err := config(current[configName]); err == nil {
		return out, nil, fmt.Errorf("%w: current config is valid; refusing to replace it", ErrConflict)
	}
	history, e := d.configAt(s, version)
	if e != nil {
		return out, nil, e
	}
	if _, err := config(history[configName]); err != nil {
		return out, nil, err
	}
	out = ConfigRepair{Version: version, Before: current.revision(configName), After: history.revision(configName)}
	id, _ := s.resolve(version)
	out.Token = digest(encoded([]any{"config-repair-1", out, id, s.Head, s.Base, s.Branch}))
	return out, history[configName], nil
}

func (d *DB) PlanConfigRepair(version string) (ConfigRepair, error) {
	plan, _, e := d.repairPlan(version)
	return plan, e
}

// RepairConfig replaces only a missing/malformed project configuration.
// Atomic exchange preserves the old bytes, including a late editor change.
func (d *DB) RepairConfig(version, token string) (ConfigRepair, error) {
	return d.RepairConfigInSession("", version, token)
}

// RepairConfigInSession holds the project lock from session validation through completion.
func (d *DB) RepairConfigInSession(session string, version, token string) (ConfigRepair, error) {
	var empty ConfigRepair
	if token == "" {
		return empty, errors.New("preview the configuration and supply its token")
	}
	w, e := d.acquireWriter(session)
	if e != nil {
		return empty, e
	}
	defer w.Close()
	d.mu.Lock()
	defer d.mu.Unlock()
	plan, raw, e := d.repairPlan(version)
	if e != nil {
		return empty, e
	}
	if plan.Token != token {
		return empty, ErrConflict
	}
	root, e := os.OpenRoot(d.dir)
	if e != nil {
		return empty, e
	}
	defer root.Close()
	slot := ".docdb/config-backup-" + uniqueID() + ".json"
	if e = writeSync(root, slot, raw, 0600); e != nil {
		return empty, e
	}
	if e = expectFile(root, configName, plan.Before); e != nil {
		_ = root.Remove(slot)
		return empty, e
	}
	swap := plan.Before != "absent"
	d.view = nil
	d.stamps = nil
	d.names = nil
	if e = moveFile(root, slot, configName, swap); e != nil {
		return empty, fmt.Errorf("inspect %s and docdb.json: %w", slot, e)
	}
	if swap {
		plan.Backup = slot
		if e = expectFile(root, slot, plan.Before); e != nil {
			if expectFile(root, configName, plan.After) == nil {
				e = errors.Join(e, moveFile(root, slot, configName, true))
			}
			return empty, fmt.Errorf("config changed during repair, inspect %s: %w", slot, e)
		}
	}
	if e = expectFile(root, configName, plan.After); e != nil {
		return empty, e
	}
	plan.Saved = true
	plan.Token = ""
	return plan, nil
}
