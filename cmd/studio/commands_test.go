package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"story.studio/headless/internal/studio"
)

func TestCommandDiscovery(t *testing.T) {
	var visible []string
	for _, group := range commands.groups {
		page, err := commands.help([]string{group.Name})
		if err != nil || len(page.Commands) == 0 || len(page.Commands) != len(group.Commands) {
			t.Fatal(group.Name, err)
		}
		for _, item := range page.Commands {
			if slices.Contains(visible, item.Name) {
				t.Fatalf("duplicate command %s", item.Name)
			}
			visible = append(visible, item.Name)
			c, err := commands.lookup(item.Name)
			if err != nil || c.Group != group.Name || item.Permission != c.Permission || item.Description != c.Description {
				t.Fatal(item, err)
			}
			if !slices.Contains([]string{"read", "write", "manage"}, c.Permission) {
				t.Fatalf("missing permission for %s", item.Name)
			}
			if (c.Handler == "native" && c.Permission == "read") != slices.Contains(commands.readOperations(), c.Name) {
				t.Fatal(c.Name)
			}
			paths := [][]string{{c.Name}}
			if c.Script != nil {
				for _, a := range c.Script.Actions {
					paths = append(paths, []string{c.Name, a.Name})
				}
			}
			for _, path := range paths {
				h, err := commands.help(path)
				if err != nil || h.Name != strings.Join(path, " ") || h.Description == "" || h.Example == "" {
					t.Fatal(path, err)
				}
				for _, format := range []string{"", "json", "agent"} {
					var out bytes.Buffer
					if err = h.write(&out, format); err != nil {
						t.Fatal(path, format, err)
					}
					if !strings.Contains(out.String(), h.Name) || strings.Contains(out.String(), "def run(") {
						t.Fatal(path, format, out.String())
					}
					if format == "json" && !json.Valid(out.Bytes()) {
						t.Fatal(path, out.String())
					}
				}
				have := map[string]bool{}
				for _, name := range h.Parameters {
					if have[name] {
						t.Fatalf("duplicate parameter %s/%s", h.Name, name)
					}
					have[name] = true
				}
				args := strings.TrimSpace(strings.TrimPrefix(h.Example, "studio DIR "+c.Name))
				if c.Script != nil {
					op, _, err := c.Script.parse(strings.Fields(args))
					if err != nil || len(path) == 2 && op != path[1] {
						t.Fatal(path, args, err)
					}
				} else if args != "" && !strings.HasPrefix(args, "@") {
					example, err := studio.Parse([]byte(strings.Trim(args, "'")))
					if err != nil {
						t.Fatal(path, err)
					}
					for k := range example {
						if !have[k] {
							t.Fatalf("%s does not advertise example key %q", h.Name, k)
						}
					}
				}
			}
		}
	}
	if len(visible) != len(commands.commands) {
		t.Fatal("unlisted commands")
	}
	for _, path := range [][]string{{"unknown"}, {"find", "extra"}, {"asset", "unknown"}, {"asset", "uses", "extra"}} {
		if _, err := commands.help(path); err == nil {
			t.Errorf("accepted help path %q", path)
		}
	}
}

func TestQueryDiscoveryMatchesStore(t *testing.T) {
	s := studio.Open(t.TempDir())
	defer s.Close()
	if out := s.Run(studio.M{"op": "init", "title": "命令注册"}); out["ok"] != true {
		t.Fatal(out)
	}
	info := s.Run(studio.M{"op": "describe"})["data"].(studio.M)
	for name, params := range info["operations"].(studio.M) {
		c, ok := commands.commands[name]
		if !ok || c.Handler != "native" || c.Group != "data" {
			t.Fatalf("missing query %s", name)
		}
		for _, param := range params.([]string) {
			if !slices.Contains(c.Parameters, param) {
				t.Fatal(name, param)
			}
		}
	}
	if _, err := prepare("catalog", `{"parant":"bad"}`); err == nil {
		t.Fatal("unknown CLI parameter ignored")
	}
	if _, err := prepare("", `{"op":"asset","action":"plan"}`); err == nil {
		t.Fatal("script accepted by NDJSON")
	}
	for _, op := range []string{"save", "lock", "renew", "unlock", "submit", "init", "sync", "snapshot", "serve", "asset", "media-upload", "media-select"} {
		if slices.Contains(commands.readOperations(), op) {
			t.Fatal("script may call " + op)
		}
	}
}

func TestScriptFlags(t *testing.T) {
	script := commands.commands["asset"].Script
	for _, line := range []string{
		"uses", "uses --count", "uses box --batch []", "uses box --rel", "uses box --role", "uses box --role invalid", "uses box --count --detail",
		"uses box --related --exact", "uses box --count=false", "uses box --episode 0", "shot 2 -1",
		"find box extra", "--edition v1 find --edition v2", "submit", "../../local.py", "uses box --related --related",
	} {
		if _, _, err := script.parse(strings.Fields(line)); err == nil {
			t.Errorf("accepted %s", line)
		}
	}
	batch := "[{\"name\":\"长剑\"}]"
	if op, fields, err := script.parse([]string{"uses", "--batch", batch}); err != nil || op != "uses" || fields["batch"] != batch {
		t.Fatal(op, fields, err)
	}
	args, display, err := parseOutput(strings.Fields("DIR asset --edition v4 uses 长剑 --role=visible --episode 2 --related --count --format agent --json-out result.json"))
	if err != nil || !display.jsonOut || display.format != "agent" {
		t.Fatal(args, err)
	}
	op, fields, err := script.parse(args[2:])
	if err != nil || op != "uses" || fields["edition"] != "v4" || fields["episode"] != 2 || fields["role"] != "visible" || fields["count"] != true || len(fields) != 6 {
		t.Fatal(op, fields, err)
	}
	for _, name := range []string{"--raw", "--format", "--help"} {
		args, display, err := parseOutput([]string{"DIR", "asset", "find", "--", name})
		if err != nil || display != (outputFlags{}) {
			t.Fatal(name, err)
		}
		_, params, err := script.parse(args[2:])
		if err != nil || params["text"] != name {
			t.Fatal(name, err)
		}
	}
}

func TestRecoveryHints(t *testing.T) {
	for input, want := range map[string]string{
		`{"preview":true,"output":"result.zip"}`:              "preview 不写 ZIP",
		`{"output":""}`:                                       "非空文件路径",
		`{"target":"BOARD","format":"md","output":"item.md"}`: "--raw",
	} {
		if _, err := prepare("export", input); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", input, err)
		}
	}
	for _, line := range []string{"uses 门厅 --kind setting", "find --kind setting"} {
		_, _, err := commands.commands["asset"].Script.parse(strings.Fields(line))
		if err == nil || !strings.Contains(err.Error(), "--role setting") || !strings.Contains(err.Error(), "--kind location") {
			t.Errorf("%s: %v", line, err)
		}
	}
	for _, op := range []string{"unlock", "renew"} {
		_, _, err := parseOutput([]string{"DIR", op, "--raw"})
		if err == nil || !strings.Contains(err.Error(), "without --raw") {
			t.Errorf("%s: %v", op, err)
		}
	}
}
