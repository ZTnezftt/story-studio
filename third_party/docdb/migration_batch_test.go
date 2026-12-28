package docdb

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Config sorts before the business record. Recovery must accept either side
// of the exact upgrade, but never silently overwrite a third version.
func TestConfigChangeJournal(t *testing.T) {
	for _, name := range []string{"before-intent", "after-intent", "after-file-1", "after-file-2", "legacy"} {
		t.Run(name, func(t *testing.T) {
			stage := name
			if name == "legacy" {
				stage = "after-file-1"
			}
			dir := t.TempDir()
			configPath := filepath.Join(dir, configName)
			old := []byte(`{"version":1,"collections":{"notes":{"scope":"internal","files":"workspace/*.md"}},"attachments":["studio/**"]}`)
			writeConfig := func(b []byte) {
				t.Helper()
				if err := os.WriteFile(configPath, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			writeConfig(old)
			db, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			info, err := AcquireSession(dir, SessionOptions{})
			if err != nil {
				t.Fatal(err)
			}
			token := info.SessionToken
			defer ReleaseSession(dir, token)
			v, err := db.Worktree()
			if err != nil {
				t.Fatal(err)
			}
			batch := FileBatch{ConfigChange: &ConfigChange{IfMatch: digest(old), Collection: "notes", Operation: EnableRefExposure}, Files: map[string]FileWrite{"studio/head": {IfMatch: "absent", Data: []byte("ok")}}}
			stop := errors.New("interrupted")
			db.fault = func(at string) error {
				if at == stage {
					return stop
				}
				return nil
			}
			_, err = db.SaveFilesInSession(token, v, batch)
			if !errors.Is(err, stop) {
				t.Fatal(err)
			}
			db.fault = nil
			if stage == "before-intent" {
				raw, e := os.ReadFile(configPath)
				if e != nil || !bytes.Equal(raw, old) || errors.Is(err, ErrPending) {
					t.Fatal(e, err)
				}
				if _, err = os.Stat(filepath.Join(dir, "studio/head")); !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if _, err = db.SaveFilesInSession(token, v, batch); err != nil {
					t.Fatal(err)
				}
			} else {
				if !errors.Is(err, ErrPending) {
					t.Fatal(err)
				}
				if _, err = Open(dir); !errors.Is(err, ErrPending) {
					t.Fatal(err)
				}
				path := filepath.Join(dir, journalName)
				raw, e := os.ReadFile(path)
				var j intent
				if e != nil || Decode(raw, &j) != nil || j.Change == nil || *j.Change != *batch.ConfigChange || j.LegacyExposure != "" {
					t.Fatal("invalid intent", e)
				}
				if name == "legacy" {
					j.LegacyExposure = "notes"
					if err = os.WriteFile(path, encoded(j), 0600); err != nil {
						t.Fatal(err)
					}
					if err = RecoverInSession(dir, token); err == nil {
						t.Fatal("mixed journal accepted")
					}
					j.Change = nil
					if err = os.WriteFile(path, encoded(j), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if stage == "after-file-1" {
					upgraded, e := os.ReadFile(configPath)
					if e != nil || bytes.Equal(upgraded, old) {
						t.Fatal("expected migrated config", e)
					}
					writeConfig([]byte("external"))
					if err = RecoverInSession(dir, token); !errors.Is(err, ErrConflict) {
						t.Fatal(err)
					}
					if data, _ := os.ReadFile(configPath); string(data) != "external" {
						t.Fatal("external change lost")
					}
					writeConfig(upgraded)
				}
				if err = RecoverInSession(dir, token); err != nil {
					t.Fatal(err)
				}
			}
			db, err = Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !db.view.cfg.Collections["notes"].ExposeOnRef || string(db.view.files["studio/head"]) != "ok" {
				t.Fatal("partial migration")
			}
		})
	}
}

func TestConfigChangeRestrictedJSON(t *testing.T) {
	raw := []byte(`{"version":1,"collections":{"parts":{"files":"parts/*.json","scope":"supply"},"catalog":{"files":"public/*.json"}}}`)
	good := ConfigChange{Collection: "parts", IfMatch: digest(raw), Operation: EnableRefExposure}
	for _, bad := range []ConfigChange{
		{IfMatch: "stale", Collection: "parts", Operation: EnableRefExposure},
		{IfMatch: digest(raw), Collection: "parts", Operation: "replace"},
		{IfMatch: digest(raw), Collection: "catalog", Operation: EnableRefExposure},
		{IfMatch: digest(raw), Collection: "missing", Operation: EnableRefExposure},
	} {
		if _, err := bad.apply(raw); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := legacyExposure(raw, "parts"); err == nil {
		t.Fatal("legacy operation broadened")
	}
	next, err := good.apply(raw)
	var cfg Config
	if err != nil || Decode(next, &cfg) != nil {
		t.Fatal(err)
	}
	c := cfg.Collections["parts"]
	if !c.ExposeOnRef || c.Scope != "supply" || c.Files != "parts/*.json" || cfg.Collections["catalog"].ExposeOnRef {
		t.Fatal(cfg)
	}
	good.IfMatch = digest(next)
	if _, err = good.apply(next); err == nil {
		t.Fatal("duplicate migration accepted")
	}
}
