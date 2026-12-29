package docdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func reports(t *testing.T) *Reader {
	t.Helper()
	i := validIndex(t, files{
		configName:      []byte(`{"version":1,"collections":{"reports":{"files":"reports","path":"$[*]","schema":"report.schema"},"empty":{"files":"empty","path":"$[*]","schema":"report.schema"},"private":{"scope":"internal","files":"notes"}}}`),
		"report.schema": []byte(`{"type":"object","properties":{"id":{"type":"string"},"title":{"type":"string"},"pages":{"type":"integer","unit":"page"},"state":{"type":"string","enum":["draft","published"]},"tags":{"type":"array","items":{"type":"string"}},"unused":{"type":"string"}}}`),
		"reports": []byte(`[
			{"id":"r1","title":"水质简报","pages":12,"state":"published","tags":["水质"],"parts":[{"k":"a","n":1},{"k":"b","n":2}]},
			{"id":"r2","title":"季度报告","pages":13,"state":"published","parts":[{"k":"a","n":2}],"refs":[{"kind":"cites","target":"r1"},{"kind":"secret","target":"private1"}]},
			{"id":"r3","title":"备忘","state":"draft","refs":[{"kind":"cites","target":"r2"}]}]`),
		"empty": []byte("[]"),
		"notes": []byte(`{"id":"private1","secret":"never publish","refs":[{"kind":"cites","target":"r1"}]}`),
	})
	return reader(i, nil, false, nil)
}

func runRead(t *testing.T, r *Reader, d Doc) Doc {
	t.Helper()
	result, err := r.Execute(d)
	if err != nil || result["ok"] != true {
		t.Fatalf("%v: %v, %v", d, result, err)
	}
	return result["data"].(Doc)
}

func TestReadContract(t *testing.T) {
	r := reports(t)
	describe := runRead(t, r, Doc{"op": "describe"})
	if strings.Contains(encodedString(describe), "private") {
		t.Fatal(describe)
	}
	fields := runRead(t, r, Doc{"op": "describe", "collection": "reports"})["fields"].(fieldCatalog)
	if fields["pages"].Unit != "page" || fields["unused"].Source != "schema" || fields["parts.k"].Source != "observed" {
		t.Fatal(fields)
	}
	fields["state"].Enum[0] = "overwritten"
	if r.catalog("reports")["state"].Enum[0] == "overwritten" {
		t.Fatal("mutable cache")
	}
	for _, v := range []struct{ raw, code, path string }{
		{`{"op":"find","collection":"empty","where":{"page":1}}`, "UNKNOWN_FIELD", "/where/page"},
		{`{"op":"find","collection":"reports","where":{"pages":{">":"12"}}}`, "TYPE_MISMATCH", "/where/pages/>"},
		{`{"op":"find","collection":"reports","selet":["title"]}`, "UNKNOWN_ARGUMENT", "/selet"},
		{`{"op":"find","collection":"reports","select":["parts","parts.k"]}`, "INVALID_ARGUMENT", "/select/1"},
		{`{"op":"find","collection":"reports","where":{"parts.k":"b"}}`, "INVALID_ARGUMENT", "/where/parts.k"},
		{`{"op":"find","collection":"reports","where":{"pages":{"$gt":9}}}`, "UNKNOWN_OPERATOR", "/where/pages/$gt"},
		{`{"op":"find","collection":"reports","where":{"state":"invalid"}}`, "INVALID_ARGUMENT", "/where/state"},
		{`{"op":"find","collection":"reports","link":{"direction":"in","to":"r1"}}`, "UNKNOWN_ARGUMENT", "/link/to"},
		{`{"op":"aggregate","collection":"reports","metrics":{"pages":{"sum":"pages"}}}`, "MISSING_VALUE", "/metrics/pages/sum"},
		{`{"op":"find","collection":"reports","where":{"$or":[{"titles":1}]}}`, "UNKNOWN_FIELD", "/where/$or/0/titles"},
		{`{"op":"find","collection":"reports","search":{"$regex":".*"}}`, "UNKNOWN_ARGUMENT", "/search/$regex"},
		{`{"op":"basis","from":"r2","to":"r1","kind":"cites"}`, "UNPINNED", ""},
		{`{"op":"get","id":"r1","at":"v8"}`, "INVALID_ARGUMENT", "/at"},
		{`{"op":"delete","id":"r1"}`, "UNKNOWN_OPERATION", "/op"},
	} {
		var m Doc
		if err := Decode([]byte(v.raw), &m); err != nil {
			t.Fatal(err)
		}
		_, err := r.Execute(m)
		var re *RequestError
		if !errors.As(err, &re) || re.Code != v.code || re.Path != v.path {
			t.Errorf("%s: %v", v.raw, err)
		}
		if v.path == "/where/page" && (re == nil || re.Unit != "page" || re.Expected != "integer" || len(re.Suggestions) != 1 || re.Suggestions[0] != "pages") {
			t.Error(re)
		}
	}
	for _, req := range []Doc{{"op": "get", "id": "private1"}, {"op": "find", "collection": "private"}, {"op": "describe", "collection": "private"}, {"op": "basis", "from": "r2", "to": "private1", "kind": "secret"}} {
		if _, err := r.Execute(req); !errors.Is(err, ErrNotFound) {
			t.Error(req, err)
		}
	}
}

func TestReadSelection(t *testing.T) {
	r := reports(t)
	for _, v := range []struct {
		where Doc
		want  string
	}{
		{Doc{"pages": Doc{"exists": false}}, "r3"},
		{Doc{"pages": Doc{"!=": 13}}, "r1"},
		{Doc{"pages": Doc{">": 100}}, ""},
		{Doc{"pages": Doc{">=": 12, "<": 14}}, "r1,r2"},
		{Doc{"unused": Doc{"exists": true}}, ""},
		{Doc{"tags": Doc{"has": "水质"}, "title": Doc{"contains": "简报"}}, "r1"},
		{Doc{"parts": Doc{"elem": Doc{"k": "a", "n": 2}}}, "r2"},
		{Doc{"$not": Doc{"state": Doc{"in": []string{"published"}}}}, "r3"},
		{Doc{"$or": []Doc{{"state": "draft"}, {"pages": 13}}}, "r2,r3"},
	} {
		data := runRead(t, r, Doc{"op": "find", "collection": "reports", "where": v.where})
		var ids []string
		for _, v := range data["items"].([]Doc) {
			ids = append(ids, v["id"].(string))
		}
		if strings.Join(ids, ",") != v.want {
			t.Errorf("where=%v got %v", v.where, ids)
		}
	}
	items := runRead(t, r, Doc{"op": "find", "collection": "reports", "search": "水质", "select": []string{"parts.k"}})["items"].([]Doc)
	if len(items) != 1 || items[0]["match"] != "水质" || encodedString(items[0]["data"]) != `{"parts":[{"k":"a"},{"k":"b"}]}` {
		t.Fatal(items)
	}
	for _, query := range []Doc{
		{"op": "get", "id": "r2"}, {"op": "refs", "id": "r1", "direction": "in", "depth": 3},
		{"op": "find", "collection": "reports", "select": []string{"refs.kind"}},
	} {
		out := runRead(t, r, query)
		if s := encodedString(out); strings.Contains(s, "secret") || strings.Contains(s, "private1") {
			t.Fatal(out)
		}
	}
	if page := runRead(t, r, Doc{"op": "refs", "id": "r1", "direction": "in", "depth": 2}); page["total"] != 2 {
		t.Fatal(page)
	}
	if page := runRead(t, r, Doc{"op": "find", "collection": "reports", "link": Doc{"direction": "out", "to": "r1", "kind": "cites", "status": "untracked"}}); page["total"] != 1 {
		t.Fatal(page)
	}
	if page := runRead(t, r, Doc{"op": "context", "id": "r2", "before": 1, "after": 0, "select": []string{"title"}}); page["total"] != 2 || page["items"].([]Doc)[0]["offset"] != -1 {
		t.Fatal(page)
	}
}

func TestReadReferencePathTie(t *testing.T) {
	i := validIndex(t, files{
		configName: []byte(`{"version":1,"collections":{"docs":{"files":"docs","path":"$[*]"}}}`),
		"docs": []byte(`[
			{"id":"s","refs":[{"target":"b","kind":"z"},{"target":"a","kind":"k"}]},
			{"id":"b","refs":[{"target":"t","kind":"q"}]},
			{"id":"a","refs":[{"target":"t","kind":"q"}]},
			{"id":"t"}]`),
	})
	r := reader(i, nil, false, nil)
	for _, v := range []struct{ id, direction, last string }{{"s", "out", "t"}, {"t", "in", "s"}} {
		got := runRead(t, r, Doc{"op": "refs", "id": v.id, "direction": v.direction, "depth": 2})["items"].([]Doc)
		if len(got) != 3 || got[0]["id"] != "a" || got[2]["id"] != v.last || strings.Contains(encodedString(got[2]["via"]), `"b"`) {
			t.Fatal(got)
		}
	}
	if native, err := r.Refs("s", RefQuery{Direction: "outgoing"}); err != nil || native.Items[0]["id"] != "b" {
		t.Fatal("changed native view", native, err)
	}
}

func TestReadAggregationPagination(t *testing.T) {
	r := reports(t)
	q := Doc{"op": "aggregate", "collection": "reports", "where": Doc{"state": "published"}, "groupBy": []string{"state"}, "metrics": Doc{"documents": Doc{"count": true}, "pages": Doc{"sum": "pages"}}}
	if s := encodedString(runRead(t, r, q)["items"]); s != `[{"group":{"state":"published"},"metrics":{"documents":2,"pages":25}}]` {
		t.Fatal(s)
	}
	q["collection"] = "empty"
	delete(q, "groupBy")
	if s := encodedString(runRead(t, r, q)["items"]); s != `[{"group":{},"metrics":{"documents":0,"pages":0}}]` {
		t.Fatal(s)
	}
	q = Doc{"op": "find", "collection": "reports", "limit": 1, "sort": []string{"-pages"}}
	for j, id := range []string{"r2", "r1", "r3"} {
		p := runRead(t, r, q)
		if p["items"].([]Doc)[0]["id"] != id || (p["next"] == nil) != (j == 2) {
			t.Fatal(p)
		}
		q["cursor"] = p["next"]
		if j == 0 {
			q["limit"] = 2
			if _, err := r.Execute(q); !errors.Is(err, ErrInvalidCursor) {
				t.Fatal(err)
			}
			q["limit"] = 1
			if _, err := reader(r.i, nil, true, nil).Execute(q); !errors.Is(err, ErrInvalidCursor) {
				t.Fatal(err)
			}
		}
	}
}

func TestReadAllMatchesAndBudget(t *testing.T) {
	rows := make([]Doc, 601)
	for i := range rows {
		rows[i] = Doc{"id": fmt.Sprintf("d%03d", i), "text": strings.Repeat("长句", 50), "n": 2}
	}
	idx := validIndex(t, files{configName: []byte(`{"version":1,"collections":{"docs":{"files":"docs","path":"$[*]"}}}`), "docs": encoded(rows)})
	r := reader(idx, nil, false, nil)
	d := runRead(t, r, Doc{"op": "aggregate", "collection": "docs", "limit": 1, "metrics": Doc{"s": Doc{"sum": "n"}}})
	if !strings.Contains(encodedString(d), `"s":1202`) {
		t.Fatal(d)
	}
	q := Doc{"op": "find", "collection": "docs", "maxBytes": 1024, "select": []string{"text"}}
	count := 0
	for {
		page, err := r.Execute(q)
		if err != nil || len(encoded(page))+1 > 1024 {
			t.Fatal(err, page)
		}
		d := page["data"].(Doc)
		for _, item := range d["items"].([]Doc) {
			if item["id"] != rows[count]["id"] {
				t.Fatal("gap", count)
			}
			count++
		}
		if d["next"] == nil {
			break
		}
		q["cursor"] = d["next"]
	}
	if count != 601 {
		t.Fatal(count)
	}
}

func TestReadIntegerBounds(t *testing.T) {
	for _, v := range []struct{ ns, code string }{
		{`[{"id":"a","n":9223372036854775807},{"id":"b","n":1}]`, "OVERFLOW"},
		{`[{"id":"a","n":-9223372036854775808},{"id":"b","n":-1}]`, "OVERFLOW"},
		{`[{"id":"a","n":1.5}]`, "TYPE_MISMATCH"},
	} {
		i := validIndex(t, files{configName: []byte(`{"version":1,"collections":{"docs":{"files":"docs","path":"$[*]"}}}`), "docs": []byte(v.ns)})
		_, err := reader(i, nil, false, nil).Execute(Doc{"op": "aggregate", "collection": "docs", "metrics": Doc{"n": Doc{"sum": "n"}}})
		var e *RequestError
		if !errors.As(err, &e) || e.Code != v.code {
			t.Error(err)
		}
	}
}

func TestReadConcurrentScope(t *testing.T) {
	r := reports(t)
	var wg sync.WaitGroup
	for j := 0; j < 8; j++ {
		wg.Go(func() {
			for n := 0; n < 20; n++ {
				if _, err := r.Execute(Doc{"op": "find", "collection": "reports", "where": Doc{"pages": Doc{">": json.Number("0")}}}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}
