package docdb

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// The wire language is narrower than the native Op type. Validate keys before
// conversion so extra, null or zero-valued arguments cannot silently disappear.
var saveParams = map[string]string{
	"create": "collection path value",
	"insert": "collection path parent before value ifMatch",
	"update": "id set unset ifMatch",
	"move":   "id before ifMatch",
	"delete": "id cascade ifMatch",
	"link":   "id kind to ifMatch",
	"unlink": "id kind to ifMatch",
	"pin":    "id kind to ifMatch targetIfMatch",
}

// SaveOperations returns the available actions and their accepted argument
// names for a host that has explicitly enabled writing.
func SaveOperations() Doc {
	ops := Doc{}
	for name, args := range saveParams {
		ops[name] = strings.Fields(args)
	}
	return ops
}

type saveChecks struct {
	cascade map[int]bool
	deleted map[string]int
	created map[string]string
}

func stepPath(j int) string { return "/ops/" + strconv.Itoa(j) }

func saveFailure(j int, err error) *RequestError {
	code := "INVALID_ARGUMENT"
	switch {
	case errors.Is(err, ErrNotFound):
		code = "NOT_FOUND"
	case errors.Is(err, ErrConflict):
		code = "CONFLICT"
	}
	return &RequestError{Code: code, Path: stepPath(j), Message: short(err.Error(), 512), cause: err}
}

func saveConflict(path, message string) error {
	return &RequestError{Code: "CONFLICT", Path: path, Message: message, cause: ErrConflict}
}

// SaveRequest executes one strict op=save request in a trusted host. An empty
// session uses the ordinary single-command writer. A session token is never
// accepted from the document, and no read-only Reader can invoke this method.
func (d *DB) SaveRequest(session string, input Doc) (Doc, error) {
	if err := checkKeys(input, "", "op ops"); err != nil {
		return nil, err
	}
	if str(input["op"]) != "save" {
		return nil, invalid("/op", "expected save")
	}
	// Normalize Go callers' typed slices, maps and numbers. In particular, a
	// 64-bit JSON integer must not be rounded by conversion to float64.
	b, err := json.Marshal(input["ops"])
	if err != nil {
		return nil, invalid("/ops", err.Error())
	}
	var actions []any
	if err = Decode(b, &actions); err != nil || len(actions) == 0 {
		return nil, invalid("/ops", "expected a nonempty array of actions")
	}
	checks := &saveChecks{cascade: map[int]bool{}, deleted: map[string]int{}, created: map[string]string{}}
	ops := make([]Op, len(actions))
	for j, value := range actions {
		action, ok := value.(Doc)
		if !ok {
			return nil, invalid(stepPath(j), "expected an action object")
		}
		ops[j], err = checks.decode(j, action)
		if err != nil {
			return nil, err
		}
	}
	w, err := d.acquireWriter(session)
	if err != nil {
		return nil, err
	}
	defer w.Close()
	receipt, err := w.save(ops, checks)
	if err != nil {
		return nil, err
	}
	return Doc{"ok": true, "at": "work", "data": receipt}, nil
}

func (s *saveChecks) decode(j int, action Doc) (Op, error) {
	path := stepPath(j)
	name := str(action["op"])
	params, ok := saveParams[name]
	if !ok {
		return Op{}, &RequestError{Code: "UNKNOWN_OPERATION", Path: path + "/op", Message: "unknown save action", Suggestions: keys(saveParams)}
	}
	if err := checkKeys(action, path, "op "+params); err != nil {
		return Op{}, err
	}
	op := Op{
		Op: name, ID: str(action["id"]), Collection: str(action["collection"]),
		Path: str(action["path"]), Parent: str(action["parent"]), Before: str(action["before"]),
		Target: str(action["to"]), Kind: str(action["kind"]),
		IfMatch: str(action["ifMatch"]), TargetIfMatch: str(action["targetIfMatch"]),
	}
	for _, k := range keys(action) {
		p, v := path+"/"+k, action[k]
		switch k {
		case "value":
			if op.Value, ok = v.(Doc); !ok {
				return Op{}, invalid(p, "expected an object")
			}
		case "set":
			if op.Set, ok = v.(Doc); !ok || len(op.Set) == 0 {
				return Op{}, invalid(p, "expected a nonempty object of field paths")
			}
		case "unset":
			a, ok := v.([]any)
			if !ok || len(a) == 0 {
				return Op{}, invalid(p, "expected a nonempty array of field paths")
			}
			for n, field := range a {
				if str(field) == "" {
					return Op{}, invalid(p+"/"+strconv.Itoa(n), "expected a field path")
				}
				op.Unset = append(op.Unset, str(field))
			}
		case "cascade":
			if s.cascade[j], ok = v.(bool); !ok {
				return Op{}, invalid(p, "expected a boolean")
			}
		default:
			if strings.TrimSpace(str(v)) == "" {
				return Op{}, invalid(p, "expected a nonempty string")
			}
		}
	}
	required := "id"
	switch name {
	case "create":
		required = "collection path value"
	case "insert":
		required = "collection value"
		if (op.Path == "") == (op.Parent == "") {
			return Op{}, invalid(path, "insert requires exactly one of path or parent")
		}
	case "update":
		if len(op.Set)+len(op.Unset) == 0 {
			return Op{}, invalid(path, "expected set or unset")
		}
	case "link", "unlink", "pin":
		required = "id kind to"
	}
	for _, k := range strings.Fields(required) {
		if _, ok := action[k]; !ok {
			return Op{}, invalid(path+"/"+k, "missing required argument")
		}
	}
	return op, nil
}

func (s *saveChecks) prepare(base, idx *index, j int, op Op) (Op, error) {
	path := stepPath(j)
	var r *record
	var err error
	if op.ID != "" {
		r, err = idx.require(op.ID)
		if err != nil {
			e := saveFailure(j, err)
			e.Path += "/id"
			return Op{}, e
		}
		op.Path = r.file
	} else if op.Parent != "" {
		parent, err := idx.require(op.Parent)
		if err != nil {
			e := saveFailure(j, err)
			e.Path += "/parent"
			return Op{}, e
		}
		op.Path = parent.file
	}
	_, existed := base.files[op.Path]
	if op.Op == "create" {
		if existed || idx.files[op.Path] != nil {
			return Op{}, saveConflict(path+"/path", "create requires a new file")
		}
	} else if existed {
		if op.IfMatch == "" || op.IfMatch != base.revision(op.Path) {
			return Op{}, saveConflict(path+"/ifMatch", "expected the file revision from the original worktree read")
		}
	} else {
		// The path must have been created earlier in this batch. Do not let a
		// missing file on disk masquerade as an empty insert destination.
		if _, present := idx.files[op.Path]; !present {
			return Op{}, &RequestError{Code: "NOT_FOUND", Path: path + "/path", Message: "missing collection file", cause: ErrNotFound}
		}
		if op.IfMatch != "" {
			return Op{}, invalid(path+"/ifMatch", "a new file has no previous revision")
		}
		op.IfMatch = "absent"
	}

	switch op.Op {
	case "create", "insert":
		c, ok := idx.cfg.Collections[op.Collection]
		if !ok || !glob(c.Files, op.Path) || !matches(op.Value, c.Match) {
			return Op{}, invalid(path+"/collection", "collection does not match the file and value")
		}
		if op.Op == "create" && c.Path != "$" {
			return Op{}, invalid(path+"/collection", "create requires a root collection")
		}
		id := str(op.Value[c.IDField])
		if strings.TrimSpace(id) == "" {
			return Op{}, invalid(path+"/value"+pointer([]string{c.IDField}), "expected a nonempty ID")
		}
		if idx.objects[id] != nil || base.objects[id] != nil || s.created[id] != "" {
			return Op{}, saveConflict(path+"/value"+pointer([]string{c.IDField}), "ID already in use")
		}
		s.created[id] = path + "/value"
		if refs, present := op.Value[c.RefsField]; present {
			if a, ok := refs.([]any); !ok || len(a) != 0 {
				return Op{}, invalid(path+"/value"+pointer([]string{c.RefsField}), "create references using link and pin")
			}
		}
	case "update":
		c := idx.cfg.Collections[r.col]
		protected := func(field string) bool {
			top, _, _ := strings.Cut(field, ".")
			_, discriminator := c.Match[top]
			return top == "id" || top == c.IDField || top == c.RefsField || top == c.ParentField || discriminator || slices.Contains(c.Inherit, top)
		}
		for _, k := range keys(op.Set) {
			if protected(k) {
				return Op{}, invalid(path+"/set"+pointer([]string{k}), "protected field")
			}
		}
		for n, k := range op.Unset {
			if protected(k) {
				return Op{}, invalid(path+"/unset/"+strconv.Itoa(n), "protected field")
			}
		}
	case "delete":
		// A physical subtree is covered by one file revision. Deleting a
		// logical child in another file requires its own explicit operation.
		for _, child := range idx.parsed[r.file].records {
			if containedBy(child, r) {
				if !s.cascade[j] {
					return Op{}, invalid(path+"/cascade", "deleting a container with children requires cascade:true")
				}
				s.deleted[child.id] = j
			}
		}
		s.deleted[r.id] = j
	case "link", "unlink", "pin":
		return prepareReference(base, idx, j, r, op)
	}
	return op, nil
}

// Link changes preserve every other reference, including user-defined fields;
// only the existing pin implementation may create evidence or set its digest.
func prepareReference(base, idx *index, j int, r *record, op Op) (Op, error) {
	path := stepPath(j)
	pos := -1
	for n, ref := range r.links {
		if ref.To != op.Target || ref.Kind != op.Kind {
			continue
		}
		if pos >= 0 || op.Op == "link" {
			return Op{}, saveConflict(path+"/to", "reference already exists or is ambiguous")
		}
		pos = n
	}
	if op.Op != "link" && pos < 0 {
		return Op{}, &RequestError{Code: "NOT_FOUND", Path: path + "/to", Message: "reference not found", cause: ErrNotFound}
	}
	if op.Op != "unlink" {
		target, err := idx.require(op.Target)
		if err != nil {
			e := saveFailure(j, err)
			e.Path += "/to"
			return Op{}, e
		}
		if op.Op == "pin" {
			if _, existed := base.files[target.file]; !existed {
				if op.TargetIfMatch != "" {
					return Op{}, invalid(path+"/targetIfMatch", "a new target file has no previous revision")
				}
				op.TargetIfMatch = "absent"
			}
			if op.TargetIfMatch == "" || op.TargetIfMatch != base.revision(target.file) {
				return Op{}, saveConflict(path+"/targetIfMatch", "expected the target file revision from the original worktree read")
			}
			return op, nil
		}
	}
	refs := r.links.unpack()
	if op.Op == "link" {
		refs = append(refs, Doc{"target": op.Target, "kind": op.Kind})
	} else {
		refs = slices.Delete(refs, pos, pos+1)
	}
	c := idx.cfg.Collections[r.col]
	return Op{Op: "update", ID: r.id, Path: r.file, IfMatch: op.IfMatch, Set: Doc{c.RefsField: refs}}, nil
}

// Physical containment is independent of an optional logical parent field.
func containedBy(child, parent *record) bool {
	return child.file == parent.file && len(child.loc) > len(parent.loc) && slices.Equal(child.loc[:len(parent.loc)], parent.loc)
}

// Verify the actual mapped result rather than trusting a caller-supplied
// collection or parent. Missing edges and logical parents may be fixed by
// subsequent actions and are checked against the final graph instead.
func (s *saveChecks) verify(base, idx *index, j int, op Op) error {
	for _, diag := range idx.diagnostics {
		// Consecutive creations are indexed together. Attribute any schema
		// failure to the action that actually supplied this file.
		if op.Op == "create" && diag.Path != op.Path {
			continue
		}
		switch diag.Code {
		case "dangling", "missing_parent", "unstable_id":
			continue
		}
		if !slices.Contains(base.diagnostics, diag) {
			return &RequestError{Code: "VALIDATION_FAILED", Path: stepPath(j), Message: short(diag.Reason, 512)}
		}
	}
	if op.Op == "create" || op.Op == "insert" {
		c := idx.cfg.Collections[op.Collection]
		id := str(op.Value[c.IDField])
		r := idx.objects[id]
		if r == nil || r.file != op.Path || r.col != op.Collection || op.Parent != "" && r.parent != op.Parent {
			return invalid(stepPath(j)+"/value", "value did not produce the requested record in this container")
		}
		for _, child := range idx.parsed[r.file].records {
			if !containedBy(child, r) {
				continue
			}
			// Accept a whole new tree in one value. Nested records cannot
			// smuggle managed references or replace an earlier identity.
			p := stepPath(j) + "/value" + pointer(child.loc[len(r.loc):])
			col := idx.cfg.Collections[child.col]
			if base.objects[child.id] != nil {
				return saveConflict(p+pointer([]string{col.IDField}), "ID already in use")
			}
			if len(child.links) > 0 {
				return invalid(p+pointer([]string{col.RefsField}), "create references using link and pin")
			}
			s.created[child.id] = p
		}
	}
	return nil
}

func (s *saveChecks) finish(idx *index) error {
	for _, id := range keys(s.deleted) {
		if idx.objects[id] == nil && len(idx.in[id]) > 0 {
			return &RequestError{Code: "REFERENCE_IN_USE", Path: stepPath(s.deleted[id]) + "/id", Message: "remove incoming references to " + id + " in the same batch"}
		}
	}
	for _, d := range idx.diagnostics {
		if d.Code == "missing_parent" {
			if r := idx.objects[d.ID]; r != nil {
				if j, deleted := s.deleted[r.parent]; deleted {
					return invalid(stepPath(j)+"/id", "delete logical children explicitly with their own file revisions")
				}
				if path, created := s.created[d.ID]; created {
					field := idx.cfg.Collections[r.col].ParentField
					return invalid(path+pointer([]string{field}), "unknown parent")
				}
			}
		}
	}
	return nil
}
