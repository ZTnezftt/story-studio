package docdb

import (
	"fmt"
	"strings"
)

// ConfigChange is a closed set of deterministic schema-preserving operations.
// No file patterns, scopes, raw config bytes or callbacks enter the journal.
type ConfigChange struct {
	IfMatch    string `json:"ifMatch"`
	Collection string `json:"collection"`
	Operation  string `json:"operation"`
}

const EnableRefExposure = "enableRefExposure"

func (c ConfigChange) apply(raw []byte) ([]byte, error) {
	if c.IfMatch != digest(raw) {
		return nil, fmt.Errorf("%w: %s", ErrConflict, configName)
	}
	if c.Operation != EnableRefExposure {
		return nil, fmt.Errorf("unsupported config operation %q", c.Operation)
	}
	var cfg Config
	if err := Decode(raw, &cfg); err != nil {
		return nil, err
	}
	col, ok := cfg.Collections[c.Collection]
	if !ok || col.ExposeOnRef || col.Scope == "" || col.Scope == "public" {
		return nil, fmt.Errorf("invalid exposure change for %q", c.Collection)
	}
	col.ExposeOnRef = true
	cfg.Collections[c.Collection] = col
	return pretty(cfg), nil
}

// legacyExposure is used only to rederive the exact bytes accepted by a
// pre-ConfigChange journal. Never relax the old format's narrower checks.
func legacyExposure(raw []byte, name string) ([]byte, error) {
	var cfg Config
	if err := Decode(raw, &cfg); err != nil {
		return nil, err
	}
	col := cfg.Collections[name]
	if col.Scope != "internal" || !(col.Format == "markdown" || col.Format == "" && strings.HasSuffix(col.Files, ".md")) {
		return nil, fmt.Errorf("invalid legacy migration for %q", name)
	}
	return (ConfigChange{Collection: name, IfMatch: digest(raw), Operation: EnableRefExposure}).apply(raw)
}
