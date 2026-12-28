package docdb

import (
	"slices"
	"strings"
)

// OpenOptions controls host-local attachment exclusions for one writable DB.
// The zero value retains all managed files.
type OpenOptions struct {
	// ExcludeAttachments lists exact host-local paths, never patterns. Only
	// regular, attachment-only files qualify. Collections, schemas, evidence
	// and the project config cannot be excluded. Applies to this DB handle.
	ExcludeAttachments []string
}

func (o OpenOptions) excluded(c Config, p string) bool {
	return slices.Contains(o.ExcludeAttachments, p) && p != configName &&
		!strings.HasPrefix(p, snapshotDir) && c.attachment(p) &&
		!c.compile().schemas[p] && len(c.collections(p)) == 0
}
