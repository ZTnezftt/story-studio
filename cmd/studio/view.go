package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"story.studio/headless/internal/studio"
	"story.studio/headless/third_party/docdb"
)

// A sidecar must not become an external edit in the project it describes.
func checkOutputPath(project, dest string, initializing bool) error {
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("output requires an unused filename. Choose a new path outside the project. Existing files are never replaced. For --json-out or --full-out use DIR/ for a unique name")
	}
	// Resolve a symlink before interpreting a following "..", just as
	// OpenFile will. Dir/Abs would clean those components too early.
	dir, name := filepath.Split(dest)
	if dir == "" {
		dir = "."
	}
	return checkOutputDirectory(project, dir, name, initializing)
}

func checkOutputDirectory(project, dir, name string, initializing bool) error {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	src, err := os.Stat(project)
	if initializing && os.IsNotExist(err) {
		// The output directory must already exist, so it cannot be inside
		// the new project. The file itself must not occupy a directory
		// that init is about to create, even via a parent alias.
		return checkNewProjectPath(project, dir, name)
	}
	if err != nil {
		return err
	}
	for {
		info, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("output requires an existing directory")
		}
		if os.SameFile(src, info) {
			return fmt.Errorf("output requires a location outside the project")
		}
		if dir == filepath.Dir(dir) {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}

func checkNewProjectPath(project, dir, name string) error {
	dest, err := os.Stat(dir)
	if err != nil || !dest.IsDir() {
		return fmt.Errorf("output requires an existing directory")
	}
	for {
		// Keep unresolved components intact until we reach the existing
		// ancestor. Cleaning first would misinterpret a symlink before "..".
		parent, next := filepath.Split(strings.TrimRightFunc(project, func(r rune) bool {
			return r == '/' || r == filepath.Separator
		}))
		if next == "" || next == ".." {
			return fmt.Errorf("cannot resolve the new project directory")
		}
		if parent == "" {
			parent = "."
		}
		info, err := os.Stat(parent)
		if os.IsNotExist(err) {
			project = parent
			continue
		}
		if err != nil {
			return err
		}
		if os.SameFile(info, dest) && strings.EqualFold(next, name) {
			return fmt.Errorf("output requires a location outside the project")
		}
		return nil
	}
}

// Strip CLI controls before Store.Run computes the request digest, including
// for NDJSON. Check the mode before running any operation with side effects.
func presentation(r studio.M, compact, raw bool) (bool, error) {
	if v, ok := r["view"]; ok {
		delete(r, "view")
		if v != "full" && v != "compact" || compact && v != "compact" {
			return false, fmt.Errorf("view must be full or compact and match the CLI flag")
		}
		compact = v == "compact"
	}
	if !compact {
		return false, nil
	}
	if raw {
		return false, fmt.Errorf("choose compact or raw")
	}
	op, _ := r["op"].(string)
	if commands.commands[op].Compact {
		return true, nil
	}
	return false, fmt.Errorf("compact output is unsupported for %v. Omit --compact or view=compact. See studio --help for supported commands", r["op"])
}

// Output is a transport choice. It must never enter a write digest or
// authorize an extra query. Keep output paths out of NDJSON requests.
type outputFlags struct {
	format, fullPath, lockActor string
	compact, raw, jsonOut       bool
}

// Only the direct CLI and its help use the Agent session preference. Actor
// names describe write ownership and are also used by JSON clients.
func (o outputFlags) withDefault() (outputFlags, error) {
	if o.format == "" && !o.compact && !o.raw {
		o.format = os.Getenv("STUDIO_FORMAT")
		switch o.format {
		case "", "agent", "json":
		default:
			return o, fmt.Errorf("STUDIO_FORMAT must be agent or json")
		}
	}
	return o, nil
}

func splitOutput(args []string) ([]string, outputFlags, error) {
	var o outputFlags
	if len(args) > 2 && commands.commands[args[1]].Script != nil && slices.Contains(args[2:], "--") {
		return args, o, nil
	}
	for len(args) > 1 {
		n := len(args)
		if n >= 3 {
			switch args[n-2] {
			case "--with-lock":
				actor := args[n-1]
				if o.lockActor != "" || strings.TrimSpace(actor) == "" || strings.HasPrefix(actor, "--") {
					return nil, o, fmt.Errorf("expected --with-lock ACTOR once")
				}
				o.lockActor = actor
				args = args[:n-2]
				continue
			case "--json-out", "--full-out":
				if args[n-1] == "" || strings.HasPrefix(args[n-1], "--") || o.fullPath != "" {
					return nil, o, fmt.Errorf("expected one unused output filename")
				}
				o.fullPath = args[n-1]
				o.jsonOut = args[n-2] == "--json-out"
				args = args[:n-2]
				continue
			case "--format":
				if o.format != "" || args[n-1] != "agent" && args[n-1] != "json" {
					return nil, o, fmt.Errorf("choose --format json or --format agent once")
				}
				o.format = args[n-1]
				args = args[:n-2]
				continue
			}
		}
		if args[n-1] == "--raw" && !o.raw {
			o.raw = true
			args = args[:n-1]
			continue
		}
		if args[n-1] == "--compact" && !o.compact {
			o.compact = true
			args = args[:n-1]
			continue
		}
		break
	}
	return args, o, nil
}

func parseOutput(args []string) ([]string, outputFlags, error) {
	args, o, err := splitOutput(args)
	if err != nil {
		return nil, o, err
	}
	bad := fmt.Errorf("incompatible output options or arguments. Choose a single view (--format agent, --format json, --compact or --raw). Use --json-out NEW_FILE with --format agent, --full-out NEW_FILE with --compact")
	if o.lockActor != "" && (len(args) < 2 || !commands.commands[args[1]].WithLock) {
		return nil, o, fmt.Errorf("--with-lock ACTOR is only available for a single save, submit or import")
	}
	if len(args) > 1 && args[1] == "unlock" && o.raw {
		return nil, o, fmt.Errorf("unlock --raw is unsupported. Set STUDIO_SESSION and run studio DIR unlock without --raw. Check locked=false")
	}
	if len(args) > 1 && args[1] == "renew" && o.raw {
		return nil, o, fmt.Errorf("renew --raw is unsupported. Set STUDIO_SESSION and run studio DIR renew without --raw. Keep the existing session")
	}
	if len(args) >= 2 && commands.commands[args[1]].Script != nil {
		if o.compact || o.raw || o.fullPath != "" && !o.jsonOut {
			return nil, o, bad
		}
		return args, o, nil
	}
	if len(args) == 0 || len(args) > 3 || o.compact && o.format != "" {
		return nil, o, bad
	}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "--") {
			return nil, o, bad
		}
	}
	if len(args) == 1 {
		// NDJSON uses per-request compact controls and a single JSON stream.
		if o.raw || o.compact || o.fullPath != "" && !o.jsonOut {
			return nil, o, bad
		}
		return args, o, nil
	}
	if cmd, ok := commands.commands[args[1]]; ok && len(cmd.Formats) == 1 && o != (outputFlags{}) && o != (outputFlags{format: "json"}) {
		return nil, o, bad
	}
	if o.fullPath != "" && !o.jsonOut && !o.compact {
		return nil, o, fmt.Errorf("--full-out requires --compact")
	}
	if o.raw {
		if o.compact || o.format != "" || o.fullPath != "" {
			return nil, o, bad
		}
		if !commands.commands[args[1]].Raw {
			return nil, o, fmt.Errorf("--raw is unsupported for %s", args[1])
		}
	}
	return args, o, nil
}

func (o outputFlags) view(r studio.M) (short, agent bool, err error) {
	agent = o.format == "agent"
	if v, ok := r["view"]; ok {
		if o.format != "" && !(v == "full" && o.format == "json" || v == "agent" && agent) {
			return false, agent, fmt.Errorf("view must match --format")
		}
		if v == "agent" {
			if o.raw || o.compact {
				return false, false, fmt.Errorf("choose one output view")
			}
			delete(r, "view")
			return false, true, nil
		}
	}
	short, err = presentation(r, o.compact, o.raw)
	return
}

func writeAgent(w io.Writer, r, out studio.M) error {
	op, _ := r["op"].(string)
	if out["ok"] != true {
		op = "error"
	}
	if op == "shot-context" {
		out = agentShots(out)
	} else if op == "project-diff" || op == "review" || op == "impact" {
		out = maps.Clone(out)
		data := maps.Clone(out["data"].(studio.M))
		out["data"] = data
		if op == "review" && data["token"] != nil {
			data["hint"] = "仅汇总。用 token 作为 reviewToken 逐页查 project-diff，另查双区 impact。"
		} else if op == "project-diff" {
			files, _ := data["files"].([]any)
			objects, _ := data["objects"].([]any)
			data["pageFiles"], data["pageObjects"] = len(files), len(objects)
		}
		if op != "review" && data["hasMore"] == true {
			data["hint"] = "还有未返回的内容。保留原条件，把 next 传给 cursor 继续。"
		}
	} else if op == "save" || op == "submit" || op == "preview" || op == "validate" ||
		op == "import" || op == "adopt" || op == "reject" || op == "restore" || op == "sync" {
		if op == "save" {
			out = studio.CompactReply(r, out)
		} else {
			out = maps.Clone(out)
			out["data"] = maps.Clone(out["data"].(studio.M))
		}
		data := out["data"].(studio.M)
		if op == "save" || data["written"] != nil {
			agentSave(data)
		}
		if summary, ok := data["summary"].(studio.M); ok {
			data["summary"] = agentSummary(summary, data["preview"] == true)
			if id, ok := summary["requestId"]; ok {
				data["requestId"] = id
			}
		}
	} else if op == "get" {
		out = maps.Clone(out)
		data := maps.Clone(out["data"].(studio.M))
		out["data"] = data
		if root, ok := data["root"].(string); ok && root != "" {
			if root == data["parent"] {
				data["parentAndRoot"] = root
				delete(data, "root")
				delete(data, "parent")
			} else if root == data["id"] {
				data["rootIsSelf"] = true
				delete(data, "root")
			}
		}
	}
	result := docdb.Result{Op: op, Value: out}
	if at, ok := out["at"]; ok {
		result.At = fmt.Sprint(at)
	}
	switch op {
	case "context", "refs":
		result.ID, _ = r["id"].(string)
	}
	return (docdb.Output{Format: "agent"}).Write(w, result)
}

func agentSummary(s studio.M, preview bool) string {
	line := "已保存"
	if preview {
		line = "预览未保存"
	}
	switch s["status"] {
	case "candidate":
		return line + "，仅候选，现行稿未变"
	case "noRevision":
		return line + "，没有对象修订"
	case "notesOnly":
		line += "，仅内部笔记"
	case "metadataOnly":
		line += "，仅元数据变动"
	}
	if _, ok := s["shotsChanged"]; ok {
		if n, ok := s["episodeNumber"]; ok {
			line += fmt.Sprintf("，第%v集", n)
		} else {
			line += fmt.Sprintf("，合计 %v 稿", s["boardCount"])
		}
		line += fmt.Sprintf("，新增 %v 镜，修改 %v 镜，改时长 %v 镜，改画面 %v 镜，移位 %v 镜",
			s["shotsCreated"], s["shotsChanged"], s["durationChanged"], s["pictureChanged"], s["shotsMoved"])
		if timing, ok := s["timing"].(studio.M); ok {
			line += fmt.Sprintf("，含台词 %v 镜，已填镜长 %v/%v 镜，已知 %v 毫秒，待核 %v 项", timing["voicedShots"], timing["estimatedShots"], timing["shots"], timing["knownDurationMs"], s["reviewCount"])
		} else if n, ok := s["reviewCount"]; ok {
			line += fmt.Sprintf("，待核 %v 项", n)
		}
	}
	if s["orderChanged"] == true {
		line += "，顺序有变"
	} else {
		line += "，顺序未变"
	}
	return line + fmt.Sprintf("。共 %v 个对象，新增 %v，仅元数据 %v，改引用 %v",
		s["objectCount"], s["created"], s["metadataOnly"], s["referencesChanged"])
}

// Only the rendered preview drops unchanged fields. JSON still contains
// both complete states and the original edit preconditions.
func agentSave(data studio.M) {
	if data["preview"] != true {
		data["items"] = data["written"]
		delete(data, "written")
		return
	}
	plan, _ := data["plan"].(studio.M)
	rows, ok := plan["written"].([]studio.M)
	if !ok || len(plan) != 1 {
		return
	}
	items := make([]studio.M, 0, len(rows))
	for _, item := range rows {
		row := maps.Clone(item)
		before := maps.Clone(row["before"].(studio.M))
		after := maps.Clone(row["after"].(studio.M))
		for k, v := range before {
			if w, ok := after[k]; ok && reflect.DeepEqual(v, w) {
				delete(before, k)
				delete(after, k)
			}
		}
		row["before"], row["after"] = before, after
		delete(row, "baseHash")
		items = append(items, row)
	}
	delete(data, "plan")
	data["items"] = items
}
