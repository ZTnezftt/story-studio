package docdb

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestDetachedRecordsAndModel(t *testing.T) {
	base := reports(t)
	view := &Worktree{i: base.i}
	old := []byte("[{\"id\":\"r1\",\"title\":\"earlier\",\"pages\":3}]")
	before, err := view.WithRecords(map[string][]byte{"reports": old})
	if err != nil {
		t.Fatal(err)
	}
	old[0] = '!'
	if b, err := before.Read("reports"); err != nil || b[0] != '[' {
		t.Fatal("accepted external mutation", err)
	}
	if _, e := before.Admin().Get("private1"); !errors.Is(e, ErrNotFound) {
		t.Fatal("record from omitted file", e)
	}
	if _, e := view.Admin().Get("private1"); e != nil {
		t.Fatal("source changed", e)
	}
	for _, p := range []string{configName, "report.schema", "not-managed", "../reports"} {
		if _, e := view.WithRecords(map[string][]byte{p: old}); e == nil {
			t.Fatal("allowed non-record replacement", p)
		}
	}
	row := runRead(t, before.Reader(), Doc{"op": "get", "id": "r1"})
	if row["data"].(Doc)["title"] != "earlier" {
		t.Fatal(row)
	}
	names := map[string]Doc{"reports": {"properties": Doc{"title": Doc{"type": "string"}}}}
	header := Doc{"at": 3, "api": 1}
	model := ReadModel{Key: "saved", Schemas: names, Header: header, Project: func(col string, d Doc, _ int) Doc {
		if col == "private" || strings.Contains(encodedString(d), "private1") {
			t.Fatal("saw private input")
		}
		d["renamed"] = d["title"]
		delete(d, "title")
		return Doc{"id": d["id"], "title": d["renamed"]}
	}}
	scoped, err := base.WithModel(model)
	if err != nil {
		t.Fatal(err)
	}
	header["at"] = 9
	names["reports"]["properties"].(Doc)["title"].(Doc)["type"] = "integer"
	out, err := scoped.Execute(Doc{"op": "get", "id": "r1"})
	if err != nil || out["at"] != 3 || out["data"].(Doc)["title"] != "水质简报" {
		t.Fatal(out, err)
	}
	out["data"].(Doc)["title"] = "changed"
	if runRead(t, scoped, Doc{"op": "get", "id": "r1"})["title"] != "水质简报" {
		t.Fatal("row cache was mutable")
	}
	if runRead(t, base, Doc{"op": "get", "id": "r1"})["data"].(Doc)["title"] != "水质简报" {
		t.Fatal("mutated native input")
	}
	if scoped.catalog("reports")["title"].Type != "string" {
		t.Fatal("schema cache was mutable")
	}
	for _, q := range []Doc{{"op": "get", "id": "private1"}, {"op": "find", "collection": "private"}, {"op": "find", "collection": "reports", "select": []string{"pages"}}} {
		if _, err := scoped.Execute(q); err == nil {
			t.Fatal(q)
		}
	}
	first := Doc{"op": "find", "collection": "reports", "limit": 1}
	cursor := runRead(t, scoped, first)["next"]
	first["cursor"] = cursor
	if _, err := base.Execute(first); !errors.Is(err, ErrInvalidCursor) {
		t.Fatal("model cursor valid outside model", err)
	}
	model.Key = "other"
	other, err := base.WithModel(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Execute(first); !errors.Is(err, ErrInvalidCursor) {
		t.Fatal(err)
	}
}

func TestModelPageBudget(t *testing.T) {
	src := reports(t)
	r, err := src.WithModel(ReadModel{Key: "s", Header: Doc{"info": strings.Repeat("x", 240)}, Project: func(_ string, d Doc, _ int) Doc { return d },
		PageRow: func(_ string, d Doc) Doc { d["host"] = strings.Repeat("a", 330); return d }})
	if err != nil {
		t.Fatal(err)
	}
	q := Doc{"op": "find", "collection": "reports", "maxBytes": 1024}
	seen := 0
	for {
		out, e := r.Execute(q)
		if e != nil || len(encoded(out))+1 > 1024 {
			t.Fatal(out, e)
		}
		data := out["data"].(Doc)
		items := data["items"].([]Doc)
		if (seen == 0 && len(items) != 1) || len(items) == 0 {
			t.Fatal(data)
		}
		for _, item := range items {
			seen++
			if item["id"] != fmt.Sprintf("r%d", seen) {
				t.Fatal(item)
			}
		}
		if data["next"] == nil {
			break
		}
		q["cursor"] = data["next"]
	}
	if seen != 3 {
		t.Fatal("expected all rows", seen)
	}
}
