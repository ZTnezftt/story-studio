package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"story.studio/headless/internal/studio"
)

// A script is registered only by a manifest and a same-named source compiled
// into this binary. Neither the project nor the caller supplies runnable code.
//
//go:embed scripts/*.json scripts/*.py
var bundled embed.FS

//go:embed script.py
var scriptRuntime string

type scriptSpec struct {
	Description string     `json:"description"`
	Example     string     `json:"example"`
	Note        string     `json:"note"`
	Options     []argument `json:"options"`
	Actions     []action   `json:"actions"`
	name        string
	source      []byte
}

type action struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Example     string          `json:"example"`
	FileExample json.RawMessage `json:"fileExample,omitempty"`
	Note        string          `json:"note"`
	Arguments   []argument      `json:"arguments"`
}

type argument struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type,omitempty"`
	Optional    bool     `json:"optional,omitempty"`
	Choices     []string `json:"choices,omitempty"`
	Exclusive   string   `json:"exclusive,omitempty"`
}

func registerScripts(r *registry) {
	files, err := bundled.ReadDir("scripts")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		name, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok {
			continue
		}
		raw, err := bundled.ReadFile("scripts/" + f.Name())
		if err != nil {
			panic(err)
		}
		spec := scriptSpec{name: name}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&spec); err != nil {
			panic(err)
		}
		spec.source, err = bundled.ReadFile("scripts/" + name + ".py")
		if err != nil {
			panic(err)
		}
		if len(spec.Actions) == 0 || !json.Valid(raw) {
			panic("invalid script manifest: " + name)
		}
		seen := map[string]bool{}
		for _, a := range spec.Actions {
			if a.Name == "" || a.Description == "" || seen[a.Name] || strings.HasPrefix(a.Name, "-") || a.Name == "help" {
				panic("invalid script action: " + name + " " + a.Name)
			}
			seen[a.Name] = true
			names := map[string]bool{"with-lock": true, "format": true, "json-out": true, "full-out": true, "raw": true, "compact": true, "help": true}
			for _, arg := range slices.Concat(spec.Options, a.Arguments) {
				key := strings.TrimPrefix(arg.Name, "--")
				if key == "" || names[key] || (arg.Type != "" && arg.Type != "flag" && arg.Type != "positive") {
					panic("invalid script argument: " + arg.Name)
				}
				names[key] = true
			}
		}
		r.add(command{Name: name, Group: "business", Description: spec.Description,
			Permission: "read", Handler: "script", Script: &spec, Note: spec.Note,
			Example: "studio DIR " + name + " " + spec.Example})
	}
}

func (s *scriptSpec) action(name string) (action, error) {
	for _, a := range s.Actions {
		if a.Name == name {
			return a, nil
		}
	}
	return action{}, fmt.Errorf("unknown operation %q", name)
}

func (s *scriptSpec) parse(argv []string) (string, studio.M, error) {
	return s.parseArgs(argv, false)
}

// A bare -- ends option processing. For trailing --help we identify the
// action with the same grammar but don't require its positional arguments.
func (s *scriptSpec) parseArgs(argv []string, help bool) (string, studio.M, error) {
	var op string
	var positional []argument
	options := map[string]argument{}
	for _, a := range s.Options {
		options[a.Name] = a
	}
	args := studio.M{}
	exclusive := map[string]string{}
	literal := false
	for i := 0; i < len(argv); i++ {
		value := argv[i]
		var a argument
		switch {
		case !literal && value == "--":
			literal = true
			continue
		case !literal && strings.HasPrefix(value, "-") && !(len(positional) > 0 && positional[0].Type == "positive" && !strings.HasPrefix(value, "--")):
			key, v, attached := strings.Cut(value, "=")
			var ok bool
			a, ok = options[key]
			if !ok {
				if s.name == "asset" && op == "uses" && key == "--kind" {
					return "", nil, fmt.Errorf("unknown option --kind. 查镜头用途用 asset uses 名称 --role setting，查场景卡用 asset find --kind location")
				}
				return "", nil, fmt.Errorf("unknown option %s", key)
			}
			if a.Type == "flag" {
				if attached {
					return "", nil, fmt.Errorf("%s takes no value", key)
				}
			} else if attached {
				value = v
			} else {
				i++
				if i >= len(argv) || strings.HasPrefix(argv[i], "--") {
					return "", nil, fmt.Errorf("%s requires a value", key)
				}
				value = argv[i]
			}
		case op == "":
			sub, err := s.action(value)
			if err != nil {
				return "", nil, err
			}
			op = sub.Name
			for _, field := range sub.Arguments {
				if strings.HasPrefix(field.Name, "--") {
					options[field.Name] = field
				} else {
					positional = append(positional, field)
				}
			}
			continue
		default:
			if len(positional) == 0 {
				return "", nil, fmt.Errorf("unexpected argument %q", value)
			}
			a, positional = positional[0], positional[1:]
		}
		key := strings.TrimPrefix(a.Name, "--")
		if _, ok := args[key]; ok {
			return "", nil, fmt.Errorf("duplicate argument %s", a.Name)
		}
		if group := a.Exclusive; group != "" {
			if other := exclusive[group]; other != "" {
				return "", nil, fmt.Errorf("choose one of %s and %s", other, a.Name)
			}
			exclusive[group] = a.Name
		}
		switch a.Type {
		case "flag":
			args[key] = true
		case "positive":
			n, err := strconv.Atoi(value)
			if err != nil || n <= 0 {
				return "", nil, fmt.Errorf("%s 请使用从 1 开始的正整数", a.Name)
			}
			args[key] = n
		default:
			if len(a.Choices) > 0 && !slices.Contains(a.Choices, value) {
				if s.name == "asset" && op == "find" && key == "kind" && value == "setting" {
					return "", nil, fmt.Errorf("setting 是用途。查场景卡用 asset find --kind location，查主场景用 asset uses 名称 --role setting")
				}
				return "", nil, fmt.Errorf("%s requires one of %s", a.Name, strings.Join(a.Choices, ", "))
			}
			args[key] = value
		}
	}
	if help {
		return op, nil, nil
	}
	if op == "" {
		return "", nil, fmt.Errorf("missing operation")
	}
	if s.name == "asset" && op == "uses" && exclusive["query"] == "" {
		return "", nil, fmt.Errorf("asset uses 需要名称或 --batch")
	}
	for _, arg := range positional {
		if !arg.Optional {
			return "", nil, fmt.Errorf("missing argument %s", arg.Name)
		}
	}
	return op, args, nil
}

func (r registry) readOperations() []string {
	var ops []string
	for _, group := range r.groups {
		for _, name := range group.Commands {
			c := r.commands[name]
			if c.Handler == "native" && c.Permission == "read" {
				ops = append(ops, name)
			}
		}
	}
	return ops
}

func (r registry) runScript(c command, dir, op string, args studio.M) (studio.M, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	req, err := json.Marshal(studio.M{"action": op, "arguments": args, "reads": r.readOperations()})
	if err != nil {
		return nil, err
	}
	// Isolate imports from the current directory, the project and PYTHONPATH.
	cmd := exec.Command("python3", "-I", "-S", "-B", "-X", "utf8")
	// Apple's launcher normally supplies this read-only stdlib cache via
	// the environment. -I ignores it, -B prevents writing back to it.
	if runtime.GOOS == "darwin" && cmd.Path == "/usr/bin/python3" {
		if cache, err := os.UserCacheDir(); err == nil {
			cmd.Args = append(cmd.Args, "-X", "pycache_prefix="+filepath.Join(cache, "com.apple.python"))
		}
	}
	cmd.Args = append(cmd.Args, "-", exe, dir, string(req))
	cmd.Env = append(os.Environ(), "STUDIO_SESSION=", "STUDIO_TOKEN=")
	cmd.Stdin = io.MultiReader(strings.NewReader(scriptRuntime+"\n"), bytes.NewReader(c.Script.source), strings.NewReader("\n_studio_start()\n"))
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			if failure, parseErr := studio.Parse(out); parseErr == nil && failure["code"] != nil {
				return failure, fmt.Errorf("studio %s: %v", c.Name, failure["message"])
			}
			return nil, fmt.Errorf("studio %s: %s", c.Name, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("studio %s requires Python 3.9+ (python3): %w", c.Name, err)
	}
	return studio.Parse(out)
}

// Keep the script's JSON usable as-is (notably for plan -> preview). Only
// the presentation copy is wrapped for the shared table and tag renderer.
func scriptDisplay(result studio.M) studio.M {
	fields := maps.Clone(result)
	view := studio.M{"api": 1, "ok": true, "data": fields}
	if at, ok := result["at"]; ok {
		view["at"] = at
		delete(fields, "at")
	}
	switch body := result["data"].(type) {
	case []any:
		if _, exists := result["items"]; !exists {
			delete(fields, "data")
			fields["items"] = body
		}
	case studio.M:
		for key := range body {
			if _, exists := result[key]; exists {
				return view
			}
		}
		delete(fields, "data")
		maps.Copy(fields, body)
	}
	return view
}

// Feed one row per board or episode to the table renderer. Keep the
// original grouped reply for scripts and --json-out.
func assetDisplay(op string, fields studio.M) {
	switch op {
	case "audit":
		if accuracy, ok := fields["accuracy"].(studio.M); ok {
			fields["accuracy"] = fmt.Sprintf("按 %v 组角色与道具核对 %v 镜，跳过 %v 镜。%v 镜有 %v 条发声差异。发声差异为零也要复核局部出镜和明确别名。按同份选稿用 asset compare --all --text --summary 查文字线索",
				accuracy["checkedFamilies"], accuracy["checkedShots"], accuracy["skippedShots"], accuracy["suspectShots"], accuracy["findingCount"])
			fields["signals"] = accuracy["counts"]
			if fmt.Sprint(accuracy["findingCount"]) != "0" {
				fields["reviewHint"] = "发声与登记有差异，按集查 asset compare --all --selection-file 预览.json --episode 集号，逐镜核对声音与画面。"
			}
			for _, k := range []string{"ambiguousLabelCount", "ambiguousLabels", "castGapCount", "castGaps"} {
				if v, ok := accuracy[k]; ok {
					fields[k] = v
				}
			}
			if samples, ok := accuracy["items"].([]any); ok {
				for i, item := range samples {
					row := item.(studio.M)
					fields[fmt.Sprintf("check%d", i+1)] = fmt.Sprintf("第%v集 第%v镜 %v %v %v",
						row["episode"], row["no"], row["key"], row["asset"], row["reasons"])
				}
				fields["omittedFindings"] = accuracy["omittedFindings"]
			}
		} else {
			fields["reviewHint"] = "全库只查结构与登记，未核画面和发声。交付前用 asset audit --selection-file 预览.json，逐集检查用 asset compare --all --episode 集号"
		}
		if items, ok := fields["coverage"].([]any); ok {
			fields["items"] = items
			delete(fields, "coverage")
		}
	case "uses":
		for _, name := range []string{"groups", "episodes"} {
			if items, ok := fields[name].([]any); ok {
				fields["items"] = items
				delete(fields, name)
			}
		}
	case "compare":
		// A selected single-card comparison carries both a cut scope and
		// a matching scope. Keep both without hiding the rows under data.
		if data, ok := fields["data"].(studio.M); ok && fields["scope"] == "selection" {
			delete(fields, "data")
			fields["matchScope"] = data["scope"]
			for key, value := range data {
				if key != "scope" {
					fields[key] = value
				}
			}
		}
		for _, k := range []string{"castGaps", "ambiguousLabels", "textItems"} {
			if rows, ok := fields[k].([]any); ok && len(rows) > 8 {
				fields[k] = rows[:8]
				fields["more"] = "用 --json-out 另存完整清单"
			}
		}
		// The same call can save all findings in JSON. Bound only the
		// human preview and make any omissions explicit.
		if items, ok := fields["items"].([]any); ok && len(items) > 20 {
			fields["items"], fields["omittedFindings"] = items[:20], len(items)-20
			fields["more"] = "按 --episode 或 --board 缩小范围，或用 --json-out 另存完整清单"
		}
		if examples, ok := fields["examples"].(studio.M); ok {
			rows := []studio.M{}
			for _, reason := range slices.Sorted(maps.Keys(examples)) {
				group, _ := examples[reason].([]any)
				for _, value := range group {
					if item, ok := value.(studio.M); ok {
						row := maps.Clone(item)
						row["reason"] = reason
						rows = append(rows, row)
					}
				}
			}
			fields["items"] = rows
			delete(fields, "examples")
		}
	}
}

func (r registry) executeScript(c command, dir string, argv []string, display outputFlags) int {
	var stream *os.File
	var err error
	if display.jsonOut {
		stream, err = reserveOutput(dir, display.fullPath, false)
		reportOutput(display.fullPath, stream)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	op, args, runErr := c.Script.parse(argv)
	if file, ok := args["selection-file"].(string); ok && c.Name == "asset" && runErr == nil {
		args["selection"], runErr = readSelection(file)
		delete(args, "selection-file")
	}
	var result studio.M
	code := "SCRIPT_ERROR"
	if runErr == nil {
		result, runErr = r.runScript(c, dir, op, args)
	} else {
		code = "INVALID_REQUEST"
		runErr = fmt.Errorf("studio %s: %v. Use studio help %s", c.Name, runErr, c.Name)
	}
	if runErr != nil {
		if result == nil {
			result = studio.M{"code": code, "message": runErr.Error()}
		}
		result = studio.M{"api": 1, "ok": false, "error": result}
	}
	if stream != nil {
		err = json.NewEncoder(stream).Encode(result)
		if closeErr := stream.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "JSON output:", err)
			return 1
		}
	}
	if display.format == "agent" {
		view := result
		if runErr == nil {
			view = scriptDisplay(result)
			if c.Name == "asset" {
				assetDisplay(op, view["data"].(studio.M))
			}
		}
		err = writeAgent(os.Stdout, studio.M{"op": c.Name + " " + op}, view)
	} else if runErr != nil && display.format == "" {
		// A failed "plan > request.json" must not look like a usable request.
		fmt.Fprintln(os.Stderr, runErr)
	} else {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if runErr != nil {
		return 1
	}
	return 0
}
