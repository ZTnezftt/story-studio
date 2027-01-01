package outfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A sidecar must not become an external edit in the project it describes.
func CheckPath(project, dest string, initializing bool) error {
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("output requires an unused filename. Choose a new path outside the project. Existing files are never replaced. For --json-out or --full-out use DIR/ for a unique name")
	}
	// Resolve a symlink before interpreting a following "..", just as
	// OpenFile will. Dir/Abs would clean those components too early.
	dir, name := filepath.Split(dest)
	if dir == "" {
		dir = "."
	}
	return CheckDirectory(project, dir, name, initializing)
}

// PhysicalDir resolves an existing directory before cleaning parent traversals.
// Even the working directory returned by Getwd can be a symlink.
func PhysicalDir(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = cwd + string(filepath.Separator) + dir
	}
	return filepath.EvalSymlinks(dir)
}

func CheckDirectory(project, dir, name string, initializing bool) error {
	dir, err := PhysicalDir(dir)
	if err != nil {
		return err
	}
	src, err := os.Stat(project)
	if initializing && os.IsNotExist(err) {
		// The output directory must already exist, so it cannot be inside
		// the new project. The file itself must not occupy a directory
		// that init is about to create, even via a parent alias.
		return checkNewProjectPath(project, dir, name)
	}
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

func checkNewProjectPath(project, dir, name string) error {
	dest, err := os.Stat(dir)
	if err != nil || !dest.IsDir() {
		return fmt.Errorf("output requires an existing directory")
	}
	for {
		// Keep unresolved components intact until we reach the existing
		// ancestor. Cleaning first would misinterpret a symlink before "..".
		parent, next := filepath.Split(strings.TrimRightFunc(project, func(r rune) bool {
			return r == '/' || r == filepath.Separator
		}))
		if next == "" || next == ".." {
			return fmt.Errorf("cannot resolve the new project directory")
		}
		if parent == "" {
			parent = "."
		}
		info, err := os.Stat(parent)
		if os.IsNotExist(err) {
			project = parent
			continue
		}
		if err != nil {
			return err
		}
		if os.SameFile(info, dest) && strings.EqualFold(next, name) {
			return fmt.Errorf("output requires a location outside the project")
		}
		return nil
	}
}
