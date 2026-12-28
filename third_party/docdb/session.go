package docdb

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// The kernel flock serializes the checks, changes and entire writes. A short
// project-local lease reserves the intervals in which no process is running.
// This is cooperative local coordination, not a filesystem access control.
const (
	sessionName           = ".docdb/write-session.json"
	DefaultSessionSeconds = 15 * 60
	MaxSessionSeconds     = 24 * 60 * 60
)

var ErrSession = errors.New("invalid, expired or released write session")
var ErrSessionState = errors.New("invalid local write session state; preserve .docdb/write-session.json and inspect it before writing")

type SessionOptions struct {
	TTLSeconds int `json:"ttlSeconds,omitempty"`
}

// SessionInfo returns the bearer token only on acquisition. Status, history
// and on-disk metadata never contain it.
type SessionInfo struct {
	LeaseID      string `json:"leaseId,omitempty"`
	Busy         bool   `json:"busy"`
	Active       bool   `json:"active"`
	ExpiresAt    string `json:"expiresAt,omitempty"`
	TTLSeconds   int    `json:"ttlSeconds,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
}
type sessionState struct {
	Version   int       `json:"version"`
	Project   string    `json:"project"`
	TokenHash string    `json:"tokenHash"`
	Expires   time.Time `json:"expiresAt"`
	TTL       int       `json:"ttlSeconds"`
}

func (s sessionState) info() SessionInfo {
	if s.TokenHash == "" {
		return SessionInfo{}
	}
	return SessionInfo{LeaseID: digest([]byte("docdb/lease/v1/" + s.Project + "/" + s.TokenHash)), Busy: true, Active: true, ExpiresAt: s.Expires.Format(time.RFC3339Nano), TTLSeconds: s.TTL}
}
func (s sessionState) allow(token string) error {
	if token == "" {
		if s.TokenHash != "" {
			return ErrBusy
		}
		return nil
	}
	if len(token) != 64 || s.TokenHash == "" || subtle.ConstantTimeCompare([]byte(s.TokenHash), []byte(digest([]byte(token)))) != 1 {
		return ErrSession
	}
	return nil
}

// A project copied to a new directory does not inherit the original lease.
// Directory identity survives a local rename and changes when copied.
func projectIdentity(r *os.Root) (string, error) {
	st, err := r.Stat(".")
	if err != nil {
		return "", err
	}
	key := stampOf(st)
	if key.ino == 0 {
		return "", errors.New("cannot identify project directory")
	}
	return fmt.Sprintf("%x-%x", key.dev, key.ino), nil
}

func readSession(r *os.Root, now time.Time) (sessionState, error) {
	var empty sessionState
	if err := checkComponents(r, sessionName); err != nil {
		return empty, errors.Join(ErrSessionState, err)
	}
	f, err := r.Open(sessionName)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil {
		return empty, err
	}
	var s sessionState
	if len(b) > 4096 || Decode(b, &s) != nil || s.Version != 1 || s.Expires.IsZero() || s.TTL < 1 || s.TTL > MaxSessionSeconds || len(s.TokenHash) != 64 {
		return empty, ErrSessionState
	}
	if _, err = hex.DecodeString(s.TokenHash); err != nil {
		return empty, ErrSessionState
	}
	var dev, ino uint64
	if _, err = fmt.Sscanf(s.Project, "%x-%x", &dev, &ino); err != nil || ino == 0 || s.Project != fmt.Sprintf("%x-%x", dev, ino) {
		return empty, ErrSessionState
	}
	project, err := projectIdentity(r)
	if err != nil {
		return empty, err
	}
	if s.Project != project || !s.Expires.After(now) {
		return empty, nil
	}
	return s, nil
}

func storeSession(r *os.Root, s sessionState) error {
	if err := checkComponents(r, sessionName); err != nil {
		return err
	}
	tmp := ".docdb/session-tmp-" + uniqueID()
	if err := writeSync(r, tmp, encoded(s), 0600); err != nil {
		return err
	}
	if err := r.Rename(tmp, sessionName); err != nil {
		_ = r.Remove(tmp)
		return err
	}
	return syncDir(r, ".docdb")
}

// SessionStatus is read-only, including on a project without any lock files.
func SessionStatus(dir string) (SessionInfo, error) {
	dir, err := directory(dir)
	if err != nil {
		return SessionInfo{}, err
	}
	locked, err := kernelBusy(dir)
	if err != nil {
		return SessionInfo{}, err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return SessionInfo{}, err
	}
	defer r.Close()
	state, err := readSession(r, time.Now())
	info := state.info()
	info.Busy = info.Busy || locked
	return info, err
}

func isBusy(dir string) (bool, error) {
	info, err := SessionStatus(dir)
	return info.Busy, err
}

func AcquireSession(dir string, opts SessionOptions) (SessionInfo, error) {
	return changeSession(dir, "", opts, false)
}
func RenewSession(dir, token string, opts SessionOptions) (SessionInfo, error) {
	if token == "" {
		return SessionInfo{}, ErrSession
	}
	return changeSession(dir, token, opts, false)
}
func ReleaseSession(dir, token string) error {
	if token == "" {
		return ErrSession
	}
	_, err := changeSession(dir, token, SessionOptions{}, true)
	return err
}

// All session transitions share the same nonblocking lock as an ordinary
// command. Expiry cannot interrupt a batch or permit a second concurrent write.
func changeSession(dir, token string, opts SessionOptions, release bool) (SessionInfo, error) {
	var empty SessionInfo
	if opts.TTLSeconds < 0 || opts.TTLSeconds > MaxSessionSeconds {
		return empty, fmt.Errorf("ttlSeconds must be 1–%d or omitted", MaxSessionSeconds)
	}
	dir, err := directory(dir)
	if err != nil {
		return empty, err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return empty, err
	}
	defer r.Close()
	if token == "" {
		if err = checkComponents(r, configName); err != nil {
			return empty, err
		}
		if _, err = r.Lstat(configName); err != nil {
			return empty, fmt.Errorf("%w: %w", ErrConfig, err)
		}
	}
	lock, err := lockProject(dir)
	if err != nil {
		return empty, err
	}
	defer lock.Close()
	now := time.Now().UTC()
	state, err := readSession(r, now)
	if err != nil {
		return empty, err
	}
	if err = state.allow(token); err != nil {
		return empty, err
	}
	if release {
		if err = r.Remove(sessionName); err != nil {
			return empty, err
		}
		return empty, syncDir(r, ".docdb")
	}
	var issue string
	if token == "" {
		if err = pending(r); err != nil {
			return empty, err
		}
		project, err := projectIdentity(r)
		if err != nil {
			return empty, err
		}
		issue = uniqueID() + uniqueID()
		state = sessionState{Version: 1, Project: project, TokenHash: digest([]byte(issue)), TTL: DefaultSessionSeconds}
	}
	if opts.TTLSeconds != 0 {
		state.TTL = opts.TTLSeconds
	}
	state.Expires = now.Add(time.Duration(state.TTL) * time.Second)
	if err = storeSession(r, state); err != nil {
		return empty, err
	}
	info := state.info()
	info.SessionToken = issue
	return info, nil
}

// The caller owns the returned flock through the end of the operation.
// A nonempty expired token must never fall back to a stand-alone write.
func lockForWrite(dir, token string) (*os.File, error) {
	f, err := lockProject(dir)
	if err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(dir)
	if err == nil {
		var s sessionState
		s, err = readSession(r, time.Now())
		r.Close()
		if err == nil {
			err = s.allow(token)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// ValidateSession checks ownership without renewing the lease or taking a write lock.
func ValidateSession(dir, token string) (SessionInfo, error) {
	if token == "" {
		return SessionInfo{}, ErrSession
	}
	dir, err := directory(dir)
	if err != nil {
		return SessionInfo{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return SessionInfo{}, err
	}
	defer root.Close()
	s, err := readSession(root, time.Now())
	if err != nil {
		return SessionInfo{}, err
	}
	if err = s.allow(token); err != nil {
		return SessionInfo{}, err
	}
	return s.info(), nil
}

// AcquireWriterInSession holds only the short-lived native writer lock until Close.
func (d *DB) AcquireWriterInSession(token string) (*Writer, error) {
	if token == "" {
		return nil, ErrSession
	}
	return d.acquireWriter(token)
}
