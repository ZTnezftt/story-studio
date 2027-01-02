// Package studio implements the local project API shared by clients.
package studio

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"story.studio/headless/third_party/docdb"
)

type M = map[string]any
type Store struct {
	dir string
	mu  sync.Mutex
	db  *docdb.DB
	// Exact fingerprint hits skip replay. After a change a matching prefix
	// may be extended only after rechecking the archive against the new scan.
	cacheFP  string
	cacheLog *ledger
	// cacheActual is the Revisions map for cacheFP. Sessions only read
	// actual, never mutate it, so it can be shared across requests.
	cacheActual map[string]string
	cacheUID    string
	cacheName   string
	cacheHead   string
	cacheSeq    int
	queries     queryCache
}

func Open(dir string) *Store { return &Store{dir: dir} }
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.db = nil
	s.cacheFP = ""
	s.cacheLog = nil
	s.cacheActual = nil
	s.queries = queryCache{}
}

type session struct {
	schemas                        typeSchemas
	pendingFormal                  map[string]bool
	root                           *os.Root
	db                             *docdb.DB
	view                           *docdb.Worktree
	reader                         *docdb.Reader
	actual                         map[string]string
	log                            *ledger
	event                          event
	staged                         map[string]*Object
	proposedSummary                M
	writes                         map[string]docdb.FileWrite
	inputs                         map[string]string
	token, uid, title, actor, head string
	seq, at, n                     int
}

type Failure struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// A failed assertion discards the in-memory request before publication.
func failAt(code, path, msg string) {
	panic(Failure{Code: code, Path: path, Message: msg})
}
func fail(code, msg string, detail ...any) {
	f := Failure{Code: code, Message: msg}
	if len(detail) > 0 {
		f.Details = detail[0]
	}
	panic(f)
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func ensure(ok bool, msg string) {
	if !ok {
		fail("INVALID_REQUEST", msg)
	}
}
func id() string {
	var v [12]byte
	_, err := rand.Read(v[:])
	must(err)
	return hex.EncodeToString(v[:])
}
func enc(v any) string { b, e := json.Marshal(v); must(e); return string(b) }

// Untyped asset properties must survive edits, event replay and evidence
// reconstruction exactly. Converting integers through float64 can silently
// change a saved value and its subsequent aggregation.
func decodeNumbers(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(v); err != nil {
		return err
	}
	if len(bytes.Trim(raw[d.InputOffset():], " \n\r\t")) != 0 {
		return errors.New("extra data after JSON value")
	}
	return nil
}
func decode(raw string, v any) { must(decodeNumbers([]byte(raw), v)) }
func as[T any](v any) T {
	var t T
	if e := decodeNumbers([]byte(enc(v)), &t); e != nil {
		fail("INVALID_REQUEST", e.Error())
	}
	return t
}
func str(m M, k string) string { v, _ := m[k].(string); return v }
func integer(m M, k string) int {
	if v, ok := m[k]; ok {
		var n int
		ensure(json.Unmarshal([]byte(enc(v)), &n) == nil, k+" must be an integer")
		return n
	}
	return 0
}
func need(m M, k string) string {
	v := str(m, k)
	ensure(strings.TrimSpace(v) != "", "missing "+k)
	return v
}
func isConflict(err error) bool {
	return errors.Is(err, docdb.ErrConflict) || errors.Is(err, docdb.ErrBusy)
}
func errorReply(v any) M {
	var f Failure
	switch e := v.(type) {
	case *docdb.RequestError:
		return M{"api": 1, "ok": false, "error": e}
	case Failure:
		f = e
	case error:
		code := "STORAGE_ERROR"
		switch {
		case errors.Is(e, docdb.ErrBusy):
			code = "PROJECT_LOCKED"
		case errors.Is(e, docdb.ErrSession):
			code = "SESSION_INVALID"
		case errors.Is(e, docdb.ErrPending):
			code = "RECOVERY_REQUIRED"
		case errors.Is(e, docdb.ErrNotFound):
			code = "NOT_FOUND"
		case errors.Is(e, docdb.ErrConflict):
			code = "VERSION_CONFLICT"
		case errors.Is(e, docdb.ErrInvalidCursor):
			code = "CURSOR_INVALID"
		}
		f = Failure{Code: code, Message: e.Error()}
	default:
		f = Failure{Code: "INTERNAL", Message: fmt.Sprint(e)}
	}
	return M{"api": 1, "ok": false, "error": f}
}

// Keep large media and exports out of every request's in-memory snapshot.
// Worktree.Read verifies them against the scanned digest on demand.
func (st *Store) openDB() (*docdb.DB, error) {
	// Keep Finder metadata outside the managed view (including diff, backup
	// and review) without weakening the ledger's exact record count.
	return docdb.OpenWithOptions(st.dir, docdb.OpenOptions{
		StreamAttachmentsAt: 1 << 20,
		ExcludeAttachments:  []string{"studio/meta/.DS_Store", "studio/meta/events/.DS_Store"},
	})
}

func (st *Store) init(title string) {
	must(os.MkdirAll(st.dir, 0755))
	entries, e := os.ReadDir(st.dir)
	must(e)
	for _, f := range entries {
		if f.Name() != ".DS_Store" {
			fail("EXISTS", "init requires an empty project directory")
		}
	}
	root, e := os.OpenRoot(st.dir)
	must(e)
	defer root.Close()
	// Exclusive create protects concurrent init attempts. No existing work is
	// staged, touched, or upgraded in place.
	f, e := root.OpenFile("docdb.json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if os.IsExist(e) {
		fail("EXISTS", "project already initialized")
	}
	must(e)
	defer f.Close()
	_, e = f.Write(pretty(config()))
	must(e)
	must(f.Sync())
	must(f.Close())
	must(docdb.Init(st.dir))
	info, e := docdb.AcquireSession(st.dir, docdb.SessionOptions{TTLSeconds: 30})
	must(e)
	defer func() { _ = docdb.ReleaseSession(st.dir, info.SessionToken) }()
	st.db, e = st.openDB()
	must(e)
	view, e := st.db.Worktree()
	must(e)
	header := projectHead{Format: dbVersion, UID: id(), Title: title}
	_, e = st.db.SaveFilesInSession(info.SessionToken, view, docdb.FileBatch{Files: map[string]docdb.FileWrite{pointer: {IfMatch: "absent", Data: pretty(header)}}})
	must(e)
}
func requireStudioConfig(raw []byte) {
	if !bytes.Equal(raw, pretty(config())) {
		fail("UNSUPPORTED_CONFIG", "unexpected StoryStudio collection config; use a new project directory")
	}
}

func (st *Store) session(root *os.Root, key string) *session {
	var err error
	if st.db == nil {
		st.db, err = st.openDB()
	} else {
		err = st.db.RefreshCached()
	}
	must(err)
	view, err := st.db.Worktree()
	must(err)
	s := &session{db: st.db, root: root, view: view, reader: view.Admin(), token: key}
	fp := view.Fingerprint()
	if st.cacheLog != nil && st.cacheFP == fp {
		// The fingerprint covers docdb.json bytes, so a hit also proves
		// the config is the one already validated for this cache.
		s.actual = st.cacheActual
		s.log, s.uid, s.title, s.head, s.at, s.seq = st.cacheLog, st.cacheUID, st.cacheName, st.cacheHead, st.cacheSeq, st.cacheSeq
		s.reset()
	} else {
		cfg, err := view.Read("docdb.json")
		must(err)
		requireStudioConfig(cfg)
		s.actual = view.Revisions()
		// Run holds st.mu. Detach before appending so a failed check can
		// never publish a partially updated ledger under the old fingerprint.
		prior := st.cacheLog
		st.cacheLog = nil
		st.queries = queryCache{}
		s.loadAfter(prior, st.cacheHead)
		st.cacheFP, st.cacheLog, st.cacheActual, st.cacheUID, st.cacheName, st.cacheHead, st.cacheSeq = fp, s.log, s.actual, s.uid, s.title, s.head, s.seq
	}
	return s
}
func reply(seq int, data M) M { return M{"api": 1, "ok": true, "commit": seq, "data": data} }

// Each request uses one immutable DocDB scan. All mutations are prepared in
// memory then submitted in one conditional, crash-recoverable file batch.
func (st *Store) Run(r M) M { return st.run(r, false) }

func (st *Store) run(r M, public bool) (result M) {
	st.mu.Lock()
	defer st.mu.Unlock()
	defer func() {
		if v := recover(); v != nil {
			// save translates ops to edits without changing their order.
			if f, ok := v.(Failure); ok && r["op"] == "save" && strings.HasPrefix(f.Path, "/edits/") {
				f.Path = "/ops/" + strings.TrimPrefix(f.Path, "/edits/")
				v = f
			}
			result = errorReply(v)
		}
	}()
	if _, ok := r["api"]; ok {
		ensure(integer(r, "api") == 1, "unsupported api")
	}
	r = maps.Clone(r)
	key := str(r, "session")
	delete(r, "session")
	op := need(r, "op")
	logical := languageOperation(r)
	if logical {
		for _, k := range []string{"actor", "requestId"} {
			if _, provided := r[k]; provided {
				need(r, k)
			}
		}
	} else {
		checkOptions(op, r)
	}
	if _, ok := r["formalVersion"]; ok && !logical {
		switch op {
		case "read", "checkout", "catalog", "history", "restore", "refs", "shot-context", "export", "release":
			ensure(integer(r, "formalVersion") > 0 && r["at"] == nil && r["version"] == nil, "choose only formalVersion, version or at")
		default:
			fail("INVALID_REQUEST", "formalVersion unsupported for "+op)
		}
	}
	if op == "schema" {
		return M{"api": 1, "ok": true, "data": schemaDoc(need(r, "format"))}
	}
	// Never initialize DocDB inside a legacy project or let either store
	// become an accidental second source of truth for the other.
	if _, err := os.Lstat(filepath.Join(st.dir, "project.sqlite")); err == nil {
		fail("LEGACY_PROJECT", "旧版 SQLite 作品已原样保留。请使用旧版 Studio 打开，或另选空目录建立 DocDB 作品。")
	} else if !os.IsNotExist(err) {
		must(err)
	}
	if op == "init" {
		st.init(need(r, "title"))
	}
	if _, err := os.Stat(filepath.Join(st.dir, "docdb.json")); os.IsNotExist(err) {
		fail("NO_PROJECT", "run init first")
	}
	root, err := os.OpenRoot(st.dir)
	must(err)
	defer root.Close()
	if op == "recover" {
		// Recovery can write before opening a view. Reject foreign formats first.
		// An interrupted init may still be installing its first project head.
		requireStudioConfig(disk(root, "docdb.json"))
		if head := disk(root, pointer); head != nil {
			parseProjectHead(head)
		}
		for k, v := range r {
			switch k {
			case "api", "op", "actor", "requestId":
			case "preview", "confirm":
				_, ok := v.(bool)
				ensure(ok, k+" must be a boolean")
			default:
				fail("INVALID_REQUEST", "recover does not accept "+k+" (use preview or confirm)")
			}
		}
		ensure((r["preview"] == true) != (r["confirm"] == true), "recover requires preview=true or confirm=true, choose one")
		if r["preview"] == true {
			report, err := docdb.InspectRecovery(st.dir)
			must(err)
			// The project head may itself be only partially installed.
			return M{"api": 1, "ok": true, "data": as[M](report)}
		}
		report, err := docdb.RecoverWithReport(st.dir, key)
		if err != nil && report.State == "conflict" {
			fail("RECOVERY_REQUIRED", err.Error(), as[M](report))
		}
		must(err)
		st.db = nil
		s := st.session(root, key)
		out := as[M](report)
		out["recovered"], out["files"] = true, s.status()
		return reply(s.at, out)
	}
	s := st.session(root, key)
	if logical {
		return st.language(s, r, public)
	}
	switch op {
	case "lock", "renew", "unlock", "lock-status":
		return reply(s.at, s.manageLease(op, r, key))
	case "status", "track", "backup", "snapshot", "review", "project-diff", "versions", "rebuild", "check", "impact", "live", "evidence", "graph", "tree-history":
		if op == "track" || op == "backup" || op == "snapshot" || op == "rebuild" {
			s.authorize(r, key, op != "snapshot")
		}
		return reply(s.at, s.manage(op, r))
	case "save":
		argumentKeys(r, "", "api op actor "+localSaveParameters)
		if public {
			checkPublicSave(r)
		}
		if v, ok := r["preview"]; ok {
			_, isBool := v.(bool)
			ensure(isBool, "preview must be boolean")
		}
		for _, k := range []string{"requestId", "actor", "reason"} {
			if _, ok := r[k]; ok {
				need(r, k)
			}
		}
		return s.transact(op, r, public)
	case "import", "submit", "adopt", "reject", "release", "preview", "validate", "sync", "restore", "finalize", "media-upload", "media-select":
		return s.transact(op, r, false)
	default:
		data := s.query(op, r)
		if op == "changes" && str(r, "workspace") == "both" && r["through"] == nil && r["scan"] != false {
			data["pendingFiles"] = s.status()
		}
		return reply(s.at, data)
	}
}
func (s *session) transact(op string, r M, public bool) M {
	confirmation := op == "sync" || op == "restore" || op == "finalize" || op == "media-upload" || op == "media-select"
	dry := op == "save" && r["preview"] == true || op == "preview" || op == "validate" || confirmation && r["confirm"] != true
	if dry {
		s.actor = "agent/preview"
		if str(r, "actor") != "" {
			s.actor = str(r, "actor")
		}
		if s.token != "" {
			l := s.currentLease()
			l.check(s.token)
			s.actor = l.owner
		}
	} else {
		s.authorize(r, s.token, false)
		s.actor = need(r, "actor")
		rid := need(r, "requestId")
		digest := sum([]byte(enc(r)))
		if old := s.log.byRequest[rid]; old != nil {
			if old.Digest != digest {
				fail("REQUEST_REUSED", "same requestId has different content")
			}
			return as[M](old.Receipt)
		}
		s.event.RequestID, s.event.Digest, s.event.Reason = rid, digest, str(r, "reason")
		s.event.Actor, s.event.Op, s.event.Time = s.actor, op, time.Now().UTC().Format(time.RFC3339Nano)
	}
	s.seq++
	var data M
	switch op {
	case "save":
		data = s.saveBatch(r, dry, public)
	case "media-upload", "media-select":
		data = s.mediaWrite(op, r, dry)
		if !dry && s.n == 0 {
			data["summary"] = s.writeSummary(false)
			return reply(s.at, data)
		}
	case "finalize":
		data = s.finalize(r, dry)
		if !dry && s.n == 0 {
			return reply(s.at, data)
		}
	case "restore":
		data = s.restoreVersion(r, dry)
	case "sync":
		if dry {
			r["op"] = "preview"
		}
		data = s.syncFiles(r)
		if s.n == 0 {
			return reply(s.at, M{"changes": 0, "paths": []string{}})
		}
	default:
		if dry {
			op = "submit"
		}
		data = s.write(op, r)
	}
	if dry {
		out := M{"preview": true, "changes": s.n, "plan": data}
		if op != "finalize" {
			out["summary"] = s.writeSummary(data["mode"] == "candidate")
		}
		if confirmation {
			out["previewId"] = data["previewId"]
			delete(data, "previewId")
		}
		return reply(s.at, out)
	}
	if op != "finalize" && op != "release" {
		data["summary"] = s.writeSummary(s.event.Proposal != nil)
	}
	result := reply(s.seq, data)
	s.event.Receipt = result
	receipt := s.publish()
	if receipt.Warning != "" {
		result["warning"] = receipt.Warning
	}
	return result
}

func Parse(b []byte) (M, error) {
	var r M
	err := docdb.Decode(b, &r)
	if err == nil && r == nil {
		return nil, errors.New("expected object")
	}
	return r, err
}
