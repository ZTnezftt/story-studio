package docdb

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// A walk owns its previous tree. Neither a worktree view nor a result
// retained by a different call can seed the changed-path computation.
const historyWindow = 64

func (g repository) walkTrees(versions []Version, opts OpenOptions, visit func(Version, fileSet) error) error {
	var prior fileSet
	for start := 0; start < len(versions); {
		end := min(start+historyWindow, len(versions))
		group := versions[start:end]
		steps := make([]treeStep, len(group))
		if start == 0 {
			steps[0].full = true
		}
		first := max(1, start)
		if first < end {
			changes, err := g.historySteps(versions[first-1], versions[first:end])
			if err != nil {
				// Some tree-ish refs (e.g. annotated tags) work with
				// ls-tree but not diff-tree --stdin. Never use a partial
				// change list. Read this group one complete tree at a time.
				for _, v := range group {
					f, readErr := g.readTree(v.Commit, prior.files, opts)
					if readErr != nil {
						return errors.Join(err, readErr)
					}
					if err := visit(v, f); err != nil {
						return err
					}
					prior = f
				}
				start = end
				continue
			}
			copy(steps[first-start:], changes)
		}
		var err error
		for j, step := range steps {
			if step.full {
				// A config change can reclassify even unchanged blobs.
				steps[j], err = g.listTree(group[j].Commit)
				if err != nil {
					return err
				}
			}
		}
		prior, err = g.readTrees(steps, prior, opts, func(j int, f fileSet) error {
			return visit(group[j], f)
		})
		if err != nil {
			return err
		}
		start = end
	}
	return nil
}

func (g repository) historySteps(base Version, group []Version) ([]treeStep, error) {
	// Explicit pairs compare successive formal tags, even when a Git
	// commit's actual parent is not the preceding formal version.
	var input bytes.Buffer
	for _, v := range group {
		fmt.Fprintln(&input, v.Commit, base.Commit)
		base = v
	}
	raw, err := g.run(input.Bytes(), "diff-tree", "--stdin", "--always", "--raw", "-r", "-z",
		"--no-renames", "--no-abbrev", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none")
	if err != nil {
		return nil, err
	}
	return parseHistorySteps(raw, group)
}

func parseHistorySteps(raw []byte, group []Version) ([]treeStep, error) {
	steps := make([]treeStep, len(group))
	sep := []byte{0}
	for j, v := range group {
		header, rest, ok := bytes.Cut(raw, sep)
		if !ok || string(header) != v.Commit {
			return nil, fmt.Errorf("missing Git history boundary at %s", v.Name)
		}
		raw = rest
		step := &steps[j]
		for len(raw) != 0 && raw[0] == ':' {
			meta, rest, ok := bytes.Cut(raw[1:], sep)
			if !ok {
				return nil, errors.New("truncated Git history record")
			}
			name, rest, ok := bytes.Cut(rest, sep)
			p := string(name)
			fields := strings.Fields(string(meta))
			if !ok || len(fields) != 5 || !validManagedPath(p) {
				return nil, fmt.Errorf("invalid Git history record at %s", v.Name)
			}
			raw = rest
			mode, oid, status := fields[1], fields[3], fields[4]
			switch {
			case status == "D" && mode == "000000":
				step.removed = append(step.removed, p)
			case (status == "M" || status == "A") && (mode == "100644" || mode == "100755") && len(oid) == len(v.Commit):
				step.blobs = append(step.blobs, treeBlob{p, oid})
			default:
				return nil, fmt.Errorf("unsupported Git tree entry %q", p)
			}
			if p == configName {
				step.full = true
			}
		}
	}
	if len(raw) != 0 {
		return nil, errors.New("unexpected trailing Git history output")
	}
	return steps, nil
}
