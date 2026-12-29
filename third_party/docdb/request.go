package docdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// RequestError locates an invalid part of a JSON request. Suggestions
// are drawn only from the caller's operation and authorized field catalog.
type RequestError struct {
	Code        string   `json:"code"`
	Path        string   `json:"path,omitempty"`
	Message     string   `json:"message"`
	Suggestions []string `json:"suggestions,omitempty"`
	Expected    string   `json:"expected,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	cause       error
}

func (e *RequestError) Error() string { return e.Code + " " + e.Path + ": " + e.Message }
func (e *RequestError) Unwrap() error { return e.cause }

func invalid(path, message string) *RequestError {
	return &RequestError{Code: "INVALID_ARGUMENT", Path: path, Message: message}
}

const pageParams = " limit cursor maxBytes"
const findParams = "collection parent where search link sort" + pageParams

var readParams = map[string]string{
	"describe":  "collection",
	"get":       "id select",
	"find":      findParams + " select",
	"context":   "id before after select" + pageParams,
	"refs":      "id direction kind depth" + pageParams,
	"basis":     "from to kind",
	"aggregate": findParams + " groupBy metrics",
}

// ReadParameters exposes the validated argument names for offline host help.
// It does not select a reader, expose fields or authorize an operation.
func ReadParameters(op string) []string {
	return strings.Fields(readParams[op])
}

func checkKeys(m Doc, path, allowed string) error {
	valid := strings.Fields(allowed)
	for _, key := range keys(m) {
		if !slices.Contains(valid, key) {
			return &RequestError{Code: "UNKNOWN_ARGUMENT", Path: path + pointer([]string{key}), Message: "unknown argument", Suggestions: valid}
		}
	}
	return nil
}

type readRequest struct {
	Op         string   `json:"op"`
	At         string   `json:"at"`
	Collection string   `json:"collection"`
	ID         string   `json:"id"`
	Parent     string   `json:"parent"`
	Direction  string   `json:"direction"`
	Kind       string   `json:"kind"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Before     int      `json:"before"`
	After      int      `json:"after"`
	Depth      int      `json:"depth"`
	Select     []string `json:"select"`
	Sort       []string `json:"sort"`
	GroupBy    []string `json:"groupBy"`
	Where      Doc      `json:"where"`
	Link       Doc      `json:"link"`
	Metrics    Doc      `json:"metrics"`
	Search     any      `json:"search"`
	PageOptions
}

// Execute evaluates a strict JSON read request on this reader's immutable
// view. The host chooses the database, permissions and snapshot up front.
// A conflicting at is rejected, never silently served from the worktree.
func (r *Reader) Execute(input Doc) (Doc, error) {
	if r.err != nil {
		return nil, r.err
	}
	at := r.i.snapshotName
	if at == "" {
		at = "work"
	}
	req := readRequest{At: at, Before: 2, After: 2, Depth: 1, PageOptions: PageOptions{Limit: 20}}
	op := str(input["op"])
	params, ok := readParams[op]
	if !ok {
		return nil, &RequestError{Code: "UNKNOWN_OPERATION", Path: "/op", Message: "expected a read operation", Suggestions: keys(readParams)}
	}
	if err := checkKeys(input, "", "op at "+params); err != nil {
		return nil, err
	}
	for _, key := range keys(input) {
		if input[key] == nil {
			return nil, invalid("/"+key, "null argument")
		}
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, invalid("", err.Error())
	}
	if err = Decode(raw, &req); err != nil {
		var field *json.UnmarshalTypeError
		if errors.As(err, &field) {
			return nil, &RequestError{Code: "TYPE_MISMATCH", Path: "/" + field.Field, Expected: field.Type.String(), Message: err.Error()}
		}
		return nil, invalid("", err.Error())
	}
	if req.At != at {
		return nil, invalid("/at", "request does not match the selected view")
	}
	if err = req.validate(input); err != nil {
		return nil, err
	}
	if r.incomplete && op != "describe" {
		return nil, &RequestError{Code: "INCOMPLETE_VIEW", Message: "visible records have diagnostics; run check"}
	}
	wrap := func(v any, err error) (Doc, error) {
		if err != nil {
			return nil, err
		}
		return r.envelope(at, v), nil
	}
	switch op {
	case "describe":
		return wrap(r.describe(req.Collection))
	case "basis":
		v, e := r.Basis(req.From, req.To, req.Kind)
		if errors.Is(e, ErrNotFound) {
			for _, edge := range r.i.out[req.From] {
				if l, ok := r.link(edge); ok && l.To == req.To && l.Kind == req.Kind {
					if l.Status == "untracked" {
						return nil, &RequestError{Code: "UNPINNED", Message: "the reference has no pinned evidence"}
					}
					if l.Basis != "" {
						return nil, &RequestError{Code: "BASIS_MISSING", Message: "pinned evidence is unavailable"}
					}
				}
			}
		}
		return wrap(v, e)
	case "refs":
		if _, err := r.object(req.ID); err != nil {
			return nil, err
		}
		q := RefQuery{Depth: req.Depth, Direction: "outgoing"}
		if req.Direction == "in" {
			q.Direction = "incoming"
		}
		if req.Kind != "" {
			q.Kinds = []string{req.Kind}
		}
		total, row := r.refRows(req.ID, q, true)
		return req.page(r, total, row)
	case "get", "context":
		obj, err := r.object(req.ID)
		if err != nil {
			return nil, err
		}
		req.Collection = obj.col
		if len(req.Select) > 0 {
			if err = req.checkProjection(r.catalog(req.Collection)); err != nil {
				return nil, err
			}
		}
		if op == "get" {
			if r.model != nil {
				d := r.logicalFields(obj)
				if len(req.Select) > 0 {
					d = projectFields(d, req.Select)
				} else {
					d = clone(d).(Doc)
				}
				d["id"] = obj.id
				return wrap(d, nil)
			}
			d, err := r.Get(req.ID)
			if err != nil {
				return nil, err
			}
			if at != "work" {
				delete(d, "revision")
			}
			if len(req.Select) > 0 {
				d["data"] = projectFields(r.logicalFields(obj), req.Select)
			}
			return wrap(d, nil)
		}
		return req.context(r, obj)
	default:
		if !r.canDescribe(req.Collection) {
			return nil, ErrNotFound
		}
		return req.find(r)
	}
}

func (q *readRequest) validate(input Doc) error {
	for _, key := range []string{"collection", "id", "parent", "cursor", "kind", "from", "to"} {
		if _, ok := input[key]; ok && strings.TrimSpace(str(input[key])) == "" {
			return invalid("/"+key, "expected a nonempty string")
		}
	}
	switch q.Op {
	case "get", "context", "refs":
		if q.ID == "" {
			return invalid("/id", "missing object id")
		}
	case "basis":
		if q.From == "" || q.To == "" || q.Kind == "" {
			return invalid("", "basis requires from, to and kind")
		}
	case "find", "aggregate":
		if q.Collection == "" {
			return invalid("/collection", "collection required")
		}
	}
	if q.Op == "refs" && q.Direction != "in" && q.Direction != "out" {
		return invalid("/direction", "use in or out")
	}
	if q.Depth < 1 || q.Depth > 32 {
		return invalid("/depth", "expected 1–32")
	}
	if q.Before < 0 || q.Before > 50 || q.After < 0 || q.After > 50 {
		return invalid("", "before and after must be 0–50")
	}
	if q.Limit == 0 {
		return invalid("/limit", "expected 1–500")
	}
	if _, ok := input["maxBytes"]; ok && q.MaxBytes == 0 {
		return invalid("/maxBytes", "expected 1024–1048576")
	}
	if _, _, err := q.PageOptions.bounds(20); err != nil {
		return invalid("", err.Error())
	}
	for _, list := range []struct {
		name   string
		fields []string
		max    int
	}{{"select", q.Select, 100}, {"sort", q.Sort, 12}, {"groupBy", q.GroupBy, 12}} {
		if list.fields != nil && (len(list.fields) == 0 || len(list.fields) > list.max) {
			return invalid("/"+list.name, fmt.Sprintf("expected 1–%d fields", list.max))
		}
		seen := map[string]bool{}
		for i, k := range list.fields {
			if list.name == "sort" {
				k = strings.TrimPrefix(k, "-")
			}
			if k == "" || seen[k] {
				return invalid("/"+list.name+"/"+strconv.Itoa(i), "duplicate or empty field")
			}
			seen[k] = true
		}
	}
	return nil
}

// Bound the complete envelope, including its cursor. Materialize only the
// requested page even if a collection has many thousands of matches.
func (q *readRequest) page(r *Reader, total int, row func(int) Doc) (Doc, error) {
	_, budget, _ := q.PageOptions.bounds(20)
	spec := *q
	spec.Cursor = ""
	schema := ""
	if col := r.i.cfg.Collections[q.Collection]; col.Schema != "" && (r.allowed[col.Scope] || r.all) {
		schema = r.i.revision(col.Schema)
	}
	token := q.PageOptions.token([]any{"read", r.modelToken(), schema, spec})
	start, err := pageStart(q.Cursor, total, token)
	if err != nil {
		return nil, err
	}
	items := []Doc{}
	used := 0
	for i := start; i < min(start+q.Limit, total); i++ {
		d := row(i)
		if r.model != nil && r.model.pageRow != nil {
			d = r.model.pageRow(q.Op, d)
		}
		used += len(encoded(d)) + 1
		if used > budget {
			break
		}
		items = append(items, d)
	}
	if len(items) == 0 && total != 0 {
		return nil, ErrPageTooSmall
	}
	response := func(n int) any {
		var next any
		if n < total {
			next = token(n)
		}
		return r.envelope(q.At, Doc{"total": total, "items": items[:n-start], "next": next})
	}
	end, err := fitEnd(start, start+len(items), budget, response)
	if err != nil {
		return nil, err
	}
	return response(end).(Doc), nil
}

func (q *readRequest) context(r *Reader, x *record) (Doc, error) {
	window, pos, err := r.neighbors(x, q.Before, q.After, true)
	if err != nil {
		return nil, err
	}
	return q.page(r, len(window), func(i int) Doc {
		y := window[i]
		d := Doc{"id": y.id, "offset": i - pos}
		if len(q.Select) > 0 {
			d["data"] = projectFields(r.logicalFields(y), q.Select)
		} else if text := r.excerptText(y); len(text) > 0 {
			d["excerpt"] = short(text[0].s, 100)
			d["field"] = text[0].path
		}
		return d
	})
}
