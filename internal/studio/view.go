package studio

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"story.studio/headless/third_party/docdb"
)

// Never modify an event's original receipt. A later retry in this same
// process must still return the full original map, including assigned IDs.
func compactWrite(data M, preview bool) M {
	out := maps.Clone(data)
	if plan, ok := data["plan"].(M); ok {
		out["plan"] = compactWrite(plan, true)
	}
	if proposed, ok := data["proposed"].(M); ok {
		out["proposed"] = compactWrite(proposed, true)
	}
	if _, ok := data["keys"]; ok {
		delete(out, "keys")
		if preview {
			delete(out, "id")
		}
	}
	return out
}

// Suppress only a verified echo of newly supplied note text. Preserve
// references, protection, warnings, and the full before/after of revisions.
func compactPreview(r, data M) {
	plan, _ := data["plan"].(M)
	written, _ := plan["written"].([]M)
	list, target := "edits", "target"
	if r["op"] == "save" {
		list, target = "ops", "id"
	}
	edits, _ := r[list].([]any)
	if len(written) == 0 || len(edits) != len(written) {
		return
	}
	rows := slices.Clone(written)
	for i, w := range rows {
		edit, _ := edits[i].(M)
		set, _ := edit["set"].(M)
		after, _ := w["after"].(M)
		text, ok := after["text"].(string)
		path, _ := w["id"].(string)
		if !ok || !strings.HasPrefix(path, "workspace/") || edit[target] != path || w["version"] != 1 || set["text"] != text {
			continue
		}
		item := maps.Clone(w)
		fields := maps.Clone(after)
		delete(fields, "text")
		delete(item, "baseHash")
		item["after"] = fields
		item["verifiedTextChars"] = utf8.RuneCountInString(text)
		rows[i] = item
	}
	plan["written"] = rows
}

func compactChanges(data M) {
	rows := data["items"].([]M)
	groups := []M{}
	for _, row := range rows {
		if len(groups) == 0 || groups[len(groups)-1]["commit"] != row["commit"] {
			groups = append(groups, M{"commit": row["commit"], "actor": row["actor"], "time": row["time"],
				"requestId": row["requestId"], "reason": row["reason"], "items": []M{}})
		}
		g := groups[len(groups)-1]
		item := maps.Clone(row)
		for _, key := range []string{"commit", "actor", "time", "requestId", "reason"} {
			delete(item, key)
		}
		g["items"] = append(g["items"].([]M), item)
	}
	delete(data, "items")
	data["groups"] = groups
	if next, ok := data["next"].(M); ok {
		next = maps.Clone(next)
		next["view"] = "compact"
		data["next"] = next
	}
}

func compactRead(data M) M {
	obj := data["object"].(*Object)
	out := M{"id": obj.ID, "kind": obj.Kind, "version": obj.Version, "protected": obj.Protected}
	for _, k := range []string{"hash", "draftReview"} {
		if value, ok := data[k]; ok {
			out[k] = value
		}
	}
	if obj.Key != "" {
		out["key"] = obj.Key
	}
	if len(obj.Refs) != 0 {
		out["refCount"] = len(obj.Refs)
	}
	for _, k := range []string{"at", "formalVersion"} {
		if v, ok := data[k]; ok {
			out[k] = v
		}
	}
	if notes, ok := data["referencedNotes"].([]M); ok {
		refs := make([]M, len(notes))
		for i, note := range notes {
			ref := maps.Clone(note)
			delete(ref, "text")
			delete(ref, "hash")
			delete(ref, "currentHash")
			refs[i] = ref
		}
		out["referencedNotes"] = refs
	}
	if b, ok := data["basis"].(checkoutBasis); ok {
		out["at"] = b.At
	}
	if p, ok := data["product"].(M); ok {
		out["content"] = compactProduct(p)
	} else if tree, ok := data["tree"].(M); ok {
		out["content"] = tree
	} else if text, ok := obj.Fields["text"].(string); ok && (obj.Kind == "note" || obj.Kind == "comment") {
		out["text"] = text
		if strings.HasPrefix(obj.ID, "workspace/drafts/剧本/") && strings.HasSuffix(obj.ID, ".json") {
			if draft, err := Parse([]byte(text)); err == nil {
				if episode, ok := draft["episode"].(M); ok {
					delete(out, "text")
					delete(draft, "episode")
					delete(draft, "basis")
					out["episode"] = episode
					if len(draft) != 0 {
						out["details"] = draft
					}
				}
			}
		}
	} else {
		out["fields"] = obj.Fields
		if len(obj.Children) > 0 {
			out["childCount"] = len(obj.Children)
		}
	}
	return out
}

// Keep chapter/scene boundaries and all metadata. Only the hot leaf arrays
// become tuples. An optional final object carries speaker, delivery, tone,
// extra and any future fields verbatim. This view is never a productFile.
func compactProduct(p M) M {
	out := maps.Clone(p)
	switch p["format"] {
	case "novel/1":
		out["chapters"] = compactLeaves(p["chapters"].([]M), "paragraphs")
	case "screenplay/1":
		episodes := slices.Clone(p["episodes"].([]M))
		for i, e := range episodes {
			ep := maps.Clone(e)
			ep["scenes"] = compactLeaves(e["scenes"].([]M), "blocks")
			episodes[i] = ep
		}
		out["episodes"] = episodes
	}
	return out
}

func compactLeaves(parents []M, field string) []M {
	out := make([]M, len(parents))
	for i, parent := range parents {
		row := maps.Clone(parent)
		values := [][]any{}
		for _, leaf := range parent[field].([]M) {
			fields := maps.Clone(leaf)
			tuple := []any{fields["key"]}
			if field == "blocks" {
				tuple = append(tuple, fields["kind"])
				delete(fields, "kind")
			}
			tuple = append(tuple, fields["text"])
			delete(fields, "key")
			delete(fields, "text")
			if len(fields) > 0 {
				tuple = append(tuple, fields)
			}
			values = append(values, tuple)
		}
		row[field] = values
		out[i] = row
	}
	return out
}

// CompactReply projects a successful Store.Run result for the local CLI.
// It is applied only after the original receipt is saved and never feeds
// into the transaction or the request digest.
func CompactReply(r, full M) M {
	if full["ok"] != true {
		return full
	}
	out := maps.Clone(full)
	data := maps.Clone(full["data"].(M))
	switch r["op"] {
	case "read", "checkout":
		data = compactRead(data)
	case "save", "import", "preview", "validate", "submit", "adopt", "reject":
		data = compactWrite(data, false)
		compactPreview(r, data)
	case "receipt":
		record := maps.Clone(data["record"].(M))
		record["data"] = compactWrite(record["data"].(M), false)
		data["record"] = record
	case "changes":
		compactChanges(data)
	case "brief", "status":
		limit := integer(r, "limit")
		if limit == 0 {
			limit = 3
		}
		if r["op"] == "brief" {
			sampleBrief(data, limit)
		} else {
			sampleRows(data, "files", "pendingCount", data["files"].([]fileState), limit)
			sampleRows(data, "diagnostics", "diagnosticCount", data["diagnostics"].([]docdb.Diagnostic), limit)
			sampleGit(data, data["git"].(docdb.GitState), limit)
		}
	case "locate":
		items := slices.Clone(data["items"].([]M))
		for i, row := range items {
			items[i] = maps.Clone(row)
			delete(items[i], "baseHash")
		}
		data["items"] = items
	case "catalog":
		if r["fields"] == nil {
			items := slices.Clone(data["items"].([]M))
			for i, row := range items {
				item := M{}
				for _, key := range []string{"id", "key", "kind", "position", "version", "protected", "formal"} {
					if v, ok := row[key]; ok {
						item[key] = v
					}
				}
				if r["parent"] == nil {
					item["root"] = row["root"]
				}
				if fields, ok := row["data"].(M); ok && str(fields, "title") != "" {
					item["title"] = fields["title"]
				}
				items[i] = item
			}
			data["items"] = items
		}
	}
	out["data"] = data
	return out
}
