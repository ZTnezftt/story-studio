package skill

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var spanPattern = regexp.MustCompile("^([0-9]+)(?:-([0-9]+))?$")

func passages(text string, keep []string) (string, bool, error) {
	lines := strings.Split(strings.TrimSuffix(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text), "\n"), "\n")
	if lines[0] != "---" || !slices.Contains(lines[1:], "---") {
		return "", false, errors.New("请核对源 SKILL.md 的 YAML 头")
	}
	last := slices.Index(lines[1:], "---") + 2
	manual := restricts(strings.Join(lines[1:last-1], "\n"), "disable-model-invocation", "false")
	parts := []string{}
	for _, span := range keep {
		m := spanPattern.FindStringSubmatch(span)
		if m == nil {
			return "", false, fmt.Errorf("请使用行号或起止行号 %s", span)
		}
		start, _ := strconv.Atoi(m[1])
		end := start
		if m[2] != "" {
			end, _ = strconv.Atoi(m[2])
		}
		if start <= last || end < start || end > len(lines) {
			return "", false, fmt.Errorf("只选择正文，按原顺序给出不重叠的有效行号 %s", span)
		}
		parts = append(parts, strings.Join(lines[start-1:end], "\n"))
		last = end
	}
	body := strings.Trim(strings.Join(parts, "\n\n"), "\n")
	if !nonempty(body) {
		return "", false, errors.New("未选择创作方法")
	}
	return body, manual, nil
}

func realDir(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func adapt(args []string) (any, error) {
	if len(args) < 2 {
		return nil, flag.ErrHelp
	}
	f := options("adapt")
	kind := f.String("role", "", "")
	desc := f.String("description", "", "")
	force := f.Bool("explicit-only", false, "")
	var keep, files []string
	f.Func("keep", "", func(v string) error { keep = append(keep, v); return nil })
	f.Func("include", "", func(v string) error { files = append(files, filepath.FromSlash(v)); return nil })
	if err := f.Parse(args[2:]); err != nil {
		return nil, err
	}
	r, ok := roles[*kind]
	if !ok || f.NArg() != 0 || len(keep) == 0 {
		return nil, flag.ErrHelp
	}
	name := filepath.Base(args[1])
	if !validName(name) {
		return nil, errors.New("请避开内置名称，目录名用小写字母、数字和单个连字符，最多 63 字符")
	}
	description := strings.TrimSpace(*desc)
	label := "StoryStudio " + r.product + "。" + description
	if description == "" || utf8.RuneCountInString(label) > 1024 || strings.ContainsAny(label, "<>\r\n") {
		return nil, errors.New("请用一行文字说明副本的适用场景")
	}
	src, err := realDir(args[0])
	if err != nil {
		return nil, err
	}
	parent, err := realDir(filepath.Dir(args[1]))
	if err != nil {
		return nil, err
	}
	dest := filepath.Join(parent, name)
	// Check ancestry by identity as well as spelling (case-insensitive volumes).
	root, err := os.Stat(src)
	if err != nil {
		return nil, err
	}
	for d := parent; ; d = filepath.Dir(d) {
		info, err := os.Stat(d)
		if err != nil {
			return nil, err
		}
		if os.SameFile(root, info) {
			return nil, errors.New("副本必须在源目录外")
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	entry, err := localFile(src, "SKILL.md")
	if err != nil {
		return nil, err
	}
	text, err := textFile(entry)
	if err != nil {
		return nil, err
	}
	body, manual, err := passages(text, keep)
	if err != nil {
		return nil, err
	}
	host, err := explicitPolicy(src)
	if err != nil {
		return nil, err
	}
	restricted := manual || host || *force
	includes := map[string]bool{}
	for _, rel := range files {
		key := strings.ToLower(filepath.ToSlash(rel))
		if includes[key] || strings.EqualFold(filepath.Base(rel), "SKILL.md") || key == "studio.json" {
			return nil, fmt.Errorf("请勿重复复制或引入其他 Skill 入口 %s", rel)
		}
		if key == policyFile && (restricted && !host || filepath.ToSlash(rel) != policyFile) {
			return nil, errors.New("请去掉 --include agents/openai.yaml，先核对调用限制")
		}
		if _, err = localFile(src, rel); err != nil {
			return nil, err
		}
		includes[key] = true
	}
	if err = os.Mkdir(dest, 0700); err != nil {
		return nil, err
	}
	// Only remove our own new staging directory on failure. Publish the
	// discoverable entry last, after all resources and policy are complete.
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(dest)
		}
	}()
	for _, rel := range files {
		dst := filepath.Join(dest, rel)
		if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return nil, err
		}
		in, err := os.OpenInRoot(src, rel)
		if err != nil {
			return nil, err
		}
		err = writeNew(dst, in)
		in.Close()
		if err != nil {
			return nil, err
		}
	}
	if restricted && !includes[policyFile] {
		path := filepath.Join(dest, policyFile)
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		if err = writeNew(path, strings.NewReader("policy:\n  allow_implicit_invocation: false\n")); err != nil {
			return nil, err
		}
	}
	marker := M{"role": *kind, "description": description, "explicitOnly": restricted}
	if err = writeJSON(filepath.Join(dest, "studio.json"), marker); err != nil {
		return nil, err
	}
	guide, contract := "../story-project/SKILL.md", "../story-project/references/"+*kind+".md"
	bundle, err := BundleRoot()
	if err != nil {
		return nil, err
	}
	if bundle != "" {
		// The extension may move after staging. Both links stay with the installation.
		link := func(rel string) (string, error) {
			path, err := localFile(bundle, "modules/story-project/"+rel)
			if err != nil {
				return "", err
			}
			return (&url.URL{Path: path}).EscapedPath(), nil
		}
		if guide, err = link("GUIDE.md"); err != nil {
			return nil, err
		}
		if contract, err = link("references/" + *kind + ".md"); err != nil {
			return nil, err
		}
	}
	quoted, _ := json.Marshal(label)
	content := fmt.Sprintf("---\nname: %q\ndescription: %s\n---\n\n先读[%s交接](%s)。本次只做%s。\n完整项目先由 [story-project](%s) 接手。受托时按选区直接交回本阶段成果，项目操作留给管理方。\n\n%s\n", name, quoted, r.product, contract, r.product, guide, body)
	if err = writeNew(filepath.Join(dest, "SKILL.md"), strings.NewReader(content)); err != nil {
		return nil, err
	}
	complete = true
	return M{"staged": dest, "files": len(files), "explicitOnly": restricted}, nil
}
