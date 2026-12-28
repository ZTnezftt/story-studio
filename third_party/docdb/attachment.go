package docdb

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// OpenOptions controls how a writable DB retains attachment bytes.
// Zero values preserve Open's fully in-memory snapshots.
type OpenOptions struct {
	// StreamAttachmentsAt hashes pure attachments at least this many bytes
	// long without retaining their contents. Worktree.Read reopens these
	// files and returns ErrConflict if the scanned bytes are unavailable.
	// A non-positive value disables streaming. Documents, schemas and
	// evidence are always retained regardless of matching attachment globs.
	StreamAttachmentsAt int64
	// ExcludeAttachments lists exact host-local paths, never patterns. Only
	// regular, attachment-only files qualify. Collections, schemas, evidence
	// and the project config cannot be excluded. Applies to this DB handle.
	ExcludeAttachments []string
}

func (o OpenOptions) excluded(c Config, p string) bool {
	return slices.Contains(o.ExcludeAttachments, p) && c.pureAttachment(p)
}

func (c Config) pureAttachment(p string) bool {
	return p != configName && !strings.HasPrefix(p, snapshotDir) &&
		c.attachment(p) && !c.compile().schemas[p] && len(c.collections(p)) == 0
}

// A streamed path is still present in files, with nil bytes. Only membership
// in streamed distinguishes it from an ordinary empty file. The origin is
// part of snapshot identity, not content identity: a historical view must
// never end up reopening a mutable worktree path.
type fileSet struct {
	files
	streamed map[string]attachment
}

type attachment struct {
	sum      [32]byte
	size     int64
	dir, oid string
}

func (i *index) contents() fileSet { return fileSet{i.files, i.streamed} }

func (s *fileSet) deferFile(p string, a attachment) {
	if s.streamed == nil {
		s.streamed = make(map[string]attachment)
	}
	s.streamed[p] = a
	s.files[p] = nil
}

func streamDigest(src io.Reader) ([32]byte, int64, error) {
	buf := fileBuffers.Get().(*fileBuffer)
	defer fileBuffers.Put(buf)
	h := sha256.New()
	// Hide File.WriteTo so CopyBuffer uses the pooled buffer.
	n, err := io.CopyBuffer(h, struct{ io.Reader }{src}, buf[:])
	return [32]byte(h.Sum(nil)), n, err
}

func (a attachment) matches(b []byte) bool {
	return a.size == int64(len(b)) && a.sum == sha256.Sum256(b)
}

func (s fileSet) sameAt(p string, other fileSet) bool {
	x, y := s.files[p], other.files[p]
	left, l := s.streamed[p]
	right, r := other.streamed[p]
	switch {
	case l && r:
		return left.size == right.size && left.sum == right.sum
	case l:
		return left.matches(y)
	case r:
		return right.matches(x)
	default:
		return bytes.Equal(x, y)
	}
}

// copyTo is only used with a private buffer or an unpublished journal
// file. No bytes are returned or installed before the digest matches.
func (a attachment) copyTo(p string, dst io.Writer) error {
	h := sha256.New()
	w := io.MultiWriter(dst, h)
	if a.oid != "" {
		cmd := (repository{dir: a.dir}).command(nil, "cat-file", "blob", a.oid)
		cmd.Stdout = w
		if err := cmd.Run(); err != nil {
			return err
		}
	} else {
		r, err := os.OpenRoot(a.dir)
		if err != nil {
			return err
		}
		defer r.Close()
		if err = checkComponents(r, p); err != nil {
			return err
		}
		f, err := r.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() != a.size {
			return ErrConflict
		}
		buf := fileBuffers.Get().(*fileBuffer)
		defer fileBuffers.Put(buf)
		n, err := io.CopyBuffer(w, io.LimitReader(f, a.size), buf[:])
		if err != nil {
			return err
		}
		var extra [1]byte
		if count, err := f.Read(extra[:]); n != a.size || count != 0 || err != io.EOF {
			return ErrConflict
		}
	}
	if [32]byte(h.Sum(nil)) != a.sum {
		return ErrConflict
	}
	return nil
}

func (s fileSet) read(p string) ([]byte, error) {
	raw, ok := s.files[p]
	if !ok {
		return nil, ErrNotFound
	}
	a, stream := s.streamed[p]
	if !stream {
		return bytes.Clone(raw), nil
	}
	if int64(int(a.size)) != a.size {
		return nil, fmt.Errorf("attachment too large to read into memory: %s", p)
	}
	var data bytes.Buffer
	data.Grow(int(a.size))
	if err := a.copyTo(p, &data); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrConflict, p, err)
	}
	return data.Bytes(), nil
}

// Fork both tables, even when the original has no remaining deferred
// files. Adding a historical blob to a preview must never mutate the base.
func (i *index) fork() fileSet {
	return i.contents().fork()
}

func (s fileSet) fork() fileSet {
	return fileSet{maps.Clone(s.files), maps.Clone(s.streamed)}
}

func (s fileSet) replace(p string, b []byte) {
	delete(s.streamed, p)
	s.files[p] = b
}
