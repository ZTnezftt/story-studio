package studio

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"sync"

	"story.studio/headless/third_party/docdb"
)

func logicalRow(op string, row M) M {
	switch op {
	case "refs":
		delete(row, "path")
		delete(row, "pointer")
	case "find", "context":
		if fields, ok := row["data"].(M); ok {
			delete(row, "data")
			maps.Copy(row, fields)
		}
	}
	return row
}

// Storage uses fields for built-ins, data for custom assets and text for
// Markdown. The logical object vocabulary follows the author's own fields.
// Object identity is independent of a block's kind or an asset's category.
func logicalObject(col string, d M, pos int) M {
	row := M{}
	for _, k := range []string{"id", "parent", "root", "key", "commit", "version", "type"} {
		if v, ok := d[k]; ok {
			row[k] = v
		}
	}
	row["protected"] = d["protected"] == true
	if pos > 0 {
		row["position"] = json.Number(strconv.Itoa(pos))
	}
	if children, ok := d["children"].([]any); ok {
		row["childCount"] = json.Number(strconv.Itoa(len(children)))
	}
	switch col {
	case "notes", "comments", "notesJSON", "commentsJSON":
		row["text"] = d["text"]
	case "assets", "types":
		row["data"] = d["data"]
	default:
		fields, _ := d["fields"].(M)
		if col == "shots" || col == "blocks" {
			row["spokenChars"] = json.Number(strconv.Itoa(spokenChars(col, fields)))
		}
		for k, v := range fields {
			if !reservedField(k) {
				row[k] = v
			}
		}
	}
	return row
}

func reservedField(k string) bool {
	switch k {
	case "id", "key", "parent", "root", "type", "position", "commit", "version", "protected", "childCount", "spokenChars", "ifMatch", "data", "offset", "excerpt", "match", "length", "reason", "field", "edits", "phonetic":
		return true
	}
	return false
}

func rowSchema() M {
	p := M{"id": M{"type": "string"}, "root": M{"type": "string"}, "version": M{"type": "integer"}, "commit": M{"type": "integer"}, "protected": M{"type": "boolean"}}
	return M{"properties": p, "required": []any{"id", "root", "commit", "version", "protected"}}
}

var logicalSchemas = sync.OnceValue(func() map[string]M {
	schemas := map[string]M{}
	for _, root := range []string{"screenplay", "storyboard", "novel"} {
		doc := schemaDoc(productFormat(root))
		for kind := root; kind != ""; kind = child[kind] {
			row := rowSchema()
			schemas[collections[kind]] = row
			props := row["properties"].(M)
			src := doc["properties"].(M)
			for name, f := range src {
				if kind == "storyboard" && name == "scenes" {
					f = as[M](f)
					scene := f.(M)["items"].(M)
					sp := scene["properties"].(M)
					delete(sp, "shots")
					sp["count"] = M{"type": "integer", "minimum": 0}
					scene["required"] = []any{"key", "scene", "count"}
				}
				if name != shape[kind] {
					props[name] = f
				}
			}
			if root != kind {
				props["parent"] = M{"type": "string"}
				props["position"] = M{"type": "integer"}
			}
			for _, k := range doc["required"].([]any) {
				if k != shape[kind] {
					row["required"] = append(row["required"].([]any), k)
				}
			}
			if kind == "shot" || kind == "block" {
				props["spokenChars"] = M{"type": "integer", "minimum": 0, "readOnly": true}
			}
			if kind == "shot" {
				delete(props, "duration")
				props["durationMs"] = M{"type": "integer", "minimum": 1, "maximum": maxDurationMs, "unit": "ms"}
			}
			if shape[kind] != "" {
				props["childCount"] = M{"type": "integer"}
				if kind == "storyboard" {
					src = src["scenes"].(M)["items"].(M)["properties"].(M)
				}
				doc = src[shape[kind]].(M)["items"].(M)
			}
		}
	}
	for _, name := range []string{"notes", "comments", "notesJSON", "commentsJSON", "files", "types", "assets"} {
		row := rowSchema()
		p := row["properties"].(M)
		switch name {
		case "types", "assets":
			p["type"] = M{"type": "string"}
			p["data"] = M{"type": "object"}
		case "files":
		default:
			p["text"] = M{"type": "string"}
		}
		schemas[name] = row
	}
	return schemas
})

// A type may be registered before its first instance. Keep data namespaced:
// an asset can legitimately have its own id, key, version or type.
func assetFields(rd *docdb.Reader) M {
	schema := as[M](logicalSchemas()["assets"])
	fields := M{}
	schema["properties"].(M)["data"].(M)["properties"] = fields
	q := docdb.Query{Collection: "types", Limit: 500}
	for {
		page, err := rd.Find(q)
		must(err)
		for _, item := range page.Items {
			d, err := rd.Get(str(item, "id"))
			must(err)
			spec, _ := d["data"].(M)["data"].(M)
			props, _ := spec["properties"].(M)
			for _, k := range slices.Sorted(maps.Keys(props)) {
				p := props[k]
				if old, ok := fields[k]; ok && enc(old) != enc(p) {
					prev, _ := old.(M)
					cur, _ := p.(M)
					if typ := str(prev, "type"); typ != "" && typ == str(cur, "type") {
						fields[k] = M{"type": typ}
					} else {
						fields[k] = M{}
					}
					continue
				}
				fields[k] = p
			}
		}
		if !page.HasMore {
			return schema
		}
		q.Cursor = page.Next
	}
}
