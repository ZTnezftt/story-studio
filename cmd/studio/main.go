package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"story.studio/headless/internal/outfile"
	"story.studio/headless/internal/skill"
	"story.studio/headless/internal/studio"
)

func load(path string) (studio.M, error) {
	data, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	return studio.Parse(data)
}

func parseRequestArg(arg string) (studio.M, error) {
	if path, ok := strings.CutPrefix(arg, "@"); ok {
		return load(path)
	}
	return studio.Parse([]byte(arg))
}

// Both delivery and local asset checks consume the same allowlisted
// fields. Never forward paths, credentials or arbitrary preview fields.
func readSelection(path string) (studio.M, error) {
	preview, err := load(path)
	if err != nil {
		return nil, err
	}
	data, _ := preview["data"].(studio.M)
	pick, _ := data["selection"].(studio.M)
	index, indexed := data["episodeIndex"].([]any)
	boards, ok := pick["boardByEpisode"].(studio.M)
	keys := []string{"format", "at", "target", "boardByEpisode", "checklist", "editHead", "includeAssetNotes"}
	if _, present := data["novelId"]; present {
		keys = append(keys, "novelId")
	}
	if preview["ok"] != true || !indexed || !ok || data["format"] != "zip" || pick["format"] != "zip" ||
		pick["at"] == nil || pick["at"] == "current" || pick["target"] == nil || pick["checklist"] == nil || pick["editHead"] == nil || len(pick) != len(keys) {
		return nil, fmt.Errorf("selectionFile requires the --json-out result of a ZIP preview with episodeIndex=true")
	}
	for _, k := range keys {
		if pick[k] == nil || !reflect.DeepEqual(pick[k], data[k]) {
			return nil, fmt.Errorf("selectionFile differs from preview for %s", k)
		}
	}
	if data["episodes"] != json.Number(strconv.Itoa(len(index))) {
		return nil, fmt.Errorf("selectionFile has an incomplete episodeIndex")
	}
	seen := map[string]bool{}
	selected := 0
	for i, item := range index {
		row, _ := item.(studio.M)
		ep, _ := row["episode"].(string)
		board, chosen := boards[ep]
		if ep == "" || seen[ep] || row["number"] != json.Number(strconv.Itoa(i+1)) ||
			row["missingBoard"] != !chosen || !reflect.DeepEqual(board, row["board"]) {
			return nil, fmt.Errorf("selectionFile differs from episodeIndex")
		}
		seen[ep] = true
		if chosen {
			selected++
		}
	}
	if selected != len(boards) {
		return nil, fmt.Errorf("selectionFile has an incomplete episodeIndex")
	}
	return pick, nil
}

func prepare(op, arg string) (studio.M, error) {
	r, e := parseRequestArg(arg)
	if e != nil {
		return nil, e
	}
	if op != "" {
		if r["op"] != nil && r["op"] != op {
			return nil, fmt.Errorf("operation mismatch")
		}
		if op == "import" && r["format"] != nil {
			contents, _ := json.Marshal(r)
			r = studio.M{"product": r, "requestId": fmt.Sprintf("import-%x", sha256.Sum256(contents))}
		}
		r["op"] = op
	}
	name, _ := r["op"].(string)
	if op == "" && (name == "asset" || strings.HasPrefix(name, "asset ")) {
		return nil, fmt.Errorf("asset requires a local CLI invocation. Use studio DIR asset plan @spec.json for a multi-board batch or studio help asset")
	}
	entry, err := commands.lookup(name)
	if err != nil {
		return nil, err
	}
	if entry.Handler != "native" {
		return nil, fmt.Errorf("%s requires a local CLI invocation", name)
	}
	if err := entry.checkKeys(r); err != nil {
		return nil, err
	}
	if v, supplied := r["selectionFile"]; supplied {
		path, ok := v.(string)
		if !ok || path == "" || op != "export" {
			return nil, fmt.Errorf("selectionFile requires a local studio DIR export and a saved ZIP preview")
		}
		if _, present := r["episodeIndex"]; present {
			return nil, fmt.Errorf("episodeIndex 仅用于 ZIP 预览，请去掉 episodeIndex，保留 selectionFile 复用已核对的选稿")
		}
		for key := range r {
			switch key {
			case "op", "selectionFile", "output", "view", "api", "actor", "requestId":
			default:
				return nil, fmt.Errorf("selectionFile cannot be combined with %s. Create a new preview to change the selection", key)
			}
		}
		pick, err := readSelection(path)
		if err != nil {
			return nil, err
		}
		maps.Copy(r, pick)
		delete(r, "selectionFile")
	}
	for _, k := range []string{"product", "basis"} {
		if value, provided := r[k+"File"]; provided {
			file, ok := value.(string)
			if !ok || strings.TrimSpace(file) == "" {
				return nil, fmt.Errorf("expected a file path for %sFile", k)
			}
			if _, exists := r[k]; exists {
				return nil, fmt.Errorf("ambiguous %s", k)
			}
			val, e := load(file)
			if e != nil {
				return nil, e
			}
			if product, wrapped := val["product"]; k == "product" && wrapped {
				fields := strings.Fields(productFields)
				for _, name := range slices.Sorted(maps.Keys(val)) {
					if name == "product" {
						continue
					}
					if !slices.Contains(fields, name) {
						return nil, fmt.Errorf("unknown productFile field /%s", name)
					}
					if _, exists := r[name]; exists {
						return nil, fmt.Errorf("ambiguous %s in productFile and request", name)
					}
					r[name] = val[name]
				}
				val, _ = product.(studio.M)
				if val == nil {
					return nil, fmt.Errorf("missing product")
				}
			}
			if k == "basis" {
				if data, ok := val["data"].(studio.M); ok {
					val, _ = data["basis"].(studio.M)
					if val == nil {
						return nil, fmt.Errorf("missing basis")
					}
				}
			}
			r[k] = val
			delete(r, k+"File")
		}
	}
	if v, provided := r["output"]; provided {
		path, ok := v.(string)
		isZip := r["format"] == "zip" || r["format"] == nil && r["target"] == nil
		switch {
		case op == "media-read":
			if !ok || strings.TrimSpace(path) == "" {
				return nil, fmt.Errorf("media-read 的 output 需要作品外的新文件路径")
			}
		case op != "export":
			return nil, fmt.Errorf("output 仅供本地 export 保存 ZIP 或 media-read 保存原件，请去掉 output")
		case !ok || path == "":
			return nil, fmt.Errorf("output 需要非空文件路径，请指定作品外的新文件名或省略 output")
		case r["preview"] == true:
			return nil, fmt.Errorf("preview 不写 ZIP，请去掉 output。保存预览用 --format agent --json-out 新文件")
		case !isZip:
			return nil, fmt.Errorf("output 仅用于 ZIP。单项导出请去掉 output，用 --raw 读取正文")
		}
	}
	if path, ok := r["novelFile"].(string); ok {
		b, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		if !utf8.Valid(b) {
			return nil, fmt.Errorf("小说原件需为 UTF-8，未导入")
		}
		if r["novelText"] != nil || r["originalText"] != nil {
			return nil, fmt.Errorf("ambiguous novel source")
		}
		if r["product"] != nil {
			if r["op"] != "import" {
				return nil, fmt.Errorf("novelFile with a product requires import")
			}
			r["originalText"] = string(b)
		} else {
			r["novelText"] = string(b)
		}
		delete(r, "novelFile")
	}
	return r, nil
}

// The default directory is local to the invocation. Do not let a caller
// redirect it into the project or elsewhere through an existing symlink.
func saveDelivery(project, path string, content []byte) (string, error) {
	bundle, err := skill.BundleRoot()
	if err != nil {
		return "", err
	}
	if bundle != "" {
		dir, _ := filepath.Split(path)
		if dir == "" {
			dir = "."
		}
		// Check before creating deliveries/, including when cwd is a module.
		if err := outfile.CheckDirectory(bundle, dir, "", false); err != nil {
			return "", fmt.Errorf("请用 output 指定安装包外已有目录中的新文件，或从安装包外执行导出")
		}
	}
	if path != "" {
		if err := outfile.CheckPath(project, path, false); err != nil {
			return "", err
		}
	} else {
		const dir = "deliveries"
		if err := outfile.CheckDirectory(project, ".", "", false); err != nil {
			return "", err
		}
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("deliveries must be a directory, or specify output outside the project")
		}
		if err := outfile.CheckDirectory(project, dir, "", false); err != nil {
			return "", err
		}
	}
	return savePackage(path, content)
}

// Save only complete packages, without replacing an earlier delivery.
func savePackage(path string, content []byte) (string, error) {
	for i := 1; ; i++ {
		name := path
		if name == "" {
			name = "StoryStudio.zip"
			if i > 1 {
				name = fmt.Sprintf("StoryStudio-%d.zip", i)
			}
			name = filepath.Join("deliveries", name)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if path == "" && os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, e := f.Write(content)
		if ce := f.Close(); e == nil {
			e = ce
		}
		if e != nil {
			_ = os.Remove(name)
			return "", e
		}
		return name, nil
	}
}

// A trailing separator opts into a unique sidecar. Resolve before joining
// the name so an alias followed by ".." cannot redirect it into the project.
func reserveOutput(project, path string, initializing bool) (*os.File, error) {
	if path != "" && os.IsPathSeparator(path[len(path)-1]) {
		dir, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		dir, err = filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		if err := outfile.CheckDirectory(project, dir, "", initializing); err != nil {
			return nil, err
		}
		return os.CreateTemp(dir, "studio-*.json")
	}
	if err := outfile.CheckPath(project, path, initializing); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}

// Report only generated names. The operation's stdout and JSON contracts
// stay identical even when the file name contains whitespace or newlines.
func reportOutput(requested string, f *os.File) {
	if f != nil && requested != f.Name() {
		name, _ := json.Marshal(f.Name())
		fmt.Fprintf(os.Stderr, "studio output %s\n", name)
	}
}

// A scoped lease is held only for one explicitly requested local write.
// Keep the bearer out of the original request, display and sidecar. Ordinary
// authorization, edit preconditions and idempotency still run in Store.
func runWithLock(s *studio.Store, request studio.M, actor string) (out studio.M, releaseFailed bool) {
	acquired := s.Run(studio.M{"op": "lock", "actor": actor, "ttl": 120})
	if acquired["ok"] != true {
		return acquired, false
	}
	key := acquired["data"].(studio.M)["session"].(string)
	defer func() {
		unlocked := s.Run(studio.M{"op": "unlock", "session": key})
		releaseFailed = unlocked["ok"] != true
	}()
	req := maps.Clone(request)
	req["session"] = key
	return s.Run(req), false
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "--skill" {
		if err := skill.Run(args[1:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if handled, err := handleHelp(args); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	args, display, flagErr := parseOutput(args)
	if flagErr != nil {
		fmt.Fprintln(os.Stderr, flagErr, "Use studio help [COMMAND]")
		os.Exit(2)
	}
	var entry command
	explicit := display
	if len(args) > 1 {
		entry = commands.commands[args[1]]
		if len(entry.Formats) > 1 {
			display, flagErr = display.withDefault()
			if flagErr != nil {
				fmt.Fprintln(os.Stderr, flagErr)
				os.Exit(2)
			}
		}
		if entry.Handler == "script" {
			os.Exit(commands.executeScript(entry, args[0], args[2:], display))
		}
	}
	raw, fullPath := display.raw, display.fullPath
	var stream *os.File
	var outputErr error
	if display.jsonOut {
		// Reserve the output before a write. Record error responses too,
		// just like the NDJSON transport.
		var err error
		stream, err = reserveOutput(args[0], fullPath, entry.Name == "init")
		if err != nil && len(args) == 1 {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		reportOutput(fullPath, stream)
		outputErr, fullPath = err, ""
	}
	s := studio.Open(args[0])
	if entry.Handler == "serve" {
		opts := studio.M{}
		var e error
		if len(args) == 3 {
			opts, e = parseRequestArg(args[2])
		}
		if e == nil {
			e = serve(s, opts)
		}
		s.Close()
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	if entry.Handler == "demo" {
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "demo takes no arguments")
			s.Close()
			os.Exit(2)
		}
		out := demo(s)
		s.Close()
		_ = json.NewEncoder(os.Stdout).Encode(out)
		if out["ok"] != true {
			os.Exit(1)
		}
		return
	}
	bad := false
	handle := func(op, line string) {
		r, e := prepare(op, line)
		dest, _ := r["output"].(string)
		delete(r, "output")
		short, agent := false, display.format == "agent"
		if e == nil {
			view := display
			if _, ok := r["view"]; ok {
				view = explicit
			}
			short, agent, e = view.view(r)
		}
		if e == nil {
			e = outputErr
		}
		if e == nil && display.lockActor != "" {
			if _, supplied := r["session"]; supplied || os.Getenv("STUDIO_SESSION") != "" {
				e = fmt.Errorf("--with-lock cannot be combined with session or STUDIO_SESSION")
			} else if r["preview"] == true || (op == "media-upload" || op == "media-select") && r["confirm"] != true {
				e = fmt.Errorf("a preview does not require --with-lock")
			} else if actor, present := r["actor"]; present && actor != display.lockActor {
				e = fmt.Errorf("actor must match --with-lock")
			}
		}
		var full *os.File
		if e == nil && fullPath != "" {
			full, e = reserveOutput(args[0], fullPath, entry.Name == "init")
		}
		if e == nil && raw && dest != "" {
			e = fmt.Errorf("choose output or --raw")
		}
		var out studio.M
		if e != nil {
			out = studio.M{"api": 1, "ok": false, "error": studio.M{"code": "INVALID_REQUEST", "message": e.Error()}}
		} else if display.lockActor != "" {
			var failed bool
			out, failed = runWithLock(s, r, display.lockActor)
			if failed {
				bad = true
				fmt.Fprintln(os.Stderr, "短锁释放未确认，请查 lock-status，先核对本次回执再决定是否重试")
			}
		} else {
			if key := os.Getenv("STUDIO_SESSION"); key != "" && r["session"] == nil && r["op"] != "lock" {
				r["session"] = key
			}
			out = s.Run(r)
		}
		if raw && op == "read" && out["ok"] == true {
			obj := out["data"].(studio.M)["object"].(*studio.Object)
			if text, ok := obj.Fields["text"].(string); ok {
				if _, err := fmt.Print(text); err != nil {
					bad = true
					fmt.Fprintln(os.Stderr, err)
				}
				return
			}
			out = studio.M{"api": 1, "ok": false, "error": studio.M{"code": "INVALID_REQUEST", "message": "read --raw requires a text field"}}
		}
		if out["ok"] != true {
			bad = true
			if raw {
				_ = json.NewEncoder(os.Stderr).Encode(out)
				return
			}
		}
		if (op == "export" || op == "media-read" && (raw || dest != "")) && out["ok"] == true {
			data := out["data"].(studio.M)
			if raw {
				warnings, _ := data["warnings"].([]string)
				for _, warning := range warnings {
					fmt.Fprintln(os.Stderr, warning)
				}
			}
			if buf, ok := data["content"].([]byte); ok {
				if raw {
					if _, err := os.Stdout.Write(buf); err != nil {
						bad = true
						fmt.Fprintln(os.Stderr, err)
					}
					return
				}
				name, err := saveDelivery(args[0], dest, buf)
				if err != nil {
					bad = true
					out = studio.M{"api": 1, "ok": false, "error": studio.Failure{Code: "OUTPUT_ERROR", Message: err.Error()}}
				} else {
					delete(data, "content")
					data["output"] = name
					data["bytes"] = len(buf)
				}
			}
		}
		if full != nil {
			// A full checkout is usable only on success. A failed reservation
			// above must prevent a write, a later I/O error must preserve its receipt.
			var err error
			if out["ok"] == true {
				err = json.NewEncoder(full).Encode(out)
			}
			if closeErr := full.Close(); err == nil {
				err = closeErr
			}
			if err != nil || out["ok"] != true {
				_ = os.Remove(full.Name())
			} else {
				reportOutput(fullPath, full)
			}
			if err != nil {
				bad, short, agent = true, false, false
				fmt.Fprintln(os.Stderr, "full output not saved:", err)
			}
		}
		if stream != nil {
			if err := json.NewEncoder(stream).Encode(out); err != nil {
				bad = true
				fmt.Fprintln(os.Stderr, "JSON output:", err)
				short, agent = false, false
			}
		}
		if short {
			out = studio.CompactReply(r, out)
		}
		if agent {
			if err := writeAgent(os.Stdout, r, out); err != nil {
				bad = true
				fmt.Fprintln(os.Stderr, err)
			}
			return
		}
		if raw {
			if op == "lock" {
				fmt.Print(out["data"].(studio.M)["session"])
			} else if out["data"].(studio.M)["content"] == nil {
				bad = true
				fmt.Fprintln(os.Stderr, "preview cannot be combined with --raw")
			} else {
				fmt.Print(out["data"].(studio.M)["content"])
			}
			return
		}
		if e := json.NewEncoder(os.Stdout).Encode(out); e != nil {
			bad = true
			fmt.Fprintln(os.Stderr, e)
		}
	}
	if len(args) == 1 {
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Buffer(make([]byte, 65536), 128<<20)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) != "" {
				handle("", scanner.Text())
			}
		}
		if e := scanner.Err(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			bad = true
		}
	} else {
		arg := "{}"
		if len(args) == 3 {
			arg = args[2]
		}
		handle(args[1], arg)
	}
	if stream != nil {
		if err := stream.Close(); err != nil {
			bad = true
			fmt.Fprintln(os.Stderr, err)
		}
	}
	s.Close()
	if bad {
		os.Exit(1)
	}
}
