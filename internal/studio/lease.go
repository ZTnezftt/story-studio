package studio

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"story.studio/headless/third_party/docdb"
)

// DocDB owns the single lease and validates it again under its kernel lock
// for every publication. A local label binds the actor without persisting a
// bearer. A native DocDB lease also blocks Studio if it has no actor label.
type lease struct {
	owner, digest, dir string
	infoDB             docdb.SessionInfo
}

func ownerPath(h string) string {
	ensure(validDigest(h), "invalid lease binding")
	return ".docdb/studio-owner-" + h + ".json"
}
func (s *session) currentLease() lease {
	detail, err := docdb.SessionStatus(s.root.Name())
	must(err)
	h := detail.LeaseID
	l := lease{dir: s.root.Name(), digest: h, infoDB: detail}
	if h != "" {
		if b := disk(s.root, ownerPath(h)); b != nil {
			must(json.Unmarshal(b, &l.owner))
		}
	}
	return l
}
func (l lease) active() bool { return l.infoDB.Active }
func (l lease) info() M {
	if !l.active() {
		return M{"locked": false}
	}
	owner := l.owner
	if owner == "" {
		owner = "docdb"
	}
	return M{"locked": true, "owner": owner, "expiresAt": l.infoDB.ExpiresAt}
}
func (l lease) check(key string) {
	if key == "" {
		if l.active() {
			fail("PROJECT_LOCKED", "another session holds the project", l.info())
		}
		fail("SESSION_REQUIRED", "acquire the project lock before writing")
	}
	verified, err := docdb.ValidateSession(l.dir, key)
	if err != nil || !l.active() || l.owner == "" || l.digest != verified.LeaseID {
		fail("SESSION_INVALID", "expired or invalid session", l.info())
	}
}
func (s *session) manageLease(op string, r M, key string) M {
	l := s.currentLease()
	dir := s.root.Name()
	if op == "lock-status" {
		return l.info()
	}
	if op != "lock" {
		l.check(key)
		if name := str(r, "actor"); name != "" && name != l.owner {
			fail("OWNER_MISMATCH", "actor differs from lock owner")
		}
		if op == "unlock" {
			must(docdb.ReleaseSession(dir, key))
			_ = s.root.Remove(ownerPath(l.digest))
			return M{"locked": false}
		}
	}
	seconds := 900
	if r["ttl"] != nil {
		seconds = integer(r, "ttl")
	}
	ensure(seconds >= 1 && seconds <= 3600, "ttl must be 1..3600 seconds. Use renew before expiresAt with the existing STUDIO_SESSION, or unlock between writing phases")
	opts := docdb.SessionOptions{TTLSeconds: seconds}
	if op == "renew" {
		info, err := docdb.RenewSession(dir, key, opts)
		must(err)
		l.infoDB = info
		return l.info()
	}
	actor := need(r, "actor")
	ensure(len(actor) <= 160 && strings.TrimSpace(actor) == actor && !strings.ContainsAny(actor, "\r\n"), "actor must be at most 160 bytes, without surrounding whitespace or line breaks")
	info, err := docdb.AcquireSession(dir, opts)
	if errors.Is(err, docdb.ErrBusy) {
		// A renewal or a handoff can race the first status read.
		fail("PROJECT_LOCKED", err.Error(), s.currentLease().info())
	}
	must(err)
	done := false
	defer func() {
		if !done {
			_ = docdb.ReleaseSession(dir, info.SessionToken)
		}
	}()
	h := info.LeaseID
	replaceFile(s.root, ownerPath(h), pretty(actor), "")
	// After expiry, only stale labels which cannot match a new lease remain.
	if entries, e := fs.ReadDir(s.root.FS(), ".docdb"); e == nil {
		for _, entry := range entries {
			digest := strings.TrimSuffix(strings.TrimPrefix(entry.Name(), "studio-owner-"), ".json")
			if digest != h && validDigest(digest) && ".docdb/"+entry.Name() == ownerPath(digest) {
				if active, e := docdb.SessionStatus(dir); e == nil && active.LeaseID == h {
					_ = s.root.Remove(ownerPath(digest))
				}
			}
		}
	}
	done = true
	out := (lease{owner: actor, digest: h, infoDB: info}).info()
	out["session"] = info.SessionToken
	return out
}
func (s *session) authorize(r M, key string, maintenance bool) {
	l := s.currentLease()
	if maintenance && !l.active() && key == "" {
		return
	}
	l.check(key)
	if name := str(r, "actor"); name != "" && name != l.owner {
		fail("OWNER_MISMATCH", "actor differs from lock owner")
	}
	r["actor"] = l.owner
}
