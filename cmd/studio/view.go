package main

import (
	"fmt"
	"os"
	"path/filepath"

	"story.studio/headless/internal/studio"
)

// A sidecar must not become an external edit in the project it describes.
func checkOutputPath(project, dest string) error {
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("--full-out requires an unused filename")
	}
	src, err := os.Stat(project)
	if err != nil {
		return err
	}
	// Resolve a symlink before interpreting a following "..", just as
	// OpenFile will. Dir/Abs would clean those components too early.
	dir, _ := filepath.Split(dest)
	if dir == "" {
		dir = "."
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	for {
		info, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("--full-out requires an existing directory")
		}
		if os.SameFile(src, info) {
			return fmt.Errorf("--full-out requires a location outside the project")
		}
		if dir == filepath.Dir(dir) {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}

// Strip CLI controls before Store.Run computes the request digest, including
// for NDJSON. Check the mode before running any operation with side effects.
func presentation(r studio.M, compact, raw bool) (bool, error) {
	if v, ok := r["view"]; ok {
		delete(r, "view")
		if v != "full" && v != "compact" || compact && v != "compact" {
			return false, fmt.Errorf("view must be full or compact and match the CLI flag")
		}
		compact = v == "compact"
	}
	if !compact {
		return false, nil
	}
	if raw {
		return false, fmt.Errorf("choose compact or raw")
	}
	switch r["op"] {
	case "import", "preview", "validate", "submit", "adopt", "reject", "receipt",
		"changes", "checkout", "read", "locate", "catalog", "brief", "status", "handoff", "episode-context":
		return true, nil
	default:
		return false, fmt.Errorf("compact output is unsupported for %v. Omit --compact or view=compact. See studio --help for supported commands", r["op"])
	}
}
