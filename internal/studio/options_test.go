package studio

import (
	"strings"
	"testing"
)

func TestRejectIgnoredOptions(t *testing.T) {
	s := project(t)
	a := seed(t, s, false)
	for _, tc := range []struct {
		op, field string
		value     any
		hint      string
	}{
		{"export", "preveiw", true, "preview"},
		{"export", "preview", "yes", "preview"},
		{"export", "preview", nil, "preview"},
		{"export", "format", false, "format"},
		{"export", "target", nil, "target"},
		{"export", "at", "1", "at"},
		{"release", "preview", true, "preview"},
		{"impact", "offset", 2, "cursor"},
		{"graph", "offset", 0, "cursor"},
		{"graph", "query", M{"collection": "notes"}, "query"},
		{"graph", "version", 1, "version"},
		{"impact", "collection", "shotz", "collection"},
		{"impact", "groupBy", "act", "groupBy"},
		{"impact", "locate", "yes", "locate"},
		{"impact", "countOnly", "false", "countOnly"},
		{"graph", "kinds", []any{nil}, "kinds"},
		{"graph", "direction", false, "direction"},
		{"refs", "version", -1, "version"},
		{"search", "kind", true, "kind"},
		{"changes", "scan", 1, "scan"},
		{"history", "limits", 4, "limits"},
	} {
		t.Run(tc.op+"-"+tc.field, func(t *testing.T) {
			req := M{"op": tc.op, tc.field: tc.value}
			switch tc.op {
			case "graph", "refs", "history", "release":
				req["target"] = a.b9
			case "search":
				req["q"] = "对白"
			}
			r := s.Run(req)
			e, ok := r["error"].(Failure)
			if !ok || e.Code != "INVALID_REQUEST" || !strings.Contains(e.Message, tc.field) || !strings.Contains(e.Message, tc.hint) {
				t.Fatalf("field %q: %v", tc.field, r["error"])
			}
		})
	}
	if integer(call(t, s, "impact", M{"collection": "shots", "limit": 0}), "total") != 0 {
		t.Fatal("unexpected change")
	}
	current := call(t, s, "refs", M{"target": a.b9})
	if enc(call(t, s, "refs", M{"target": a.b9, "version": 0})) != enc(current) {
		t.Fatal("lost latest-version default")
	}
	call(t, s, "graph", M{"target": a.b9, "kinds": []string{"audio"}, "depth": 1})
	call(t, s, "search", M{"q": "对白", "offset": 1})
}
