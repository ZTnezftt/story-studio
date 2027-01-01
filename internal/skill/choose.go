package skill

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"

	"story.studio/headless/internal/studio"
)

// The release builder selects the single-Skill layout at link time.
// Explicit --skills directories keep the external registration contract.
var layout = "source"

func installationRoot() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if layout == "bundle" {
		exe, err = filepath.EvalSymlinks(exe)
		if err != nil {
			return "", err
		}
	}
	return filepath.Dir(filepath.Dir(exe)), nil
}

// BundleRoot returns the installed Skill directory, or "" for source builds.
func BundleRoot() (string, error) {
	if layout != "bundle" {
		return "", nil
	}
	return installationRoot()
}

func choose(args []string) (any, error) {
	if len(args) < 1 {
		return nil, flag.ErrHelp
	}
	kind := args[0]
	r, ok := roles[kind]
	if !ok {
		return nil, fmt.Errorf("invalid choice %q，请选 screenplay 或 storyboard", kind)
	}
	f := options("choose")
	list := f.Bool("list", false, "")
	project := f.String("project", "", "")
	config := f.String("config", "", "")
	use := f.String("use", "", "")
	save := f.String("save", "", "")
	root := f.String("skills", "", "")
	if err := f.Parse(args[1:]); err != nil {
		return nil, err
	}
	invalid := false
	f.Visit(func(v *flag.Flag) {
		if !nonempty(v.Value.String()) {
			invalid = true
		}
	})
	if *list && (*use != "" || *project != "") {
		return nil, flag.ErrHelp
	}
	if invalid || f.NArg() != 0 || *project == "" && (*config != "" || *save != "") {
		return nil, flag.ErrHelp
	}
	builtinFile := "SKILL.md"
	if *root == "" {
		base, err := installationRoot()
		if err != nil {
			return nil, err
		}
		if layout == "bundle" {
			*root = filepath.Join(base, "modules")
			builtinFile = "GUIDE.md"
		} else {
			*root = filepath.Join(base, ".agents", "skills")
		}
	}
	dir, err := realDir(*root)
	if err != nil {
		return nil, err
	}
	if *project == "" {
		return selectRole(dir, builtinFile, kind, *use, nil, *list)
	}
	st := studio.Open(*project)
	defer st.Close()
	c, err := loadConfig(st, *config)
	if err != nil {
		return nil, err
	}
	result, err := selectRole(dir, builtinFile, kind, *use, c.saved, false)
	if err != nil {
		return nil, err
	}
	if *save == "" || result["status"] == "choose" || result["reason"] == "builtin" || c.saved[r.label] == result["name"] {
		return result, nil
	}
	c.saved[r.label] = result["name"]
	commit, err := c.persist(st, *save)
	if err != nil {
		return nil, err
	}
	result["commit"] = commit
	return result, nil
}

func selectRole(dir, builtinFile, kind, requested string, saved M, list bool) (M, error) {
	r := roles[kind]
	name, reason := requested, "requested"
	if requested == "" {
		if _, ok := saved[r.label]; ok {
			name, reason = str(saved, r.label), "project"
		} else {
			reason = "only"
		}
	}
	var entries []os.DirEntry
	if reason == "only" {
		var err error
		entries, err = os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
	} else if validName(name) {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err == nil && info.Name() == name {
			entries = []os.DirEntry{fs.FileInfoToDirEntry(info)}
		}
	}
	choices := []M{}
	for _, e := range entries {
		if !e.IsDir() || !validName(e.Name()) || reason != "only" && e.Name() != name {
			continue
		}
		folder := filepath.Join(dir, e.Name())
		marker, err := localFile(folder, "studio.json")
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		spec, err := readJSON(marker)
		if err != nil {
			return nil, err
		}
		if spec["role"] != kind {
			continue
		}
		explicit, ok := spec["explicitOnly"].(bool)
		if !ok || !nonempty(str(spec, "description")) {
			return nil, fmt.Errorf("请检查 %s 的说明与调用限制", marker)
		}
		if _, err = localFile(folder, "SKILL.md"); err != nil {
			return nil, fmt.Errorf("%s 缺少有效入口，请恢复或重新选择", e.Name())
		}
		restricted, err := explicitPolicy(folder)
		if err != nil {
			return nil, err
		}
		choices = append(choices, M{"name": e.Name(), "description": spec["description"], "explicitOnly": explicit || restricted})
	}
	if list {
		result := M{"role": r.label, "status": "list", "options": choices}
		if _, err := localFile(dir, filepath.Join(r.builtin, builtinFile)); err == nil {
			result["builtin"] = r.builtin
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		return result, nil
	}
	if reason != "only" && name != r.builtin && len(choices) == 0 {
		return nil, fmt.Errorf("%s %s 未安装或职责不符，请恢复或重新选择", r.label, name)
	}
	if requested == "" && len(choices) > 0 && (len(choices) > 1 || choices[0]["explicitOnly"] == true) {
		return M{"role": r.label, "status": "choose", "options": choices}, nil
	}
	if reason == "only" {
		if len(choices) == 0 {
			name, reason = r.builtin, "builtin"
		} else {
			name = str(choices[0], "name")
		}
	}
	file := "SKILL.md"
	if name == r.builtin {
		file = builtinFile
	}
	entry, err := localFile(dir, filepath.Join(name, file))
	if err != nil {
		return nil, fmt.Errorf("%s 缺少有效入口，请恢复或重新选择", name)
	}
	return M{"role": r.label, "name": name, "status": "selected", "reason": reason, "path": entry}, nil
}

type configuration struct {
	path           string
	base           int
	hash           string
	content, saved M
}

func call(st *studio.Store, op string, fields M) (M, error) {
	req := maps.Clone(fields)
	req["op"] = op
	if key := os.Getenv("STUDIO_SESSION"); key != "" {
		req["session"] = key
	}
	reply := st.Run(req)
	if reply["ok"] != true {
		return nil, fmt.Errorf("%s %v", op, reply["error"])
	}
	if reply["warning"] != nil {
		return nil, fmt.Errorf("%s @%v %v", op, reply["commit"], reply["warning"])
	}
	return reply, nil
}

func loadConfig(st *studio.Store, path string) (configuration, error) {
	c := configuration{content: M{}, saved: M{}}
	req := M{"limit": 1}
	if path != "" {
		req["config"] = path
	}
	reply, err := call(st, "handoff", req)
	if err != nil {
		return c, err
	}
	ctx := reply["data"].(M)
	row, ok := ctx["config"].(M)
	if !ok {
		return c, errors.New("有多套创作配置，请明确 --config")
	}
	if row["pending"] == true || ctx["diagnosticCount"] != 0 {
		return c, errors.New("请先核对创作配置的手改或项目诊断")
	}
	c.path = str(row, "id")
	if row["missing"] != true {
		reply, err = call(st, "read", M{"target": c.path, "at": ctx["through"]})
		if err != nil {
			return c, err
		}
		data := reply["data"].(M)
		obj := data["object"].(*studio.Object)
		if obj.Kind != "note" || obj.ID != c.path || obj.Version != row["version"] || !nonempty(str(data, "hash")) {
			return c, errors.New("请重新核对创作配置版本")
		}
		c.base, c.hash = obj.Version, str(data, "hash")
		c.content, err = studio.Parse([]byte(str(obj.Fields, "text")))
		if err != nil {
			return c, errors.New("创作配置须为 JSON 对象，请保留原文并核对")
		}
		if v, ok := c.content["创作工具"]; ok {
			c.saved, ok = v.(M)
			if !ok {
				return c, errors.New("创作工具须为 JSON 对象，请保留原文并核对")
			}
		}
	}
	c.content["创作工具"] = c.saved
	return c, nil
}

func (c configuration) persist(st *studio.Store, id string) (any, error) {
	b, err := json.Marshal(c.content)
	if err != nil {
		return nil, err
	}
	fields := M{"text": string(b)}
	edit := M{"target": c.path, "base": c.base, "set": fields}
	if c.base > 0 {
		edit["baseHash"] = c.hash
	}
	req := M{"mode": "edit", "requestId": id, "edits": []M{edit}}
	preview, err := call(st, "preview", req)
	if err != nil {
		return nil, err
	}
	data := preview["data"].(M)
	plan, _ := data["plan"].(M)
	written, _ := plan["written"].([]M)
	if data["changes"] != 1 || len(written) != 1 || written[0]["id"] != c.path || written[0]["version"] != c.base+1 || !reflect.DeepEqual(written[0]["after"], fields) {
		return nil, errors.New("预览与创作配置不符，未提交")
	}
	reply, err := call(st, "submit", req)
	if err != nil {
		return nil, err
	}
	receipt, err := call(st, "receipt", M{"requestId": id})
	if err != nil {
		return nil, err
	}
	expected, _ := json.Marshal(reply)
	record, _ := json.Marshal(receipt["data"].(M)["record"])
	if string(expected) != string(record) {
		return nil, errors.New("请核对保存回执")
	}
	saved, err := call(st, "read", M{"target": c.path})
	if err != nil {
		return nil, err
	}
	obj := saved["data"].(M)["object"].(*studio.Object)
	if !reflect.DeepEqual(obj.Fields, fields) || obj.Commit != reply["commit"] || obj.Version != c.base+1 {
		return nil, errors.New("回读与创作配置不符，请核对")
	}
	return obj.Commit, nil
}
