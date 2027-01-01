package skill

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"story.studio/headless/internal/studio"
)

// Resolve never initializes or imports. An existing directory name alone
// doesn't establish ownership, and a title isn't a source identifier.
func resolve(args []string) (any, error) {
	f := options("resolve")
	src := f.String("source", "", "")
	root := f.String("root", "", "")
	if err := f.Parse(args); err != nil {
		return nil, err
	}
	if f.NArg() != 0 || !nonempty(*src) || f.NFlag() == 2 && !nonempty(*root) {
		return nil, flag.ErrHelp
	}
	source, err := filepath.Abs(*src)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(source)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("请指定普通小说文件，不使用链接")
	}
	title := strings.TrimSuffix(info.Name(), filepath.Ext(info.Name()))
	if !nonempty(title) || title == "." || title == ".." || !filepath.IsLocal(title) {
		return nil, errors.New("无法从小说文件名确定作品名")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) || len(bytes.TrimSpace(raw)) == 0 || bytes.IndexByte(raw, 0) >= 0 {
		return nil, errors.New("请提供非空 UTF-8 文本")
	}
	dir := filepath.Join(filepath.Dir(source), title)
	if *root != "" {
		dir, err = filepath.Abs(*root)
		if err != nil {
			return nil, err
		}
	}
	project := filepath.Join(dir, "project")
	result := M{"source": source, "title": title, "root": dir, "project": project, "free": filepath.Join(dir, "free"), "status": "new"}
	// Check physical ancestors too, including when an explicit output parent
	// is an alias of a subdirectory of a managed work.
	parent := filepath.Dir(dir)
	for {
		physical, e := filepath.EvalSymlinks(parent)
		if e == nil {
			parent = physical
			break
		}
		if !os.IsNotExist(e) || parent == filepath.Dir(parent) {
			return nil, e
		}
		parent = filepath.Dir(parent)
	}
	for ; ; parent = filepath.Dir(parent) {
		for _, marker := range []string{"docdb.json", "project.sqlite"} {
			if _, e := os.Lstat(filepath.Join(parent, marker)); e == nil {
				return nil, fmt.Errorf("作品目录不能嵌入已有库 %s", parent)
			} else if !os.IsNotExist(e) {
				return nil, e
			}
		}
		if parent == filepath.Dir(parent) {
			break
		}
	}
	entries, err := workEntries(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			return nil, fmt.Errorf("作品目录含无关文件或链接 %s", entry.Name())
		}
		switch entry.Name() {
		case "free":
			result["status"] = "free"
		case "project":
		default:
			return nil, fmt.Errorf("作品目录含未识别的目录 %s", entry.Name())
		}
	}
	files, err := workEntries(project)
	if err != nil || len(files) == 0 {
		return result, err
	}
	if _, err := localFile(project, "docdb.json"); err != nil {
		return nil, fmt.Errorf("已有非空目录或旧库，请保留并核对 %s: %w", project, err)
	}
	st := studio.Open(project)
	defer st.Close()
	catalog, err := call(st, "catalog", M{"kind": "novel", "limit": 2, "fields": []string{"id"}})
	if err != nil {
		return nil, err
	}
	data := catalog["data"].(M)
	novels := rows(data, "items")
	result["projectId"] = data["project"]
	switch len(novels) {
	case 0:
		result["status"] = "unverified" // e.g. interrupted after init
	case 1:
		original, err := call(st, "original", M{"target": novels[0]["id"], "at": data["at"]})
		if err != nil {
			return nil, err
		}
		result["status"] = "changed"
		if original["data"].(M)["content"] == string(raw) {
			result["status"] = "resume"
		}
	default:
		result["status"] = "ambiguous"
	}
	return result, nil
}

func workEntries(dir string) ([]os.DirEntry, error) {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("目录被文件或链接占用 %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := entries[:0]
	for _, e := range entries {
		if e.Name() != ".DS_Store" || !e.Type().IsRegular() {
			out = append(out, e)
		}
	}
	return out, nil
}
