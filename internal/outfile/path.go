package outfile

import (
	"fmt"
	"os"
	"path/filepath"
)

// A sidecar must not become an external edit in the project it describes.
func CheckPath(project, dest string) error {
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("output requires an unused filename. Choose a new path outside the project. Existing files are never replaced. For --json-out or --full-out use DIR/ for a unique name")
	}
	// Resolve a symlink before interpreting a following "..", just as
	// OpenFile will. Dir/Abs would clean those components too early.
	dir, _ := filepath.Split(dest)
	if dir == "" {
		dir = "."
	}
	return CheckDirectory(project, dir)
}

func CheckDirectory(project, dir string) error {
	src, err := os.Stat(project)
	if err != nil {
		return err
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
			return fmt.Errorf("output requires an existing directory")
		}
		if os.SameFile(src, info) {
			return fmt.Errorf("output requires a location outside the project")
		}
		if dir == filepath.Dir(dir) {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}
