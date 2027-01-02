package studio

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"story.studio/headless/third_party/docdb"
	"strings"
)

// A saved change points to an immutable DocDB evidence document. There is
// no second editable copy of a work, nor a separate mutable database index.
// A formal DocDB version may include many headless saves.
const pointer = "studio/meta/project.json"
const dbVersion = 6
const engine = "docdb/0.5.0"

type projectHead struct {
	Format int    `json:"format"`
	UID    string `json:"uid"`
	Title  string `json:"title"`
	Seq    int    `json:"seq"`
	Head   string `json:"head"`
}
type change struct {
	ID       string `json:"id"`
	Space    string `json:"space"`
	Action   string `json:"action"`
	Before   int    `json:"before"`
	After    int    `json:"after"`
	Kind     string `json:"kind,omitempty"`
	Root     string `json:"root,omitempty"`
	Parent   string `json:"parent,omitempty"`
	Path     string `json:"path,omitempty"`
	Evidence string `json:"evidence,omitempty"`
}
type proposal struct {
	ID      string `json:"id"`
	Request M      `json:"request"`
	// A rebind can update references on shots that have no explicit edit.
	UpdatedShots []string `json:"updatedShots,omitempty"`
}
type released struct {
	ID       string `json:"id"`
	Content  string `json:"content"`
	Manifest M      `json:"manifest"`
}
type event struct {
	Finalization *finalization     `json:"finalization,omitempty"`
	Parent       string            `json:"parent"`
	Seq          int               `json:"seq"`
	Actor        string            `json:"actor"`
	Op           string            `json:"op"`
	Time         string            `json:"time"`
	RequestID    string            `json:"requestId"`
	Digest       string            `json:"digest"`
	Receipt      M                 `json:"receipt"`
	Reason       string            `json:"reason,omitempty"`
	Changes      []change          `json:"changes"`
	Files        []fileState       `json:"files"`
	Originals    map[string]string `json:"originals,omitempty"`
	Proposal     *proposal         `json:"proposal,omitempty"`
	Release      *released         `json:"release,omitempty"`
}
type revision struct {
	seq int
	change
}

// ledger is derived from the immutable event chain, never written as an index.
type ledger struct {
	formals     map[string][]*event
	events      []*event
	byRequest   map[string]*event
	versions    map[string][]revision
	order       []string
	paths       map[string]fileState
	proposals   map[string]*event
	resolutions map[string]*event
	releases    map[string]*released
	originals   map[string]string
	// Per-role candidates in upload order, derived from immutable creations.
	mediaCandidates map[string][]string
}

func newLedger() *ledger {
	return &ledger{formals: map[string][]*event{}, events: []*event{nil}, byRequest: map[string]*event{}, versions: map[string][]revision{},
		paths: map[string]fileState{}, proposals: map[string]*event{}, resolutions: map[string]*event{},
		releases: map[string]*released{}, originals: map[string]string{}, mediaCandidates: map[string][]string{}}
}
func (l *ledger) add(e *event) {
	checkArchive(e.Seq == len(l.events) && e.RequestID != "" && l.byRequest[e.RequestID] == nil, "bad event sequence or duplicate receipt")
	checkArchive((e.Finalization != nil) == (e.Op == "finalize"), "inconsistent finalization event")
	if e.Finalization != nil {
		l.addFormal(e)
	}
	l.events = append(l.events, e)
	l.byRequest[e.RequestID] = e
	for _, c := range e.Changes {
		checkArchive((c.Action == "finalize") == (e.Finalization != nil), "invalid formal change")
		if c.After > 0 {
			list := l.versions[c.ID]
			checkArchive(c.Before == len(list) && c.After == len(list)+1 && validDigest(c.Evidence) && c.Path != "" && c.ID != "", "invalid object revision")
			if c.Before == 0 {
				l.order = append(l.order, c.ID)
			}
			if c.Kind == mediaCandidate {
				checkArchive(c.Before == 0 && strings.HasPrefix(c.ID, candidatePrefix), "invalid media candidate revision")
				prefix := c.ID[:strings.LastIndexByte(c.ID, '/')+1]
				l.mediaCandidates[prefix] = append(l.mediaCandidates[prefix], c.ID)
			}
			l.versions[c.ID] = append(list, revision{e.Seq, c})
		}
		if c.Action == "adopt" || c.Action == "reject" {
			l.resolutions[c.ID] = e
		}
	}
	for _, f := range e.Files {
		l.paths[f.Path] = f
	}
	if p := e.Proposal; p != nil {
		l.proposals[p.ID] = e
	}
	if r := e.Release; r != nil {
		l.releases[r.ID] = r
	}
	for k, v := range e.Originals {
		l.originals[k] = v
	}
}
func checkArchive(ok bool, detail string) {
	if !ok {
		fail("CORRUPT_ARCHIVE", detail)
	}
}
func sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func hash(b []byte) string {
	if b == nil {
		return ""
	}
	return sum(b)
}
func disk(root *os.Root, name string) []byte {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	must(err)
	ensure(info.Mode().IsRegular(), "expected a regular file: "+name)
	b, e := root.ReadFile(name)
	must(e)
	return b
}
func replaceFile(r *os.Root, p string, b []byte, old string) {
	ensure(fs.ValidPath(p), "invalid path")
	must(r.MkdirAll(filepath.Dir(p), 0700))
	tmp := p + ".tmp-" + id()
	f, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(e)
	defer func() { f.Close(); _ = r.Remove(tmp) }()
	_, e = f.Write(b)
	must(e)
	must(f.Sync())
	must(f.Close())
	if hash(disk(r, p)) != old {
		fail("FILE_CONFLICT", p)
	}
	must(r.Rename(tmp, p))
}
func validDigest(h string) bool { return len(h) == 64 && strings.Trim(h, "0123456789abcdef") == "" }
func journalPath(h string) string {
	checkArchive(validDigest(h), "invalid event address")
	return "studio/meta/events/" + h + ".json"
}
func evidencePath(h string) string {
	checkArchive(validDigest(h), "invalid evidence address")
	return ".docdb/snapshots/" + h + ".json"
}
func pretty(v any) []byte { b, e := json.MarshalIndent(v, "", "  "); must(e); return append(b, '\n') }

func parseProjectHead(raw []byte) projectHead {
	var h projectHead
	checkArchive(json.Unmarshal(raw, &h) == nil && h.Format > 0, "missing or invalid project metadata")
	if h.Format != dbVersion {
		fail("UNSUPPORTED_FORMAT", fmt.Sprintf("project format %d is unsupported; this build requires %d. Use a new project directory", h.Format, dbVersion))
	}
	checkArchive(h.UID != "" && h.Title != "" && h.Seq >= 0, "invalid project metadata")
	return h
}

func (s *session) load() {
	s.loadAfter(nil, "")
}

// A cached ledger is exclusively owned by the caller. Only extend it at
// the exact same chain head and sequence. Even on a hit, verify each old
// event and evidence digest against this scan, including orphan checks.
func (s *session) loadAfter(prior *ledger, priorHead string) {
	rawHead, readErr := s.view.Read(pointer)
	checkArchive(readErr == nil, "missing project metadata")
	h := parseProjectHead(rawHead)
	checkArchive(h.Seq <= len(s.actual), "invalid project sequence")
	s.uid, s.title, s.head, s.at, s.seq = h.UID, h.Title, h.Head, h.Seq, h.Seq
	s.log = nil
	var suffix []*event
	key := h.Head
	for j := h.Seq; j > 0; j-- {
		p := journalPath(key)
		if s.actual[p] != key {
			fail("CORRUPT_ARCHIVE", "missing or modified save record "+p)
		}
		if prior != nil && j == len(prior.events)-1 && key == priorHead {
			s.log = prior
		}
		if s.log != nil {
			key = s.log.events[j].Parent
			continue
		}
		var e event
		rawEvent, readErr := s.view.Read(p)
		checkArchive(readErr == nil && decodeNumbers(rawEvent, &e) == nil && e.Seq == j, "unreadable save record "+p)
		suffix = append(suffix, &e)
		key = e.Parent
	}
	checkArchive(key == "", "broken event chain")
	if s.log == nil {
		s.log = newLedger()
	}
	for j := len(suffix) - 1; j >= 0; j-- {
		s.log.add(suffix[j])
	}
	// A syntactically valid but older pointer must not make later saves
	// disappear from the catalog. Only this chain owns the archive namespace.
	records := 0
	for p := range s.actual {
		if strings.HasPrefix(p, "studio/meta/") && p != pointer {
			records++
		}
		if strings.HasPrefix(p, "studio/files/") {
			checkArchive(s.log.paths[p].Now == s.actual[p], "unrecognized or changed attachment record "+p)
		}
	}
	checkArchive(records == h.Seq, "orphan save record or unexpected metadata; verify the project pointer")
	for _, items := range s.log.versions {
		for _, entry := range items {
			if s.actual[evidencePath(entry.Evidence)] != entry.Evidence {
				fail("CORRUPT_ARCHIVE", "missing or modified evidence for "+entry.ID)
			}
		}
	}
	s.reset()
}
func (s *session) reset() {
	s.event = event{Parent: s.head, Seq: s.at + 1}
	s.n = 0
	s.staged = map[string]*Object{}
	// An upload may stage original bytes before publish adds the records,
	// evidence and event to this same conditional batch.
	s.writes = map[string]docdb.FileWrite{}
	s.proposedSummary = nil
	s.schemas = typeSchemas{}
	s.inputs = map[string]string{}
}
func (s *session) change(obj, space, action string, prev, next int) {
	s.n++
	s.event.Changes = append(s.event.Changes, change{ID: obj, Space: space, Action: action, Before: prev, After: next})
}

// A trial may deliberately start from an older base. All consumers of the
// proposed revision (including later edits) still see the same staged view.
func (s *session) stage(o *Object) {
	ensure(s.staged[o.ID] == nil, "duplicate target")
	o.Version++
	o.Commit = s.seq
	s.staged[o.ID] = o
}

func (s *session) save(o *Object, action string) {
	prev := o.Version
	ensure(len(s.log.versions[o.ID]) == prev, "duplicate target or revision")
	s.stage(o)
	s.change(o.ID, o.space(), action, prev, o.Version)
	c := &s.event.Changes[len(s.event.Changes)-1]
	c.Kind, c.Root, c.Parent = o.Kind, o.Root, o.Parent
}
func (s *session) revision(id string, at, ver int) *revision {
	items := s.log.versions[id]
	if ver == 0 {
		ver = sort.Search(len(items), func(j int) bool { return items[j].seq > at })
	}
	if ver < 1 || ver > len(items) || items[ver-1].seq > at {
		return nil
	}
	return &items[ver-1]
}
func (s *session) find(target string, at, version int) *Object {
	if o := s.staged[target]; o != nil && o.Commit <= at && (version == 0 || o.Version == version) {
		return as[*Object](o)
	}
	entry := s.revision(target, at, version)
	if entry == nil {
		return nil
	}
	// Unreviewed external bytes must never silently replace the approved
	// view used by checkout, export or the public HTTP endpoints.
	if entry.After == len(s.log.versions[target]) && s.actual[entry.Path] == s.log.paths[entry.Path].Now {
		if doc, err := s.reader.Get(target); err == nil && str(doc, "path") == entry.Path {
			return unpack(doc["data"].(M), entry)
		}
	}
	var snap struct {
		Target string `json:"target"`
		Data   M      `json:"data"`
	}
	rawEvidence, readErr := s.view.ReadEvidence(entry.Evidence)
	checkArchive(readErr == nil && decodeNumbers(rawEvidence, &snap) == nil && snap.Target == target, "invalid evidence for "+target)
	return unpack(snap.Data, entry)
}
func (s *session) get(target string, at int) *Object {
	o := s.find(target, at, 0)
	if o == nil {
		fail("NOT_FOUND", target)
	}
	return o
}
func unpack(m M, entry *revision) *Object {
	switch entry.Kind {
	case "type", "asset":
		m["fields"] = M{"data": m["data"]}
	case "note", "comment":
		m["fields"] = M{"text": m["text"]}
	}
	o := as[*Object](m)
	checkArchive(o != nil && o.ID == entry.ID && o.Version == entry.After && o.Commit == entry.seq && o.Kind == entry.Kind && o.Parent == entry.Parent && o.Root == entry.Root && o.space() == entry.Space, "unexpected object: "+entry.ID)
	return o
}
func (s *session) proposalState(id string, at int) string {
	p := s.log.proposals[id]
	if p == nil || p.Seq > at {
		fail("NOT_FOUND", "unknown candidate ID at this save, use the candidate value returned by submit", id)
	}
	if e := s.log.resolutions[id]; e != nil && e.Seq <= at {
		return e.Op
	}
	return "open"
}
func (s *session) put(path string, b []byte) {
	rev := s.actual[path]
	if rev == "" {
		rev = "absent"
	}
	ensure(s.writes[path].IfMatch == "", "duplicate file in batch: "+path)
	s.writes[path] = docdb.FileWrite{IfMatch: rev, Data: b}
}
func (s *session) encodeEvent() {
	b := pretty(s.event)
	key := sum(b)
	p := journalPath(key)
	checkArchive(s.actual[p] == "", "record already exists")
	s.put(p, b)
	s.put(pointer, pretty(projectHead{dbVersion, s.uid, s.title, s.seq, key}))
}
