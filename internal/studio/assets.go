package studio

import (
	js "github.com/santhosh-tekuri/jsonschema/v6"
	"regexp"
	"sort"
	"strings"
)

// Types are project data. Neither the API nor the storage layer knows any
// application-specific field names. IDs are also portable relative paths.
var slug = regexp.MustCompile("^[a-z][a-z0-9_-]{0,79}$")

func typedID(t string) (kind, name string) {
	if !strings.HasSuffix(t, ".json") {
		return
	}
	a := strings.Split(strings.TrimSuffix(t, ".json"), "/")
	if len(a) == 2 && a[0] == "types" && slug.MatchString(a[1]) {
		return "type", a[1]
	}
	if len(a) == 3 && a[0] == "assets" && slug.MatchString(a[1]) && slug.MatchString(a[2]) {
		return "asset", a[1]
	}
	return
}

// A closed public schema prevents accidental publication of undeclared keys.
// Schemas may use local definitions but never fetch remote resources.
func localSchema(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, y := range x {
			if strings.HasPrefix(k, "$") {
				ensure(k == "$defs" || k == "$ref" && strings.HasPrefix(str(x, k), "#/"), "only local schema references are supported")
			}
			localSchema(y)
		}
	case []any:
		for _, z := range x {
			localSchema(z)
		}
	}
}
func compileType(doc M) *js.Schema {
	ensure(str(doc, "type") == "object" && doc["additionalProperties"] == false && len(as[M](doc["properties"])) > 0, "expected a closed JSON object schema with properties")
	localSchema(doc)
	c := js.NewCompiler()
	const uri = "https://local.invalid/asset.json"
	if err := c.AddResource(uri, doc); err != nil {
		fail("INVALID_FORMAT", err.Error())
	}
	x, err := c.Compile(uri)
	if err != nil {
		fail("INVALID_FORMAT", err.Error())
	}
	return x
}

// Type definitions are immutable. Compile once per transaction, including
// a candidate's isolated transaction, never once per usage record.
type typeSchemas map[string]*js.Schema

func (s *session) validateTyped(o *Object) {
	kind, typ := typedID(o.ID)
	ensure(kind == o.Kind && len(o.Fields) == 1 && o.Fields["data"] != nil, "expected set.data")
	data := as[M](o.Fields["data"])
	if kind == "type" {
		ensure(o.Version == 0, "type definitions are immutable; create a versioned type")
		s.schemas[typ] = compileType(data)
		return
	}
	if s.schemas[typ] == nil {
		spec := s.get("types/"+typ+".json", s.seq)
		s.schemas[typ] = compileType(as[M](spec.Fields["data"]))
	}
	if err := s.schemas[typ].Validate(data); err != nil {
		fail("INVALID_FORMAT", err.Error())
	}
}

func (s *session) assets(r M, limit int) M {
	typ := str(r, "type")
	ensure(typ == "" || slug.MatchString(typ), "invalid type")
	kind := "asset"
	prefix := "assets/"
	if typ != "" {
		prefix += typ + "/"
	}
	if str(r, "op") == "types" {
		kind = "type"
		prefix = "types/"
	}
	offset := integer(r, "offset")
	ensure(offset >= 0, "negative offset")
	// Match literal top-level keys, including localized schema names.
	// A missing value is different from an explicit JSON null.
	_, hasField := r["field"]
	_, hasValue := r["value"]
	ensure(hasField == hasValue, "field and value are required together")
	field := ""
	if hasField {
		field = need(r, "field")
	}
	ids := []string{}
	for _, id := range s.log.order {
		if s.log.versions[id][0].Kind == kind && strings.HasPrefix(id, prefix) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	items := []M{}
	skipped := 0
	for _, id := range ids {
		o := s.get(id, s.at)
		if field != "" {
			v, ok := as[M](o.Fields["data"])[field]
			if !ok || enc(v) != enc(r["value"]) {
				continue
			}
		}
		if skipped < offset {
			skipped++
			continue
		}
		items = append(items, publicRecord(o))
		if len(items) > limit {
			break
		}
	}
	out := M{}
	if len(items) > limit {
		items = items[:limit]
		out["nextOffset"] = offset + limit
	}
	out["items"] = items
	return out
}
func publicRecord(o *Object) M {
	_, typ := typedID(o.ID)
	return M{"hash": o.Hash(), "id": o.ID, "type": typ, "version": o.Version, "commit": o.Commit, "data": o.Fields["data"], "refs": o.Refs}
}
