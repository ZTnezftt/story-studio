package skill

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestLocalTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var out bytes.Buffer
	run := func(args ...string) error { out.Reset(); return Run(args, &out) }
	if err := run("help"); err != nil {
		t.Fatal(err)
	}
	usage := out.String()
	for name := range tools {
		if !strings.Contains(usage, "--skill "+name+" ") {
			t.Error("missing help", name)
		}
	}
	tmp := t.TempDir()
	dst := filepath.Join(tmp, "selected-writer")
	if err := run("adapt", "../../examples/creative/ferry", dst, "--role", "screenplay", "--keep", "6", "--description", "渡口", "--explicit-only"); err != nil {
		t.Fatal(err)
	}
	if err := run("choose", "screenplay", "--skills", tmp); err != nil || !strings.Contains(out.String(), `"status":"choose"`) {
		t.Fatal(err, out.String())
	}
	if err := run("choose", "screenplay", "--skills", tmp, "--use", "selected-writer"); err != nil || !strings.Contains(out.String(), `"status":"selected"`) {
		t.Fatal(err, out.String())
	}
	if err := run("choose", "screenplay", "--skills", tmp, "--use", ""); err == nil {
		t.Fatal("empty explicit selection")
	}
	if err := run("adapt", "../../examples/creative/ferry", dst, "--role", "screenplay", "--keep", "6", "--description", "渡口"); err == nil {
		t.Fatal("overwrote a staged Skill")
	}
}
func TestDemoHandoff(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	tmp := t.TempDir()
	input := filepath.Join(tmp, "novel")
	script := filepath.Join(tmp, "screenplay")
	board := filepath.Join(tmp, "board")
	raw := `{"format":"novel/1","title":"雨","chapters":[{"title":"第1章 归来","paragraphs":[{"key":"p1","text":"甲抬头。"},{"key":"p2","text":"甲忙问：“是你？”"}]}]}`
	if err := os.WriteFile(input, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Run([]string{"demo", "screenplay", input, script, "--opening", input}, &out); err == nil || !strings.Contains(err.Error(), "首章编排") {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"demo", "screenplay", input, script}, {"demo", "storyboard", script, board}} {
		if err := Run(args, &out); err != nil {
			t.Fatal(err)
		}
		if err := Run(args, &out); err == nil {
			t.Fatal("overwrote output")
		}
	}
	content, err := os.ReadFile(board)
	if err != nil {
		t.Fatal(err)
	}
	var result M
	if err = json.Unmarshal(content, &result); err != nil {
		t.Fatal(err)
	}
	scene := rows(result["product"].(M), "scenes")[0]
	shots := rows(scene, "shots")
	if len(shots) != 1 || rows(shots[0], "audio")[0]["speaker"] != "甲" || len(rows(shots[0], "links")) != 3 || shots[0]["duration"] != nil {
		t.Error(string(content))
	}
}

func TestRebindPaging(t *testing.T) {
	const size = 1001
	for _, count := range []int{999, 1000, 1001} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			ids := make([]string, size)
			old, revised := make([]M, size), make([]M, size)
			for i := range ids {
				ids[i] = fmt.Sprintf("id%d", i)
				old[i] = M{"key": ids[i], "action": "明"}
				revised[i] = maps.Clone(old[i])
				if i < count {
					revised[i]["action"] = "暗"
				}
			}
			receipt := func(kind string, product M) M {
				return wire(M{"ok": true, "data": M{"basis": M{"target": kind, "at": 1, "editHead": "pinned"}, "object": M{"kind": kind, "id": kind, "basis": M{"target": "episode"}, "children": ids}, "product": product, "hash": "v1"}})
			}
			ep := receipt("episode", M{})
			board := receipt("storyboard", M{"scenes": []M{{"shots": old}}})
			var pages []int
			stale := false
			run := func(op string, r M) (M, error) {
				if op == "checkout" {
					if r["target"] == "episode" {
						return ep, nil
					}
					return board, nil
				}
				if op != "locate" || object(r, "basis")["editHead"] != "pinned" {
					t.Fatal(op, r)
				}
				keys := r["keys"].([]string)
				if stale && len(pages) == 1 {
					return nil, errors.New("INPUT_CHANGED")
				}
				pages = append(pages, len(keys))
				var items []M
				for _, k := range keys {
					items = append(items, M{"target": k, "root": "storyboard", "key": k, "base": 1, "baseHash": "v1"})
				}
				return M{"data": M{"items": items, "at": 1, "target": "storyboard"}}, nil
			}
			req, err := rebindRequest(run, ep, board, revised, "test", nil)
			want := []int{min(count, 1000)}
			if count > 1000 {
				want = append(want, count-1000)
			}
			if err != nil || !slices.Equal(pages, want) || len(rows(req, "edits")) != count {
				t.Fatal(pages, err)
			}
			if count > 1000 {
				pages = nil
				stale = true
				req, err = rebindRequest(run, ep, board, revised, "test", nil)
				if err == nil || err.Error() != "INPUT_CHANGED" || req != nil || !slices.Equal(pages, []int{1000}) {
					t.Fatal(err, pages)
				}
			}
		})
	}
}
