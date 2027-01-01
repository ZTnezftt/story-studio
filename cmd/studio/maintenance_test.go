package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"story.studio/headless/internal/skill"
	"story.studio/headless/internal/studio"
	"story.studio/headless/third_party/docdb"
)

// The developer guide is the inventory. Read source and compiled registries,
// never a developer's bin/, Git index, installed hooks or project directories.
const guide = "design/maintenance.md"

func source(t *testing.T, repo fs.FS, name string) string {
	t.Helper()
	b, err := fs.ReadFile(repo, name)
	if err != nil {
		t.Fatalf("%s: %v", guide, err)
	}
	return string(b)
}

type feature struct {
	title string
	rows  map[string][]string
}

func features(t *testing.T, text string) []feature {
	var result []feature
	titles := map[string]bool{}
	for _, section := range strings.Split(text, "\n### ")[1:] {
		title, body, _ := strings.Cut(section, "\n")
		body, _, _ = strings.Cut(body, "\n## ")
		intro, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
		if title == "" || titles[title] || intro == "" || strings.HasPrefix(intro, "- ") {
			t.Errorf("%s: expected unique title and maintenance instructions for %q", guide, title)
		}
		titles[title] = true
		f := feature{title, map[string][]string{}}
		for _, line := range strings.Split(body, "\n") {
			if !strings.HasPrefix(line, "- ") {
				continue
			}
			key, values, _ := strings.Cut(strings.TrimSpace(line[2:]), " ")
			if len(values) < 3 || !strings.HasPrefix(values, "`") || !strings.HasSuffix(values, "`") {
				t.Fatalf("%s / %s: use backticks for each entry in %q", guide, title, line)
			}
			for _, value := range strings.Split(values[1:len(values)-1], "` `") {
				if strings.Contains(value, "`") || strings.TrimSpace(value) == "" || slices.Contains(f.rows[key], value) {
					t.Fatalf("%s / %s: invalid or duplicate entry %q", guide, title, value)
				}
				f.rows[key] = append(f.rows[key], value)
			}
		}
		for _, key := range []string{"实现", "说明", "验证"} {
			if len(f.rows[key]) == 0 {
				t.Errorf("%s / %s: missing %s", guide, title, key)
			}
		}
		result = append(result, f)
	}
	return result
}

// For dispatchers without a registry, collect literal switch cases and
// equality checks on the selector. Match the receiver too (DocDB has
// both run and client.run).
func dispatchNames(t *testing.T, repo fs.FS, filename, function, variable string) map[string]bool {
	file, err := parser.ParseFile(gotoken.NewFileSet(), filename, source(t, repo, filename), parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	add := func(e ast.Expr) {
		v, ok := e.(*ast.BasicLit)
		if !ok || v.Kind != gotoken.STRING {
			t.Errorf("%s: update dispatchNames for nonliteral %s in %s", filename, variable, function)
			return
		}
		value, _ := strconv.Unquote(v.Value)
		names[value] = true
	}
	var body *ast.BlockStmt
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil {
			receiver := fn.Recv.List[0].Type
			if ptr, ok := receiver.(*ast.StarExpr); ok {
				receiver = ptr.X
			}
			name = fmt.Sprint(receiver) + "." + name
		}
		if name == function {
			body = fn.Body
			break
		}
	}
	if body == nil {
		t.Fatalf("%s: update dispatchNames for %s", filename, function)
	}
	for node := range ast.Preorder(body) {
		switch n := node.(type) {
		case *ast.SwitchStmt:
			if name, ok := n.Tag.(*ast.Ident); ok && name.Name == variable {
				for _, c := range n.Body.List {
					for _, expr := range c.(*ast.CaseClause).List {
						add(expr)
					}
				}
			}
		case *ast.BinaryExpr:
			if n.Op != gotoken.EQL {
				continue
			}
			if name, ok := n.X.(*ast.Ident); ok && name.Name == variable {
				add(n.Y)
			}
			if name, ok := n.Y.(*ast.Ident); ok && name.Name == variable {
				add(n.X)
			}
		}
	}
	return names
}

func exactWord(text, name string) bool {
	return regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_-])`).MatchString(text)
}

func getEntry(name string, params []string) string {
	return strings.TrimSpace("GET " + name + " " + strings.Join(slices.Sorted(slices.Values(params)), " "))
}

func entryPoints(t *testing.T, repo fs.FS) map[string]bool {
	want := map[string]bool{}
	native := dispatchNames(t, repo, "internal/studio/store.go", "Store.run", "op")
	maps.Copy(native, dispatchNames(t, repo, "internal/studio/query.go", "session.query", "op"))
	for _, cmd := range commands.commands {
		want[cmd.Permission+" "+cmd.Name] = true
		if cmd.Handler == "native" {
			if !native[cmd.Name] && len(docdb.ReadParameters(cmd.Name)) == 0 {
				t.Errorf("%s: native command missing core dispatch", cmd.Name)
			}
			delete(native, cmd.Name)
		}
		if cmd.Script != nil {
			for _, action := range cmd.Script.Actions {
				want[cmd.Permission+" "+cmd.Name+" "+action.Name] = true
			}
		}
	}
	for name := range native {
		t.Errorf("%s: core operation missing native command registration", name)
	}
	for name := range dispatchNames(t, repo, "cmd/docdb/main.go", "client.run", "cmd") {
		want["DocDB "+name] = true
	}
	for name := range dispatchNames(t, repo, "cmd/studio/serve.go", "editorRoutes", "kind") {
		if _, listed := publicQueries[name]; !listed {
			want["HTTP "+name] = true
		}
	}
	for name, params := range publicQueries {
		want[getEntry(name, params)] = true
		c := commands.commands[name]
		if c.Permission != "read" || c.Handler != "native" {
			t.Errorf("public GET %s must map to a native read", name)
		}
		for _, param := range params {
			if !slices.Contains(c.Parameters, param) || param == "workspace" || param == "session" {
				t.Errorf("review public GET %s parameter %s", name, param)
			}
		}
	}
	return want
}

type materials struct {
	docs, manual, tests string
}

func (f feature) load(t *testing.T, repo fs.FS, covered map[string]bool) materials {
	var docs, manual, tests string
	for _, kind := range []string{"实现", "说明", "验证"} {
		for _, name := range f.rows[kind] {
			content := source(t, repo, name)
			if strings.TrimSpace(content) == "" {
				t.Errorf("%s: empty %s %s", f.title, kind, name)
			}
			covered[name] = true
			switch kind {
			case "说明":
				if !strings.HasSuffix(name, ".md") || name == guide {
					t.Errorf("%s: expected user or developer documentation in %s", f.title, name)
				}
				docs += "\n" + content
				if strings.HasPrefix(name, "design/headless/manual/") {
					manual += "\n" + content
				}
			case "验证":
				if !strings.HasSuffix(name, "_test.go") && !(strings.HasPrefix(name, "tests/") && strings.HasSuffix(name, ".py")) {
					t.Errorf("%s: expected test in %s", f.title, name)
				}
				tests += "\n" + content
			}
		}
	}
	return materials{docs, manual, tests}
}

func (m materials) check(t *testing.T, title, key, name string) {
	if key == "GET" || key == "HTTP" {
		if !exactWord(m.docs, "/v1/"+name) || !regexp.MustCompile(`["'](/v1/)?`+regexp.QuoteMeta(name)+`[?"'/]`).MatchString(m.tests) {
			t.Errorf("%s: document and test the /v1/%s endpoint", title, name)
		}
		return
	}
	if !exactWord(m.docs, name) {
		t.Errorf("%s / %s: add %q to a listed 说明", guide, title, name)
	}
	op, action, script := strings.Cut(name, " ")
	if key != "DocDB" {
		page, err := commands.help(strings.Fields(name))
		if err != nil {
			t.Fatal(err)
		}
		for _, param := range page.Parameters {
			// Script positionals are illustrated by example values.
			if (!script || strings.HasPrefix(param, "--")) && !exactWord(m.docs, param) {
				t.Errorf("%s: document %s parameter %q in a listed 说明", title, name, param)
			}
		}
	}
	if script {
		if !regexp.MustCompile(`(\(|["']` + regexp.QuoteMeta(op) + `["'],)\s*["']` + regexp.QuoteMeta(action) + `["']`).MatchString(m.tests) {
			t.Errorf("%s: exercise %q in a script test", title, name)
		}
		if !exactWord(m.manual, name) {
			t.Errorf("%s: document %q in the task manual", title, name)
		}
		return
	}
	if !strings.Contains(m.tests, strconv.Quote(op)) && !strings.Contains(m.tests, "'"+op+"'") {
		t.Errorf("%s / %s: add a regression using %q to a listed 验证", guide, title, name)
	}
}

func TestMaintenance(t *testing.T) {
	repo := os.DirFS("../..")
	want := entryPoints(t, repo)
	covered := map[string]bool{}
	sections := features(t, source(t, repo, guide))
	for _, f := range sections {
		m := f.load(t, repo, covered)
		for key, values := range f.rows {
			if key == "实现" || key == "说明" || key == "验证" {
				continue
			}
			for _, name := range values {
				entry := key + " " + name
				if key == "GET" {
					parts := strings.Fields(name)
					name = parts[0]
					entry = getEntry(name, parts[1:])
				}
				if !want[entry] {
					t.Errorf("%s / %s: stale, duplicate or incorrect permission: %s", guide, f.title, entry)
					continue
				}
				delete(want, entry)
				m.check(t, f.title, key, name)
			}
		}
	}
	for entry := range want {
		t.Errorf("%s: register %q with its implementation, documentation and tests", guide, entry)
	}
	checkFiles(t, repo, covered)
	checkLinks(t, repo, covered)
	checkWorkflowDefinitions(t, repo, covered)
}

// Definitions are selected by the authoring agent. Keep their discovery and
// metadata in the standalone package, separate from the CLI help registry.
func checkWorkflowDefinitions(t *testing.T, repo fs.FS, covered map[string]bool) {
	const root = ".agents/skills/story-workflow/"
	entry := source(t, repo, root+"SKILL.md")
	for name := range covered {
		if !strings.HasPrefix(name, ".agents/skills/") || path.Base(name) != "WORKFLOW.md" {
			continue
		}
		rel, ok := strings.CutPrefix(name, root)
		if !ok || !workflowListed(entry, rel, source(t, repo, name)) {
			t.Errorf("%s: expected one linked, versioned definition under %sworkflows", name, root)
		}
	}
}

func workflowListed(entry, rel, body string) bool {
	id := path.Base(path.Dir(rel))
	return rel == "workflows/"+id+"/WORKFLOW.md" &&
		regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(id) &&
		strings.Contains(entry, "]("+rel+")") &&
		regexp.MustCompile("(?m)^标识 `"+id+"`，版本 `[1-9][0-9]*`").MatchString(body)
}

func TestMaintenanceWorkflowDefinitions(t *testing.T) {
	const rel = "workflows/extra/WORKFLOW.md"
	const entry = "[试写](" + rel + ")"
	const body = "# 试写\n\n标识 `extra`，版本 `1`。"
	if !workflowListed(entry, rel, body) || workflowListed("", rel, body) ||
		workflowListed(entry, rel, strings.Replace(body, "extra", "other", 1)) ||
		workflowListed(entry, rel, strings.Replace(body, "1", "0", 1)) {
		t.Fatal("workflow links, ids and positive revisions must agree")
	}
}

// Scope discovery to product sources and regression tools. Local projects, scratch files and
// separately installed creative role copies aren't repository features.
func checkFiles(t *testing.T, repo fs.FS, covered map[string]bool) {
	for _, dir := range []string{"cmd", "internal", "distribution", "examples", ".agents/skills", "design/headless/manual", "tests"} {
		err := fs.WalkDir(repo, dir, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), ".") && name != dir {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if path.Dir(name) == ".agents/skills" && !covered[name+"/SKILL.md"] {
					if b, err := fs.ReadFile(repo, name+"/studio.json"); err == nil {
						var marker struct {
							Role, Description string
							ExplicitOnly      *bool
						}
						if json.Unmarshal(b, &marker) != nil || (marker.Role != "screenplay" && marker.Role != "storyboard") || strings.TrimSpace(marker.Description) == "" || marker.ExplicitOnly == nil {
							t.Errorf("invalid %s/studio.json: check role, description and explicitOnly", name)
						}
						return fs.SkipDir
					}
				}
				return nil
			}
			if strings.HasSuffix(name, "_test.go") || covered[name] {
				return nil
			}
			switch path.Ext(name) {
			case ".go", ".py", ".json", ".html", ".md", ".yaml", ".cjs", ".in":
				t.Errorf("%s: missing feature for %s", guide, name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

var developerInstructions = regexp.MustCompile(`git (merge|push|rebase|cherry-pick)\b|合入开发分支|合并主线|盲测工单`)

func TestMaintenanceAudience(t *testing.T) {
	if !developerInstructions.MatchString("git merge dev") || developerInstructions.MatchString("合并角色，保留原分支剧情") {
		t.Fatal("audience rule must distinguish product instructions")
	}
}

func checkLinks(t *testing.T, repo fs.FS, covered map[string]bool) {
	const manual = "design/headless/manual/README.md"
	links := regexp.MustCompile(`\]\(([^()# :]*)(?:#([^ )]+))?(?: "[^"]*")?\)`)
	invocations := regexp.MustCompile(`bin/studio ("\$P"|作品目录|help) ([a-z][a-z0-9-]*)(?: ([a-z][a-z0-9-]*))?`)
	index := map[string]bool{}
	for _, name := range []string{guide, "AGENTS.md", "README.md", "design/headless/README.md", "design/headless/commands.md", manual} {
		covered[name] = true
	}
	for name := range covered {
		if path.Ext(name) != ".md" {
			continue
		}
		text := source(t, repo, name)
		if strings.HasPrefix(name, ".agents/skills/") || path.Dir(name) == path.Dir(manual) {
			if hit := developerInstructions.FindString(text); hit != "" {
				t.Errorf("%s: move developer instructions %q to design/development", name, hit)
			}
		}
		// Check literal examples in active instructions, without evaluating
		// shell text, reading @files or treating historical notes as commands.
		if name == "README.md" || strings.HasPrefix(name, ".agents/skills/") || path.Dir(name) == path.Dir(manual) {
			for _, call := range invocations.FindAllStringSubmatch(text, -1) {
				c, exists := commands.commands[call[2]]
				args := []string{call[2]}
				if c.Script != nil && call[3] != "" {
					args = append(args, call[3])
				}
				if _, err := commands.help(args); err != nil || !exists && call[1] != "help" {
					t.Errorf("%s: unknown command in %q", name, call[0])
				}
			}
		}
		for _, m := range links.FindAllStringSubmatch(text, -1) {
			target := name
			if m[1] != "" {
				target = path.Join(path.Dir(name), m[1])
			}
			if _, err := fs.Stat(repo, target); err != nil {
				t.Errorf("%s: broken local link %s", name, m[1])
			} else if m[2] != "" && path.Ext(target) == ".md" && !hasHeading(source(t, repo, target), m[2]) {
				t.Errorf("%s: missing heading %s#%s", name, target, m[2])
			}
			if target == guide {
				index[name] = true
			}
			if name == manual {
				index[target] = true
			}
		}
	}
	for _, name := range []string{"AGENTS.md", "README.md", "design/headless/README.md", "design/headless/commands.md"} {
		if !index[name] {
			t.Errorf("%s: missing link to %s", name, guide)
		}
	}
	for name := range covered {
		if path.Dir(name) == path.Dir(manual) && name != manual && path.Ext(name) == ".md" && !index[name] {
			t.Errorf("%s: missing link to %s", manual, name)
		}
	}
}

// Local guides use simple, unique ATX headings and unescaped fragments.
func hasHeading(text, anchor string) bool {
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "#") {
			id := strings.Map(func(r rune) rune {
				switch {
				case r == ' ':
					return '-'
				case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
					return unicode.ToLower(r)
				}
				return -1
			}, strings.TrimSpace(strings.TrimLeft(line, "#")))
			if id == anchor {
				return true
			}
		}
	}
	return false
}

// Manager commands live outside the Studio registry. Check their long
// options against the operational guides and CLI regressions as well.
func TestMaintenanceProjectOptions(t *testing.T) {
	repo := os.DirFS("../..")
	collect := func(glob string) string {
		names, err := fs.Glob(repo, glob)
		if err != nil || len(names) == 0 {
			t.Fatalf("missing %s: %v", glob, err)
		}
		var b strings.Builder
		for _, name := range names {
			b.WriteString(source(t, repo, name))
			b.WriteByte('\n')
		}
		return b.String()
	}
	const root = ".agents/skills/story-project/"
	docs := collect(root+"references/*.md") + collect(".agents/skills/*/SKILL.md")
	tests := collect("tests/*.py") + collect("internal/skill/*_test.go")
	var help strings.Builder
	for _, args := range [][]string{{"help"}, {"episode", "--help"}} {
		if err := skill.Run(args, &help); err != nil {
			t.Fatal(err)
		}
	}
	flags := regexp.MustCompile(`--[a-z0-9-]+`)
	for _, arg := range flags.FindAllString(help.String(), -1) {
		if !exactWord(docs, arg) || !exactWord(tests, arg) {
			t.Errorf("document %s in story-project/references and exercise it in tests", arg)
		}
	}
	if skillCovered("intake", "--skill intake-v2", `"--skill", "intake"`) ||
		skillCovered("intake", "--skill intake", `"--skill", "choose"`) {
		t.Fatal("a different tool cannot cover intake")
	}
	for _, match := range regexp.MustCompile(`(?m)^studio --skill ([a-z0-9-]+) `).FindAllStringSubmatch(help.String(), -1) {
		if !skillCovered(match[1], docs, tests) {
			t.Errorf("document --skill %s and exercise the CLI invocation", match[1])
		}
	}
}

// Check each tool independently of flags shared across commands.
func skillCovered(name, docs, tests string) bool {
	invoke := regexp.MustCompile(`["']--skill["']\s*,\s*["']` + regexp.QuoteMeta(name) + `["']`)
	return exactWord(docs, "--skill "+name) && invoke.MatchString(tests)
}

// Check each association, not just the presence of a shared name like
// "version" somewhere in a guide. The table can group identical rows.
func TestMaintenanceParameters(t *testing.T) {
	const index = "design/headless/parameters.md"
	type pair struct{ arg, op string }
	want := map[pair]bool{}
	add := func(parts ...string) {
		page, err := commands.help(parts)
		if err != nil {
			t.Fatal(err)
		}
		for _, arg := range page.Parameters {
			want[pair{arg, page.Name}] = true
		}
		if page.WithLock {
			want[pair{"--with-lock", page.Name}] = true
			if page.Permission != "write" || page.Handler != "native" || !strings.Contains(page.Note, "--with-lock") {
				t.Errorf("%s: --with-lock needs a documented local write", page.Name)
			}
		}
		if page.Raw {
			want[pair{"--raw", page.Name}] = true
		}
		if page.Compact {
			want[pair{"--compact", page.Name}] = true
		}
	}
	for name, c := range commands.commands {
		if c.Script == nil {
			add(name)
			continue
		}
		for _, action := range c.Script.Actions {
			add(name, action.Name)
		}
	}
	for line := range strings.Lines(source(t, os.DirFS("../.."), index)) {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		args, names, ok := strings.Cut(strings.Trim(strings.TrimSpace(line), "| `"), "` | `")
		if !ok {
			t.Fatalf("%s: malformed row %s", index, line)
		}
		for _, arg := range strings.Split(args, "`、`") {
			for _, name := range strings.Split(names, "`、`") {
				p := pair{arg, name}
				if !want[p] {
					t.Errorf("%s: stale or duplicate %s for %s", index, arg, name)
				}
				delete(want, p)
			}
		}
	}
	for p := range want {
		t.Errorf("%s: add %s for %s", index, p.arg, p.op)
	}
}

func TestMaintenanceSchemas(t *testing.T) {
	repo := os.DirFS("../..")
	s := studio.Open(t.TempDir())
	defer s.Close()
	paths, err := fs.Glob(repo, "internal/studio/schema/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range paths {
		kind := strings.TrimSuffix(path.Base(name), ".json")
		format := kind + "/1"
		var schema struct {
			Properties map[string]struct {
				Const string `json:"const"`
			} `json:"properties"`
		}
		if err := json.Unmarshal([]byte(source(t, repo, name)), &schema); err != nil {
			t.Fatal(err)
		}
		if spec, ok := schema.Properties["format"]; ok {
			if !strings.HasPrefix(spec.Const, kind+"/") {
				t.Fatalf("%s: missing or invalid format.const", name)
			}
			format = spec.Const
		}
		reply := s.Run(studio.M{"op": "schema", "format": format})
		if reply["ok"] != true || !exactWord(commands.commands["schema"].Note, format) {
			t.Errorf("%s: missing schema dispatch or help for %s", name, format)
			continue
		}
		doc := "design/headless/formats.md"
		if format == "catalog/1" || format == "history/1" {
			doc = "design/headless/content-api.md"
		}
		text := source(t, repo, doc)
		if doc == "design/headless/formats.md" {
			// Fields of another product with the same name don't count.
			sections := strings.Split(text, "\n## ")
			text = ""
			for _, section := range sections {
				title, _, _ := strings.Cut(section, "\n")
				if strings.Contains(title, "通用约定") || exactWord(title, format) {
					text += section + "\n"
				}
			}
		}
		var walk func(any)
		walk = func(v any) {
			switch obj := v.(type) {
			case studio.M:
				properties, _ := obj["properties"].(studio.M)
				for field := range properties {
					if !exactWord(text, field) {
						t.Errorf("%s: document field %q in %s", format, field, doc)
					}
				}
				for _, child := range obj {
					walk(child)
				}
			case []any:
				for _, child := range obj {
					walk(child)
				}
			}
		}
		walk(reply["data"])
	}
}

func TestMaintenanceDocDB(t *testing.T) {
	// Both clients embed this code. Check for newly added sources too:
	// shasum -c alone only examines entries already in the manifest.
	repo := os.DirFS("../../third_party/docdb")
	manifest := map[string]string{}
	for line := range strings.Lines(source(t, repo, "EMBEDDED.sha256")) {
		hash, name, ok := strings.Cut(strings.TrimSpace(line), "  ")
		if !ok || manifest[name] != "" {
			t.Fatalf("malformed or duplicate EMBEDDED.sha256 entry: %s", line)
		}
		manifest[name] = hash
	}
	err := fs.WalkDir(repo, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			return err
		}
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(source(t, repo, name))))
		if manifest[name] != hash {
			t.Errorf("review third_party/docdb/%s and update EMBEDDED.sha256", name)
		}
		delete(manifest, name)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range manifest {
		t.Errorf("stale EMBEDDED.sha256 entry %s", name)
	}
}

// Reports may include reviewed aggregate counters. Neither raw invocations
// nor session values belong to publishable test documentation.
var trialCredential = regexp.MustCompile("(?i)(?:STUDIO_SESSION|session|sessionToken)[\x22' =:]+[a-f0-9]{64}\\b")

// lock --raw has no field name. Match a standalone value even in copied
// console output, while allowing labelled digests and redacted examples.
var rawTrialSession = regexp.MustCompile(`(?im)^[ \t]*(?:[>|][ \t]*)?(?:stdout[ :=\t]+)?["']?[a-f0-9]{64}["']?[ \t\r]*$`)

func privateTrialData(name string, content []byte) bool {
	base := strings.ToLower(path.Base(name))
	return strings.HasSuffix(base, "calls.log") || strings.HasPrefix(base, "calls-") && strings.HasSuffix(base, ".log") || base == "events.jsonl" ||
		trialCredential.Match(content) || rawTrialSession.Match(content)
}

func TestMaintenanceTrialPrivacy(t *testing.T) {
	for _, bad := range []struct{ name, value string }{
		{"sample-calls.log", ""}, {"raw/calls-project-a-rounds40.log", ""}, {"events.jsonl", ""},
		{"renamed.txt", "log\n" + strings.Repeat("a", 64) + "\r\nnext"},
		{"report.md", "> stdout: " + strings.Repeat("B", 64)},
		{"README.md", "STUDIO_SESSION=" + strings.Repeat("a", 64)},
		{"README.md", `{"session":"` + strings.Repeat("b", 64) + `"}`},
	} {
		if !privateTrialData(bad.name, []byte(bad.value)) {
			t.Errorf("ignored private trial data in %s", bad.name)
		}
	}
	for _, safe := range []string{"STUDIO_SESSION=REDACTED", "sha256=" + strings.Repeat("a", 64), "session count 28"} {
		if privateTrialData("README.md", []byte(safe)) {
			t.Fatal("placeholder or aggregate flagged")
		}
	}
	repo := os.DirFS("../..")
	for _, root := range []string{"docs", "design"} {
		if _, err := fs.Stat(repo, root); os.IsNotExist(err) {
			continue
		}
		err := fs.WalkDir(repo, root, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			switch strings.ToLower(path.Ext(name)) {
			case ".log", ".jsonl", ".ndjson", ".md", ".json", ".txt", ".csv", ".tsv":
				b, err := fs.ReadFile(repo, name)
				if err != nil {
					return err
				}
				if privateTrialData(name, b) {
					t.Errorf("%s: keep raw logs private and redact session values", name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
