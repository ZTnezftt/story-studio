package docdb

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const tagPrefix = "refs/tags/docdb-v"

type Version struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}
type GitState struct {
	Repository  bool     `json:"repository"`
	Branch      string   `json:"branch,omitempty"`
	Head        string   `json:"head,omitempty"`
	Base        string   `json:"base,omitempty"`
	Version     string   `json:"version,omitempty"`
	External    bool     `json:"external"`
	Staged      []string `json:"staged,omitempty"`
	StagedCount int      `json:"stagedCount"`
	InProgress  string   `json:"inProgress,omitempty"`
	versions    []Version
}
type repository struct{ dir, tempIndex string }

func (g repository) command(in []byte, args ...string) *exec.Cmd {
	opts := []string{"--no-replace-objects", "--no-pager", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "core.autocrlf=false", "-c", "core.quotePath=false", "-c", "commit.gpgSign=false", "-c", "core.splitIndex=false"}
	c := exec.Command("git", append(opts, args...)...)
	c.Dir = g.dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") && !strings.HasPrefix(v, "LC_ALL=") && !strings.HasPrefix(v, "DOCDB_SESSION=") {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "LC_ALL=C", "GIT_AUTHOR_NAME=DocDB", "GIT_AUTHOR_EMAIL=docdb@local.invalid", "GIT_COMMITTER_NAME=DocDB", "GIT_COMMITTER_EMAIL=docdb@local.invalid")
	if args[0] != "init" {
		c.Env = append(c.Env, "GIT_DIR="+filepath.Join(g.dir, ".git"), "GIT_WORK_TREE="+g.dir)
	}
	if g.tempIndex != "" {
		c.Env = append(c.Env, "GIT_INDEX_FILE="+g.tempIndex)
	}
	c.Stdin = bytes.NewReader(in)
	return c
}
func (g repository) run(in []byte, args ...string) ([]byte, error) {
	c := g.command(in, args...)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	out, e := c.Output()
	if e != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], e, short(strings.TrimSpace(stderr.String()), 500))
	}
	return out, nil
}
func (g repository) line(args ...string) (string, error) {
	b, e := g.run(nil, args...)
	return strings.TrimSpace(string(b)), e
}
func optional(s string, e error) (string, error) {
	var ee *exec.ExitError
	if errors.As(e, &ee) && ee.ExitCode() == 1 {
		return "", nil
	}
	return s, e
}
func gitDir(dir string) (bool, error) {
	info, e := os.Lstat(filepath.Join(dir, ".git"))
	if errors.Is(e, os.ErrNotExist) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if !info.IsDir() {
		return false, errors.New("requires a dedicated repository with its own .git directory")
	}
	return true, nil
}

// Init creates a dedicated project repository. Existing user files are never
// staged or committed. A configuration supplied by the caller is preserved.
func Init(dir string) error { return InitInSession(dir, "") }
func InitInSession(dir, session string) error {
	if e := os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	dir, e := directory(dir)
	if e != nil {
		return e
	}
	r, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer r.Close()
	hasGit, e := gitDir(dir)
	if e != nil {
		return e
	}
	// Avoid creating local metadata in an unrelated Git repository.
	if hasGit {
		if _, e = r.Lstat(configName); errors.Is(e, os.ErrNotExist) {
			return errors.New("refusing to initialize an existing Git repo without docdb.json")
		}
	}
	guard, err := lockForWrite(dir, session)
	if err != nil {
		return err
	}
	defer guard.Close()
	// A concurrent init may have just finished before the guard was acquired.
	if hasGit, e = gitDir(dir); e != nil {
		return e
	}
	if err = pending(r); err != nil {
		return err
	}
	b, e := plainRead(r, configName)
	if errors.Is(e, os.ErrNotExist) {
		if hasGit {
			return errors.New("refusing to initialize an existing Git repo without docdb.json")
		}
		cfg := Config{Version: 1, Collections: map[string]Collection{"documents": {Files: "documents/**/*.json"}, "notes": {Files: "notes/**/*.md", Scope: "internal"}}}
		if e = writeSync(r, configName, pretty(cfg), 0644); e != nil {
			return e
		}
	} else if e != nil {
		return e
	} else if _, e = config(b); e != nil {
		return e
	}
	if hasGit {
		return nil
	}
	if _, e = (repository{dir: dir}).run(nil, "init", "--quiet", "--initial-branch=main", "--template=", "."); e != nil {
		return e
	}
	if e = r.MkdirAll(".git/info", 0755); e != nil {
		return e
	}
	return writeSync(r, ".git/info/exclude", []byte("/.docdb/*\n!/.docdb/snapshots/\n"), 0644)
}

// Historical reads only need the ordered formal refs. The branch, Git
// index and native operations are still checked by state for every review.
func (g repository) formalState() (GitState, error) {
	var s GitState
	ok, e := gitDir(g.dir)
	if e != nil || !ok {
		return s, e
	}
	s.Repository = true
	lines, e := g.line("for-each-ref", "--sort=version:refname", "--format=%(refname) %(objectname)", tagPrefix+"*")
	if e != nil {
		return s, e
	}
	for _, line := range strings.Split(lines, "\n") {
		if line == "" {
			continue
		}
		t, id, _ := strings.Cut(line, " ")
		v := strings.TrimPrefix(t, tagPrefix)
		if v != strconv.Itoa(len(s.versions)+1) {
			return s, errors.New("formal tag sequence is incomplete; recover docdb-v tags before proceeding")
		}
		s.Base = id
		s.Version = "v" + v
		s.versions = append(s.versions, Version{s.Version, id})
	}
	return s, nil
}

func (g repository) state() (GitState, error) {
	s, e := g.formalState()
	if e != nil || !s.Repository {
		return s, e
	}
	if s.Head, e = optional(g.line("rev-parse", "--verify", "-q", "HEAD")); e != nil {
		return s, e
	}
	if s.Branch, e = optional(g.line("symbolic-ref", "-q", "HEAD")); e != nil {
		return s, e
	}
	s.External = s.Head != s.Base || s.Branch != "refs/heads/main"
	for _, p := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "BISECT_START"} {
		if _, e := os.Lstat(filepath.Join(g.dir, ".git", p)); e == nil {
			s.InProgress = p
			break
		}
	}
	b, e := g.run(nil, "diff", "--cached", "--no-ext-diff", "--no-textconv", "--name-only", "-z")
	if e != nil {
		return s, e
	}
	for _, p := range bytes.Split(b, []byte{0}) {
		if len(p) > 0 {
			s.Staged = append(s.Staged, string(p))
		}
	}
	s.StagedCount = len(s.Staged)
	return s, nil
}
func (s GitState) resolve(name string) (string, error) {
	switch name {
	case "", "base":
		return s.Base, nil
	case "empty":
		return "", nil
	case "work":
		return "work", nil
	}
	for _, v := range s.versions {
		if name == v.Name || name == v.Commit {
			return v.Commit, nil
		}
	}
	return "", fmt.Errorf("%w: unknown formal version %q", ErrNotFound, name)
}
func (g repository) at(id string) (files, error) {
	set, err := g.readTree(id, nil, OpenOptions{})
	return set.files, err
}

func (g repository) readTree(id string, prior files, opts OpenOptions) (fileSet, error) {
	if id == "" {
		return fileSet{files: files{}}, nil
	}
	step, err := g.listTree(id)
	if err != nil {
		return fileSet{}, err
	}
	return g.readTrees([]treeStep{step}, fileSet{files: prior}, opts, nil)
}

type treeBlob struct{ path, oid string }

type treeStep struct {
	full    bool
	blobs   []treeBlob
	removed []string
}

func (g repository) listTree(id string) (treeStep, error) {
	raw, err := g.run(nil, "ls-tree", "-rz", "--full-tree", id)
	if err != nil {
		return treeStep{}, err
	}
	step := treeStep{full: true}
	configIndex := -1
	for _, line := range bytes.Split(raw, []byte{0}) {
		if len(line) == 0 {
			continue
		}
		meta, name, ok := strings.Cut(string(line), "\t")
		m := strings.Fields(meta)
		if !ok || len(m) != 3 || m[1] != "blob" || !validManagedPath(name) || m[0] != "100644" && m[0] != "100755" {
			return treeStep{}, fmt.Errorf("unsupported Git tree entry %q", name)
		}
		if name == configName {
			configIndex = len(step.blobs)
		}
		step.blobs = append(step.blobs, treeBlob{name, m[2]})
	}
	if configIndex < 0 {
		return treeStep{}, errors.New("missing historical project configuration")
	}
	// The configuration determines which subsequent blobs may be streamed.
	step.blobs[0], step.blobs[configIndex] = step.blobs[configIndex], step.blobs[0]
	return step, nil
}

// Feed one bounded group of object IDs through a single cat-file process.
// Consume and validate the output one tree at a time. Never buffer the blobs
// for an entire history, including when a caller stops on a malformed tree.
func (g repository) readTrees(steps []treeStep, prior fileSet, opts OpenOptions, visit func(int, fileSet) error) (fileSet, error) {
	var requests bytes.Buffer
	for _, step := range steps {
		for _, entry := range step.blobs {
			requests.WriteString(entry.oid)
			requests.WriteByte('\n')
		}
	}
	cmd := g.command(requests.Bytes(), "cat-file", "--batch")
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return fileSet{}, e
	}
	if e = cmd.Start(); e != nil {
		pipe.Close()
		return fileSet{}, e
	}
	done := false
	defer func() {
		if !done {
			pipe.Close()
			_ = cmd.Wait()
		}
	}()
	r := bufio.NewReaderSize(pipe, 64<<10)
	for j, step := range steps {
		prior, e = g.readStep(r, step, prior, opts)
		if e != nil {
			return fileSet{}, e
		}
		if visit != nil {
			if err := visit(j, prior); err != nil {
				return fileSet{}, err
			}
		}
	}
	if _, e := r.ReadByte(); e != io.EOF {
		return fileSet{}, errors.New("unexpected trailing Git output")
	}
	done = true
	if e = cmd.Wait(); e != nil {
		return fileSet{}, fmt.Errorf("git cat-file: %w", e)
	}
	return prior, nil
}

func (g repository) readStep(r *bufio.Reader, step treeStep, prior fileSet, opts OpenOptions) (fileSet, error) {
	var out fileSet
	if step.full {
		out.files = make(files, len(step.blobs))
	} else if len(step.removed) == 0 && len(step.blobs) == 0 {
		return prior, nil
	} else {
		out = prior.fork()
		for _, p := range step.removed {
			delete(out.files, p)
			delete(out.streamed, p)
		}
	}
	var buf []byte
	var cfg Config
	if !step.full && (opts.StreamAttachmentsAt > 0 || len(opts.ExcludeAttachments) != 0) {
		var err error
		if cfg, err = config(prior.files[configName]); err != nil {
			return fileSet{}, err
		}
	}
	for _, entry := range step.blobs {
		p := entry.path
		// An updated attachment may cross the streaming threshold in
		// either direction. Discard the old representation on this fork.
		delete(out.streamed, p)
		head, e := r.ReadString('\n')
		fields := strings.Fields(head)
		if e != nil || len(fields) != 3 || fields[0] != entry.oid || fields[1] != "blob" {
			return fileSet{}, errors.New("unexpected Git object")
		}
		size, e := strconv.ParseInt(fields[2], 10, 64)
		if e != nil || size < 0 {
			return fileSet{}, errors.New("invalid Git object size")
		}
		switch {
		case opts.excluded(cfg, p):
			// Keep the stream aligned without retaining excluded bytes.
			delete(out.files, p)
			if _, err := io.CopyN(io.Discard, r, size); err != nil {
				return fileSet{}, errors.New("truncated Git object")
			}
		case opts.StreamAttachmentsAt > 0 && size >= opts.StreamAttachmentsAt && cfg.pureAttachment(p):
			sum, n, err := streamDigest(io.LimitReader(r, size))
			if err != nil || n != size {
				return fileSet{}, errors.New("truncated Git object")
			}
			out.deferFile(p, attachment{sum: sum, size: n, dir: g.dir, oid: entry.oid})
		case size >= int64(len(fileBuffer{})):
			out.files[p], e = readContent(r, size, prior.files[p])
			if e != nil {
				return fileSet{}, errors.New("truncated Git object")
			}
		default:
			if int64(cap(buf)) < size {
				buf = make([]byte, size)
			}
			b := buf[:size]
			if _, e = io.ReadFull(r, b); e != nil {
				return fileSet{}, errors.New("truncated Git object")
			}
			if old, ok := prior.files[p]; ok && old != nil && bytes.Equal(old, b) {
				out.files[p] = old
			} else {
				out.files[p] = bytes.Clone(b)
			}
		}
		if sep, e := r.ReadByte(); e != nil || sep != '\n' {
			return fileSet{}, errors.New("unterminated Git object")
		}
		if p == configName && (opts.StreamAttachmentsAt > 0 || len(opts.ExcludeAttachments) != 0) {
			cfg, e = config(out.files[p])
			if e != nil {
				// Retain the complete bytes for configuration repair.
				opts = OpenOptions{}
			}
		}
	}
	return out, nil
}

// Review is a bounded, file-level summary of the entire managed workspace.
// HasMore reports whether the file list exceeds the default Diff page size.
// Use Diff.HasMore and Diff.Next to page through actual files AND objects.
type Review struct {
	Token    string `json:"token"`
	Added    int    `json:"added"`
	Modified int    `json:"modified"`
	Deleted  int    `json:"deleted"`
	HasMore  bool   `json:"hasMore"`
}

func reviewReady(i *index, s GitState) error {
	switch {
	case !s.Repository:
		return errors.New("initialize a dedicated project repository with init first")
	case s.External:
		return errors.New("Git HEAD/branch differs from formal baseline; review native changes and return to the formal main branch before committing")
	case len(s.Staged) > 0:
		return errors.New("existing Git staging area preserved; reconcile staged files before committing")
	case s.InProgress != "":
		return errors.New("native Git operation in progress")
	case len(i.bad) > 0:
		return errors.New("resolve structural errors reported by status before committing")
	}
	return nil
}

// Keep the original token format. It binds the full contents, including
// unchanged paths, the branch and the formal base, never just the counters.
func reviewToken(i *index, s GitState) string {
	return digest(encoded([]any{"docdb-review-1", s.Branch, s.Base, s.Head, s.Version, i.fingerprint}))
}

func reviewOf(i *index, s GitState, base fileSet) (Review, error) {
	var r Review
	if err := reviewReady(i, s); err != nil {
		return r, err
	}
	visitFileChanges(base, i.contents(), func(_, change string) {
		switch change {
		case "added":
			r.Added++
		case "modified":
			r.Modified++
		case "deleted":
			r.Deleted++
		}
	})
	total := r.Added + r.Modified + r.Deleted
	if total == 0 {
		return r, errors.New("no changes since formal baseline")
	}
	r.Token = reviewToken(i, s)
	r.HasMore = total > defaultDiffLimit
	return r, nil
}

// Review refreshes from disk. Use the token with DiffOptions.ReviewToken to
// inspect changes, then pass it to Commit after an application-level review.
func (d *DB) Review() (Review, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if e := d.reload(false); e != nil {
		return Review{}, e
	}
	g := repository{dir: d.dir}
	s, e := g.state()
	if e != nil {
		return Review{}, e
	}
	base, e := g.readTree(s.Base, d.view.files, d.options)
	if e != nil {
		return Review{}, e
	}
	return reviewOf(d.view, s, base)
}

type CommitResult struct {
	Version
	Warning string `json:"warning,omitempty"`
}

func (d *DB) Commit(token, message string) (CommitResult, error) {
	return d.CommitInSession("", token, message)
}

// CommitInSession holds the project lock from session validation through completion.
func (d *DB) CommitInSession(session string, token, message string) (CommitResult, error) {
	w, e := d.acquireWriter(session)
	if e != nil {
		return CommitResult{}, e
	}
	defer w.Close()
	return w.Commit(token, message)
}
func (w *Writer) Commit(token, message string) (CommitResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var result CommitResult
	if w.lock == nil {
		return result, errors.New("writer already closed")
	}
	if token == "" || strings.TrimSpace(message) == "" {
		return result, errors.New("both review token and message are required")
	}
	d := w.db
	d.mu.Lock()
	defer d.mu.Unlock()
	if e := d.reload(false); e != nil {
		return result, e
	}
	g := repository{dir: d.dir}
	has, e := gitDir(g.dir)
	if e != nil {
		return result, e
	}
	if !has {
		return result, errors.New("missing repository")
	}
	// Hold Git's index lock from validation until the candidate index is installed.
	// No git add, reset, checkout or shell expansion is used.
	lockPath := filepath.Join(d.dir, ".git", "index.lock")
	lock, e := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return result, fmt.Errorf("Git index busy: %w", e)
	}
	release := true
	defer func() {
		lock.Close()
		if release {
			_ = os.Remove(lockPath)
		}
	}()
	s, e := g.state()
	if e != nil {
		return result, e
	}
	base, e := g.readTree(s.Base, d.view.files, d.options)
	if e != nil {
		return result, e
	}
	review, e := reviewOf(d.view, s, base)
	if e != nil {
		return result, e
	}
	if token != review.Token {
		return result, fmt.Errorf("%w: review invalidated", ErrConflict)
	}
	candidate := repository{dir: d.dir, tempIndex: filepath.Join(d.dir, ".git", "docdb-tmp-"+uniqueID())}
	defer os.Remove(candidate.tempIndex)
	tree, e := candidate.tree(d.view.files)
	if e != nil {
		return result, e
	}
	args := []string{"commit-tree", tree}
	if s.Base != "" {
		args = append(args, "-p", s.Base)
	}
	b, e := g.run([]byte(message+"\n"), args...)
	if e != nil {
		return result, e
	}
	id := strings.TrimSpace(string(b))
	// The proposed tree must byte-for-byte match the reviewed content.
	content, e := g.readTree(id, d.view.files, d.options)
	if e != nil {
		return result, e
	}
	if delta := fileChanges(d.view.contents(), content); len(delta) > 0 {
		return result, fmt.Errorf("%w: candidate differs at %s", ErrConflict, delta[0])
	}
	tmp, e := os.Open(candidate.tempIndex)
	if e != nil {
		return result, e
	}
	_, e = io.Copy(lock, tmp)
	tmp.Close()
	if e != nil {
		return result, e
	}
	if e = lock.Sync(); e != nil {
		return result, e
	}
	if e = lock.Close(); e != nil {
		return result, e
	}
	if e = d.inject("before-publish"); e != nil {
		return result, e
	}
	reviewed := d.view.fingerprint
	if e = d.verifyDisk(d.view); e != nil {
		return result, e
	}
	current, e := g.state()
	if e != nil {
		return result, e
	}
	check, e := reviewOf(d.view, current, base)
	if e != nil {
		return result, e
	}
	if check.Token != review.Token {
		return result, ErrConflict
	}
	// Compare the branch tip and create the formal tag in one transaction.
	previous := s.Head
	if previous == "" {
		previous = strings.Repeat("0", len(id))
	}
	num := strconv.Itoa(len(s.versions) + 1)
	transaction := fmt.Sprintf("start\nupdate %s %s %s\ncreate %s%s %s\nprepare\ncommit\n", s.Branch, id, previous, tagPrefix, num, id)
	if _, e = g.run([]byte(transaction), "update-ref", "--no-deref", "--stdin"); e != nil {
		return result, e
	}
	result.Version = Version{"v" + num, id}
	if e = os.Rename(lockPath, filepath.Join(d.dir, ".git", "index")); e != nil {
		release = false
		result.Warning = "committed; candidate index retained at .git/index.lock: " + e.Error()
	} else {
		release = false
	}
	if e = d.reload(false); e != nil {
		result.Warning += " committed; refresh required: " + e.Error()
	} else if d.view.fingerprint != reviewed {
		result.Warning += " further working changes remain"
	}
	return result, nil
}

// Use a separate Git index containing precisely the managed file list. Paths
// are sent one per line (control characters are rejected by validPath).
func (g repository) tree(f files) (string, error) {
	var input bytes.Buffer
	names := keys(f)
	for _, p := range names {
		if !validManagedPath(p) {
			return "", fmt.Errorf("unsafe path %q", p)
		}
		// Prefix ./ so a leading quote in a filename cannot trigger Git's C quoting.
		fmt.Fprintln(&input, "./"+p)
	}
	b, e := g.run(input.Bytes(), "hash-object", "-w", "--no-filters", "--stdin-paths")
	if e != nil {
		return "", e
	}
	hashes := strings.Fields(string(b))
	if len(hashes) != len(names) {
		return "", errors.New("incomplete Git hash list")
	}
	input.Reset()
	for j, p := range names {
		fmt.Fprintf(&input, "100644 %s\t%s%c", hashes[j], p, 0)
	}
	if _, e = g.run(input.Bytes(), "update-index", "-z", "--index-info"); e != nil {
		return "", e
	}
	return g.line("write-tree")
}

func (d *DB) Versions() ([]Version, error) {
	s, e := (repository{dir: d.dir}).formalState()
	if e != nil {
		return nil, e
	}
	return slices.Clone(s.versions), nil
}
func (d *DB) at(s GitState, name string) (*index, error) {
	return d.atSharing(s, name, nil)
}
func (d *DB) atSharing(s GitState, name string, prior *index) (*index, error) {
	id, e := s.resolve(name)
	if e != nil {
		return nil, e
	}
	if id == "work" {
		return d.snapshot()
	}
	var baseline files
	if prior != nil {
		baseline = prior.files
	}
	f, e := (repository{dir: d.dir}).readTree(id, baseline, d.options)
	if e != nil {
		return nil, e
	}
	idx, err := buildIndex(f, prior, nil)
	// A diff or restore preview can reuse the live index when the worktree
	// equals a formal version. Never relabel that shared worktree as history.
	if err == nil && idx != prior {
		// The empty selector is a formal baseline, not the working tree.
		if name == "" || name == "base" {
			name = s.Version
			if name == "" {
				name = "base"
			}
		}
		idx.snapshotName = name
	}
	return idx, err
}

// At constructs a reader using the historical configuration and schemas.
func (d *DB) At(version string, scopes ...string) (*Reader, error) {
	s, e := (repository{dir: d.dir}).formalState()
	if e != nil {
		return nil, e
	}
	i, e := d.at(s, version)
	if e != nil {
		return nil, e
	}
	return reader(i, nil, false, scopes), nil
}

// WorktreeAt returns a trusted, read-only view for host policy evaluation.
// It has no owning DB and can never serve as a base for a write.
func (d *DB) WorktreeAt(version string) (*Worktree, error) {
	s, err := (repository{dir: d.dir}).formalState()
	if err != nil {
		return nil, err
	}
	i, err := d.at(s, version)
	if err != nil {
		return nil, err
	}
	return &Worktree{i: i}, nil
}
func (d *DB) AdminAt(version string) (*Reader, error) {
	s, e := (repository{dir: d.dir}).formalState()
	if e != nil {
		return nil, e
	}
	i, e := d.at(s, version)
	if e != nil {
		return nil, e
	}
	return reader(i, nil, true, nil), nil
}
