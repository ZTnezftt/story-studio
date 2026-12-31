package skill

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"story.studio/headless/internal/outfile"
	"story.studio/headless/internal/studio"
)

// A handoff is a selection of self-contained texts, never a directory to
// import recursively. The manager supplies the key, not the manifest.
var intakeFolders = map[string]string{
	"note":             "notes",
	"research":         "research",
	"character-design": "design",
	"screenplay":       "manuscripts",
}

// Catch common attachment dependencies, without trying to render Markdown.
// The organizer must still check the meaning and completeness of each text.
var attachment = regexp.MustCompile(`(?im)\]\s*\(|^\s*\[[^\]\n]+\]:|!\[|<(img|video|audio|source|iframe)\b|file://`)

func intakeID(s string) bool { return len(s) <= 63 && skillName.MatchString(s) }

func intake(args []string) (any, error) {
	if len(args) < 4 || (len(args)-4)%3 != 0 {
		return nil, flag.ErrHelp
	}
	project, pkg, key, dest := args[0], args[1], args[2], args[3]
	check(intakeID(key), "KEY 需为不超过 63 位的小写字母或数字，可用单个连字符分隔")
	// Only the receiving manager can choose project paths. Neither file
	// names nor metadata in an incoming package grant that authority.
	destinations := map[string]string{}
	for rest := args[4:]; len(rest) > 0; rest = rest[3:] {
		if rest[0] != "--note-target" {
			return nil, flag.ErrHelp
		}
		id, target := rest[1], rest[2]
		check(intakeID(id) && destinations[id] == "", "--note-target 的 ID 无效或重复")
		check(fs.ValidPath(target) && strings.HasPrefix(target, "workspace/") && strings.HasSuffix(target, ".md") &&
			!strings.Contains(target, "/.") && !strings.ContainsAny(target, "\\:\x00\t\r\n"), "--note-target 需要 workspace/ 下非隐藏的 .md 路径")
		destinations[id] = target
	}
	if outfile.CheckDirectory(project, pkg, "", false) != nil || outfile.CheckDirectory(pkg, project, "", false) != nil {
		return nil, fmt.Errorf("作品与交接包需要两个存在且互不包含的目录")
	}
	request, summary, err := intakeRequest(pkg, key, destinations)
	if err != nil {
		return nil, err
	}
	st := studio.Open(project)
	defer st.Close()
	m := manager{func(op string, fields M) (M, error) { return call(st, op, fields) }}
	res := wire(st.Run(M{"op": "receipt", "requestId": request["requestId"]}))
	if res["ok"] == true {
		record := object(object(res, "data"), "record")
		verifyIntake(m, rows(request, "edits"), record, num(res["commit"]))
		summary["status"], summary["commit"] = "reused", record["commit"]
		return summary, nil
	}
	if code := str(object(res, "error"), "code"); code != "NOT_FOUND" {
		return nil, fmt.Errorf("receipt %s，无法核对本次接收", code)
	}
	if outfile.CheckPath(project, dest, false) != nil || outfile.CheckPath(pkg, dest, false) != nil {
		return nil, fmt.Errorf("请在作品与交接包之外指定未使用的新文件名")
	}
	preview := m.reply("preview", request)
	edits := rows(request, "edits")
	checkIntakeFiles(m, edits, num(preview["commit"]))
	if err := checkNewIntakePaths(project, edits); err != nil {
		return nil, err
	}
	if err := writeJSON(dest, request); err != nil {
		return nil, err
	}
	summary["status"] = "prepared"
	return summary, nil
}

func intakeRequest(dir, key string, destinations map[string]string) (M, M, error) {
	// Resolve a directory alias before joining any relative file names.
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	var seen []os.FileInfo
	left := int64(4 << 20)
	read := func(rel, label string) []byte {
		check(!strings.ContainsAny(rel, "\\:\x00\r\n"), label+" 需要包内相对路径")
		name := filepath.FromSlash(rel)
		_, err := localFile(dir, name)
		check(err == nil, label+" 需要包内普通文件，不可越界、隐藏或使用链接")
		f, err := root.Open(name)
		check(err == nil, label+" 无法读取")
		defer f.Close()
		info, err := f.Stat()
		check(err == nil && info.Mode().IsRegular(), label+" 需要普通文件")
		for _, other := range seen {
			check(!os.SameFile(info, other), label+" 重复使用同一文件")
		}
		seen = append(seen, info)
		b, err := io.ReadAll(io.LimitReader(f, left+1))
		left -= int64(len(b))
		check(err == nil && left >= 0, label+" 读取失败或交接包文本超过 4 MiB")
		check(utf8.Valid(b) && !bytes.ContainsRune(b, 0) && len(bytes.TrimSpace(b)) > 0, label+" 需要非空 UTF-8 文本")
		return b
	}
	request, summary := planIntake(key, destinations, read)
	return request, summary, nil
}

func planIntake(key string, destinations map[string]string, read func(string, string) []byte) (M, M) {
	manifest, err := studio.Parse(read("manifest.json", "manifest.json"))
	check(err == nil, "请检查 manifest.json 的对象格式和重复字段")
	only(manifest, "items unresolved", "不支持的交接清单")
	items := rows(manifest, "items")
	check(len(items) > 0 && len(items) <= 64, "items 需要 1 到 64 项")
	unresolved := optionalStrings(manifest, "unresolved")
	requestID, index := "intake-"+key, "workspace/handoffs/"+key+".json"
	targets := map[string]string{}
	assigned := map[string]bool{index: true}
	for i, item := range items {
		label := fmt.Sprintf("items/%d", i)
		only(item, "id kind file intent visibility uses", label)
		id, kind := required(item, "id"), required(item, "kind")
		check(intakeID(id) && targets[id] == "", label+" 的 id 无效或重复")
		check(intakeFolders[kind] != "", label+" 仅支持 note、research、character-design 和 screenplay")
		check(item["visibility"] == "private", label+" 只能接收 private 材料")
		check(item["intent"] == "preserve" || item["intent"] == "propose", label+" 只允许 preserve 或 propose")
		target := destinations[id]
		if target == "" {
			target = "workspace/" + intakeFolders[kind] + "/" + key + "/" + id + ".md"
		}
		name := strings.ToLower(target)
		check(!assigned[name], label+" 的接收路径重复")
		assigned[name], targets[id] = true, target
	}
	for id := range destinations {
		check(targets[id] != "", "--note-target 的 ID 不在接收清单中")
	}
	// A new file cannot also serve as the parent of another item or index.
	for name := range assigned {
		for i, c := range name {
			if c == '/' {
				check(!assigned[name[:i]], "接收路径中的文件与目录冲突")
			}
		}
	}
	// The same selection can arrive in a different order or at a new path.
	slices.SortFunc(items, func(a, b M) int { return strings.Compare(str(a, "id"), str(b, "id")) })
	var edits, entries, links []M
	uses := map[string][]string{}
	for _, item := range items {
		id, file := str(item, "id"), required(item, "file")
		ext := filepath.Ext(file)
		check(ext == ".md" || ext == ".txt", id+" 只接受 .md 或 .txt 文本")
		body := read(file, id)
		check(!attachment.Match(body), id+" 含附件或链接，请先整理为可独立阅读的纯文本")
		target := targets[id]
		edit := M{"target": target, "base": 0, "set": M{"text": string(body)}}
		entry := M{"id": id, "kind": item["kind"], "intent": item["intent"], "target": target, "version": 1}
		if deps := optionalStrings(item, "uses"); len(deps) != 0 {
			slices.Sort(deps)
			var refs []M
			for i, dep := range deps {
				check(targets[dep] != "" && (i == 0 || deps[i-1] != dep), id+" 的 uses 缺项或重复")
				refs = append(refs, M{"kind": "uses", "target": targets[dep]})
			}
			edit["refs"], entry["uses"], uses[id] = refs, deps, deps
		}
		edits, entries = append(edits, edit), append(entries, entry)
		links = append(links, M{"kind": "about", "target": target})
	}
	validateIntakeLinks(uses)
	mapping := M{"requestId": requestID, "items": entries}
	if len(unresolved) > 0 {
		mapping["unresolved"] = unresolved
	}
	edits = append(edits, M{"target": index, "base": 0, "set": M{"text": encode(mapping)}, "refs": links})
	return M{"mode": "edit", "requestId": requestID, "edits": edits},
		M{"requestId": requestID, "index": index, "items": len(items), "unresolved": len(unresolved)}
}

func validateIntakeLinks(uses map[string][]string) {
	active, done := map[string]bool{}, map[string]bool{}
	var visit func(string)
	visit = func(id string) {
		if done[id] {
			return
		}
		check(!active[id], id+" 的 uses 形成循环")
		active[id] = true
		for _, dep := range uses[id] {
			visit(dep)
		}
		active[id], done[id] = false, true
	}
	for id := range uses {
		visit(id)
	}
}

// A receipt proves that something committed. Verify what actually landed,
// including the pinned links, before skipping it on behalf of a new actor.
func verifyIntake(m manager, edits []M, record M, head int) {
	const conflict = "接收记录与交接包或现稿不符，请对照 receipt 和实际版本，保留手改"
	written := optionalRows(object(record, "data"), "written")
	check(len(written) == len(edits), conflict)
	targets := map[string]bool{}
	for _, w := range written {
		check(num(w["version"]) == 1, conflict)
		targets[str(w, "id")] = true
	}
	for _, edit := range edits {
		target := str(edit, "target")
		check(targets[target], conflict)
		data := m.note(target, head)
		v := object(data, "object")
		check(num(v["version"]) == 1 && v["commit"] == record["commit"] && eq(v["fields"], edit["set"]), conflict+" "+target)
		want, got := optionalRows(edit, "refs"), optionalRows(v, "refs")
		check(len(want) == len(got), conflict)
		for i, ref := range want {
			link := got[i]
			check(link["kind"] == ref["kind"] && link["target"] == ref["target"] && num(link["version"]) == 1 && link["at"] == record["commit"], conflict)
		}
	}
	checkIntakeFiles(m, edits, head)
}

// Preview checks object identity but does not create files. Catch a path
// occupied by a directory, an alias, or a file in a parent position. The
// Store checks again during the actual transaction.
func checkNewIntakePaths(project string, edits []M) error {
	root, err := os.OpenRoot(project)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, edit := range edits {
		target := str(edit, "target")
		if _, err := root.Lstat(filepath.FromSlash(target)); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("接收位置已占用或无法访问，请核对文件和目录 %s", target)
		}
	}
	return nil
}

// Check for external edits on both new and replayed requests.
func checkIntakeFiles(m manager, edits []M, head int) {
	last := m.reply("status", M{})
	check(num(last["commit"]) == head, "核对时作品发生变动，请重新运行 intake")
	data := object(last, "data")
	check(len(values(data["diagnostics"])) == 0, "请先核对作品 status 诊断")
	pending := map[string]bool{}
	for _, f := range rows(data, "files") {
		pending[str(f, "path")] = true
	}
	for _, edit := range edits {
		target := str(edit, "target")
		check(!pending[target], "接收位置有未同步的手改，请先核对 "+target)
	}
}
