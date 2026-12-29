package docdb

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Output is applied after authorization, execution and pagination. JSONOut,
// when set, gets the very same result as compact JSON (one record per line).
// It is a trusted host option, never a path accepted from a query.
type Output struct {
	Format  string
	Pretty  bool
	JSONOut io.Writer
}

// Result describes one already-authorized response. Only Value is serialized
// for JSON. The other fields provide context for the human/agent display.
type Result struct {
	Op, At, ID string
	CountOnly  bool
	Value      any
}

func (o Output) Validate() error {
	switch o.Format {
	case "", "json":
	case "agent":
		if o.Pretty {
			return fmt.Errorf("--pretty only applies to JSON")
		}
	default:
		return fmt.Errorf("expected format json or agent")
	}
	return nil
}

func (o Output) Write(w io.Writer, result Result) error {
	if err := o.Validate(); err != nil {
		return err
	}
	var buf bytes.Buffer
	dst := w
	buffered := o.Format == "agent" || o.JSONOut != nil
	if buffered {
		dst = &buf
	}
	enc := json.NewEncoder(dst)
	enc.SetEscapeHTML(false)
	if o.Pretty && !buffered {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(result.Value); err != nil {
		return err
	}
	if !buffered {
		return nil
	}
	if o.JSONOut != nil {
		n, err := o.JSONOut.Write(buf.Bytes())
		if err == nil && n != buf.Len() {
			err = io.ErrShortWrite
		}
		if err != nil {
			return fmt.Errorf("JSON output: %w", err)
		}
	}
	if o.Format == "agent" {
		var value Doc
		dec := json.NewDecoder(&buf)
		dec.UseNumber()
		if err := dec.Decode(&value); err != nil {
			return err
		}
		_, err := io.WriteString(w, renderAgent(result, value))
		return err
	}
	if o.Pretty {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, buf.Bytes(), "", "  "); err != nil {
			return err
		}
		_, err := pretty.WriteTo(w)
		return err
	}
	_, err := buf.WriteTo(w)
	return err
}

// Tags and attribute names are fixed by the renderer. Documents, IDs, field
// names, errors and cursors are untrusted values, never markup. A table cell
// occupies one line. Escape literal pipes even inside JSON subdocuments.
var agentText = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;",
	"|", `\u007c`, "\ufffe", `\ufffe`, "\uffff", `\uffff`, "\u0085", `\u0085`, "\u2028", `\u2028`, "\u2029", `\u2029`)

func cell(v any) string {
	s, ok := v.(string)
	if !ok {
		return agentText.Replace(encodedString(v))
	}
	// Distinguish missing (empty cell), null, numbers and string lookalikes.
	if s == "" || strings.TrimSpace(s) != s || strings.ContainsAny(s, "\\\"|") ||
		strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") || json.Valid([]byte(s)) ||
		strings.IndexFunc(s, func(r rune) bool { return r < 32 }) >= 0 {
		return agentText.Replace(encodedString(s))
	}
	return agentText.Replace(s)
}

func attr(b *strings.Builder, name string, v any) {
	s, ok := v.(string)
	if !ok {
		s = encodedString(v)
	}
	s = strings.ToValidUTF8(s, "\ufffd")
	if strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == '\\' }) >= 0 {
		s = strconv.Quote(s)
		s = s[1 : len(s)-1]
	}
	fmt.Fprintf(b, ` %s="%s"`, name, strings.ReplaceAll(agentText.Replace(s), `"`, "&quot;"))
}

func agentTag(op string) string {
	switch op {
	case "find", "query", "search", "get", "context", "refs", "basis", "aggregate", "describe",
		"diff", "diff-fields", "history", "versions", "raw", "status", "stats", "check",
		"revision", "save", "session", "receipt", "review", "commit", "restore", "restore-fields",
		"repair-config", "recover", "refresh", "rebuild", "demo", "init", "version", "error":
		return op
	}
	return "result"
}

func renderAgent(r Result, m Doc) string {
	var b strings.Builder
	tag := agentTag(r.Op)
	b.WriteString("<" + tag)
	if v := str(m["at"]); v != "" && m["ok"] == true {
		r.At = v
	}
	if r.At != "" {
		attr(&b, "at", r.At)
	}
	if r.ID != "" {
		attr(&b, "target", r.ID)
	}
	_, host := m["api"]
	if host {
		if tag == "result" {
			attr(&b, "op", r.Op)
		}
		for _, k := range []string{"commit", "warning"} {
			if val, ok := m[k]; ok {
				attr(&b, k, val)
			}
		}
	}
	if tag == "error" {
		if e, ok := m["error"].(Doc); ok {
			m = e
		}
		if msg, ok := m["error"].(string); ok {
			m["message"] = msg
			delete(m, "error")
		}
	} else if m["ok"] == true {
		if d, ok := m["data"].(Doc); ok {
			m = d
		}
	}
	if tag == "get" && !host {
		if d, ok := m["data"].(Doc); ok && str(m["id"]) != "" && str(m["id"]) == str(d["id"]) {
			delete(d, "id")
		}
	}

	items, paged := m["items"].([]any)
	if paged {
		delete(m, "items")
	}
	for _, k := range []string{"code", "id", "collection", "from", "to", "total", "saved", "indexReady", "pathCount", "hasMore", "next", "incomplete", "truncated", "revision"} {
		if v, ok := m[k]; ok {
			if v != nil && (k != "hasMore" || v != false) {
				attr(&b, k, v)
			}
			delete(m, k)
		}
	}
	if paged {
		if r.CountOnly {
			attr(&b, "countOnly", true)
		} else {
			attr(&b, "returned", len(items))
		}
		switch tag {
		case "context", "find":
			if !host {
				flattenRows(items, "data")
			}
		case "aggregate":
			flattenRows(items, "group", "metrics")
		}
		sharedFields(&b, items)
	}
	b.WriteString(">\n")
	if tag == "describe" {
		if fields, ok := m["fields"].(Doc); ok {
			rows := make([]any, 0, len(fields))
			for _, k := range keys(fields) {
				spec, _ := fields[k].(Doc)
				if spec == nil {
					spec = Doc{"value": fields[k]}
				}
				spec["field"] = k
				rows = append(rows, spec)
			}
			writeRows(&b, rows)
			delete(m, "fields")
		}
	}
	if tag == "basis" {
		if ref, ok := m["reference"].(Doc); ok {
			if d, ok := m["data"].(Doc); host && ok && str(ref["to"]) != "" && d["id"] == ref["to"] {
				// "to" already identifies the original. Retain any different
				// custom identity and the full digest on the edge.
				delete(d, "id")
			}
			writeFields(&b, ref)
			delete(m, "reference")
		}
	}
	if tag == "get" && !host || tag == "basis" {
		if d, ok := m["data"].(Doc); ok {
			delete(m, "data")
			if refs, ok := m["references"].([]any); ok && len(refs) > 0 && tag == "get" {
				if duplicatesReferences(d["refs"], refs) {
					delete(d, "refs")
				}
				b.WriteString("<references>\n")
				writeRows(&b, refs)
				b.WriteString("</references>\n")
				delete(m, "references")
			}
			writeFields(&b, m)
			m = nil
			label := "data"
			if tag == "basis" {
				label = "original"
			}
			b.WriteString("<" + label + ">\n")
			writeFields(&b, d)
			b.WriteString("</" + label + ">\n")
		}
	}
	if tag == "diff" {
		for _, name := range []string{"files", "objects"} {
			if rows, ok := m[name].([]any); ok {
				delete(m, name)
				if len(rows) > 0 {
					b.WriteString("<" + name + ">\n")
					writeRows(&b, rows)
					b.WriteString("</" + name + ">\n")
				}
			}
		}
	}
	writeFields(&b, m)
	if tag == "refs" {
		writePaths(&b, items)
	}
	writeRows(&b, items)
	b.WriteString("</" + tag + ">\n")
	return b.String()
}

// A get may contain both the stored edge list and its resolved version.
// Keep the raw list if even one edge carries extra data or differs in order.
func duplicatesReferences(raw any, refs []any) bool {
	rows, ok := raw.([]any)
	if !ok || len(rows) != len(refs) {
		return false
	}
	for i, v := range refs {
		link, ok := v.(Doc)
		if !ok || str(link["kind"]) == "" || str(link["to"]) == "" {
			return false
		}
		want := Doc{"kind": link["kind"], "target": link["to"]}
		if basis, ok := link["basis"]; ok {
			want["basis"] = basis
		}
		if !same(rows[i], want) {
			return false
		}
	}
	return true
}

// Flatten only structural wrappers. If any record would hide another
// column, keep the original nested objects throughout this page.
func flattenRows(items []any, wrappers ...string) {
	for _, v := range items {
		row, _ := v.(Doc)
		seen := map[string]bool{}
		for _, wrapper := range wrappers {
			fields, _ := row[wrapper].(Doc)
			for k := range fields {
				if _, ok := row[k]; ok || seen[k] {
					return
				}
				seen[k] = true
			}
		}
	}
	for _, v := range items {
		row, _ := v.(Doc)
		for _, wrapper := range wrappers {
			if fields, ok := row[wrapper].(Doc); ok {
				delete(row, wrapper)
				for k, val := range fields {
					row[k] = val
				}
			}
		}
	}
}

func sharedFields(b *strings.Builder, items []any) {
	if len(items) < 2 {
		return
	}
	first, _ := items[0].(Doc)
	for _, k := range []string{"collection", "parent", "path", "chapter", "episode", "field", "reason", "match"} {
		val := first[k]
		switch val.(type) {
		case string, json.Number:
		default:
			continue
		}
		common := true
		for _, v := range items[1:] {
			row, _ := v.(Doc)
			if row[k] != val {
				common = false
				break
			}
		}
		if !common {
			continue
		}
		attr(b, k, val)
		for _, v := range items {
			delete(v.(Doc), k)
		}
	}
}

func writeFields(b *strings.Builder, d Doc) {
	for _, k := range keys(d) {
		b.WriteString(cell(k))
		b.WriteString(": ")
		b.WriteString(cell(d[k]))
		b.WriteByte('\n')
	}
}

// A multi-hop traversal repeats long evidence digests. List each distinct
// visible edge once and use its one-based position in the per-row via path.
func writePaths(b *strings.Builder, items []any) {
	seen := map[string]int{}
	var edges []any
	for _, v := range items {
		row, _ := v.(Doc)
		via, _ := row["via"].([]any)
		for j, link := range via {
			k := encodedString(link)
			if seen[k] == 0 {
				seen[k] = len(edges) + 1
				if edge, ok := link.(Doc); ok {
					edge["#"] = seen[k]
				}
				edges = append(edges, link)
			}
			via[j] = seen[k]
		}
	}
	if len(edges) > 0 {
		b.WriteString("<edges>\n")
		writeRows(b, edges)
		b.WriteString("</edges>\n")
	}
}

// Use a compact table only if it will not expand a sparse result into a
// quadratic number of empty cells.
func writeRows(b *strings.Builder, items []any) {
	if len(items) == 0 {
		return
	}
	fields := map[string]bool{}
	cells := 0
	for _, v := range items {
		row, ok := v.(Doc)
		if !ok {
			fields = nil
			break
		}
		for k := range row {
			fields[k] = true
		}
		cells += len(row)
	}
	if len(fields) == 0 || len(fields)*len(items) > 2*cells {
		for _, v := range items {
			b.WriteString(cell(v) + "\n")
		}
		return
	}
	if len(fields) == 2 && fields["id"] && fields["text"] && cells == 2*len(items) {
		for _, v := range items {
			row := v.(Doc)
			id := strings.ReplaceAll(cell(row["id"]), "]", `\u005d`)
			fmt.Fprintf(b, "[%s] %s\n", id, cell(row["text"]))
		}
		return
	}
	var cols []string
	for _, k := range []string{"#", "id", "from", "kind", "to", "status", "basis", "key", "collection", "parent", "offset", "title", "field", "type", "source"} {
		if fields[k] {
			cols = append(cols, k)
			delete(fields, k)
		}
	}
	cols = append(cols, keys(fields)...)
	for j, k := range cols {
		if j > 0 {
			b.WriteByte('|')
		}
		b.WriteString(cell(k))
	}
	b.WriteByte('\n')
	for _, v := range items {
		row := v.(Doc)
		for j, k := range cols {
			if j > 0 {
				b.WriteByte('|')
			}
			if val, ok := row[k]; ok {
				b.WriteString(cell(val))
			}
		}
		b.WriteByte('\n')
	}
}
