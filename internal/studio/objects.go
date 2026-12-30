package studio

import (
	"embed"
	"fmt"
	"strconv"
	"strings"
	"sync"

	js "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

//go:embed schema/*.json
var files embed.FS
var shape = map[string]string{"novel": "chapters", "chapter": "paragraphs", "screenplay": "episodes", "episode": "scenes", "scene": "blocks", "storyboard": "shots"}
var child = map[string]string{"novel": "chapter", "chapter": "paragraph", "screenplay": "episode", "episode": "scene", "scene": "block", "storyboard": "shot"}

func productFormat(kind string) string {
	if kind == "storyboard" {
		return "storyboard/2"
	}
	return kind + "/1"
}

func schemaDoc(format string) M {
	switch format {
	case "novel/1", "screenplay/1", "storyboard/2", "catalog/1", "history/1":
	default:
		fail("INVALID_FORMAT", "expected novel/1, screenplay/1, storyboard/2, catalog/1 or history/1")
	}
	b, e := files.ReadFile("schema/" + strings.SplitN(format, "/", 2)[0] + ".json")
	must(e)
	var doc M
	decode(string(b), &doc)
	return doc
}

var compiled = sync.OnceValue(func() map[string]*js.Schema {
	result := map[string]*js.Schema{}
	for _, name := range []string{"novel", "screenplay", "storyboard"} {
		c := js.NewCompiler()
		uri := "https://local.invalid/" + name + ".json"
		must(c.AddResource(uri, schemaDoc(productFormat(name))))
		for k := name; k != ""; k = child[k] {
			sh, e := c.Compile(uri)
			must(e)
			result[k] = sh
			if k == name {
				uri += "#"
			}
			if k == "storyboard" {
				uri += "/properties/scenes/items"
			}
			uri += "/properties/" + shape[k] + "/items"
		}
	}
	return result
})

func validate(k string, p M) { validateAt(k, p, "") }
func validateAt(k string, p M, path string) {
	sh := compiled()[k]
	if sh == nil {
		fail("INVALID_FORMAT", "unknown product "+k)
	}
	if err := sh.Validate(as[M](p)); err != nil {
		if path != "" {
			if v, ok := err.(*js.ValidationError); ok {
				for len(v.Causes) > 0 {
					v = v.Causes[0]
				}
				for _, key := range v.InstanceLocation {
					path = keyPath(path, key)
				}
				switch k := v.ErrorKind.(type) {
				case *kind.Required:
					if len(k.Missing) > 0 {
						path = keyPath(path, k.Missing[0])
					}
				case *kind.AdditionalProperties:
					if len(k.Properties) > 0 {
						path = keyPath(path, k.Properties[0])
					}
				}
			}
			failAt("INVALID_FORMAT", path, err.Error())
		}
		fail("INVALID_FORMAT", err.Error())
	}
}

type Link struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Version int    `json:"version"`
	At      int    `json:"at"`
}
type Basis struct {
	Project  string `json:"project"`
	Snapshot string `json:"snapshot,omitempty"`
	Target   string `json:"target"`
	At       int    `json:"at"`
}
type Object struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Key       string   `json:"key,omitempty"`
	Root      string   `json:"root"`
	Parent    string   `json:"parent,omitempty"`
	Version   int      `json:"version"`
	Commit    int      `json:"commit"`
	Fields    M        `json:"fields"`
	Children  []string `json:"children,omitempty"`
	Refs      []Link   `json:"refs,omitempty"`
	Basis     *Basis   `json:"basis,omitempty"`
	Protected bool     `json:"protected,omitempty"`
}

// Hash covers identity, revision, full content, order and pinned references.
func (o *Object) Hash() string { return sum([]byte(enc(o))) }

func (o *Object) space() string {
	if o.Kind == "note" || o.Kind == "file" {
		return "internal"
	}
	return "creative"
}
func (s *session) assemble(o *Object, at int, index map[string]*Object) M {
	p := as[M](o.Fields)
	if o.Kind == "shot" {
		exchangeShot(p)
	}
	if o.Key != "" {
		p["key"] = o.Key
		if index != nil {
			index[o.Key] = o
		}
	}
	if field := shape[o.Kind]; field != "" {
		items := []M{}
		for _, cid := range o.Children {
			items = append(items, s.assemble(s.get(cid, at), at, index))
		}
		if o.Kind == "storyboard" {
			expandBoard(p, items)
		} else {
			p[field] = items
		}
	}
	return p
}
func (s *session) product(o *Object, at int) M {
	p := s.assemble(o, at, nil)
	if o.Kind == "episode" {
		parent := s.get(o.Parent, at)
		return M{"format": "screenplay/1", "title": parent.Fields["title"], "episodes": []M{p}}
	}
	return p
}
func (s *session) fingerprint(o *Object, p M, at int) string {
	title := ""
	if o.Kind == "episode" {
		title = str(s.get(o.Parent, at).Fields, "title")
	}
	return sum([]byte(enc([]any{o.ID, title, p})))
}
func (s *session) basisIndex(b *Basis, current bool) map[string]*Object {
	idx := map[string]*Object{}
	if b == nil {
		return idx
	}
	if b.Project != s.uid || b.At < 1 || b.At > s.at {
		fail("INVALID_REFERENCE", "wrong project or input commit")
	}
	root := s.get(b.Target, b.At)
	p := s.assemble(root, b.At, idx)
	if b.Snapshot != "" && s.fingerprint(root, p, b.At) != b.Snapshot {
		fail("INPUT_CHANGED", "snapshot mismatch", b.Target)
	}
	if current {
		s.checkCurrent(root)
		for _, n := range idx {
			s.checkCurrent(n)
		}
		if root.Kind == "episode" && (s.dirty(root.Parent) || str(s.get(root.Parent, b.At).Fields, "title") != str(s.get(root.Parent, s.at).Fields, "title")) {
			fail("INPUT_CHANGED", "script title")
		}
	}
	return idx
}
func (s *session) checkCurrent(o *Object) {
	if s.dirty(o.ID) {
		fail("INPUT_CHANGED", "pending file edit: "+o.ID)
	}
	if n := s.revision(o.ID, s.at, 0); n == nil || o.Version != n.After {
		fail("INPUT_CHANGED", o.ID, M{"expected": o.Version, "actual": len(s.log.versions[o.ID])})
	}
}

func lookup(idx map[string]*Object, key, kind string) *Object {
	n := idx[key]
	if n == nil || (kind != "" && n.Kind != kind) {
		fail("INVALID_REFERENCE", "invalid "+kind+" reference "+key)
	}
	return n
}
func (o *Object) link(k string, t *Object, at int) {
	link := Link{k, t.ID, t.Version, at}
	for _, v := range o.Refs {
		if v == link {
			return
		}
	}
	o.Refs = append(o.Refs, link)
}
func build(kind string, p M, root, parent string, index map[string]*Object, all *[]*Object) *Object {
	key := str(p, "key")
	oid := id()
	if parent != "" && key == "" {
		key = "k_" + oid
	}
	if root == "" {
		root = oid
	}
	o := &Object{ID: oid, Kind: kind, Key: key, Root: root, Parent: parent, Fields: p}
	if key != "" {
		if index[key] != nil {
			fail("INVALID_FORMAT", "duplicate key "+key)
		}
		index[key] = o
		delete(p, "key")
	}
	*all = append(*all, o)
	if field := shape[kind]; field != "" {
		list := as[[]M](p[field])
		delete(p, field)
		for _, c := range list {
			n := build(child[kind], c, root, oid, index, all)
			o.Children = append(o.Children, n.ID)
		}
	}
	return o
}

func (s *session) create(r M) M {
	p := as[M](r["product"])
	if v, ok := r["shortKeys"]; ok {
		ensure((v == true || v == false) && str(r, "novelText") != "", "shortKeys requires plain novel text")
	}
	if t := str(r, "novelText"); t != "" {
		ensure(p == nil, "supply product or novelText")
		ps := []M{}
		for _, ln := range strings.Split(strings.TrimPrefix(t, "\ufeff"), "\n") {
			if strings.TrimSpace(ln) != "" {
				ps = append(ps, M{"text": strings.TrimSuffix(ln, "\r")})
			}
		}
		chapter := M{"paragraphs": ps}
		if r["shortKeys"] == true {
			chapter["key"] = "c1"
			for j, para := range ps {
				para["key"] = "p" + strconv.Itoa(j+1)
			}
		}
		p = M{"format": "novel/1", "title": need(r, "title"), "chapters": []M{chapter}}
	}
	format := str(p, "format")
	kind := strings.SplitN(format, "/", 2)[0]
	if format != productFormat(kind) || (kind != "novel" && kind != "screenplay" && kind != "storyboard") {
		failAt("INVALID_FORMAT", "/product/format", "expected novel/1, screenplay/1 or storyboard/2")
	}
	validateAt(kind, p, "/product")
	if kind == "storyboard" {
		flattenBoard(p)
	}
	basis := s.inputBasis(r["basis"], false)
	policy := str(r, "inputPolicy")
	ensure(policy == "" || policy == "pinned" || policy == "current", "inputPolicy")
	ensure(len(as[[]M](r["links"])) == 0 || kind == "screenplay", "links are for novel to screenplay mapping")
	if r["sourceBasis"] != nil {
		original := s.inputBasis(r["sourceBasis"], false)
		if original == nil || original.Snapshot == "" || basis == nil || *original != *basis {
			fail("INPUT_CHANGED", "use the original checkout paired with this product")
		}
	}
	var prior map[string]*Object
	if r["sourceKeys"] != nil {
		ensure(kind == "screenplay" && r["sourceBasis"] != nil, "sourceKeys require a screenplay and its sourceBasis")
		s.inputBasis(r["sourceBasis"], true)
		prior, _ = s.sourceIndex(s.inputBasis(r["basis"], true), as[[]string](r["sourceKeys"]), policy != "pinned")
	} else {
		prior = s.basisIndex(basis, policy != "pinned")
	}
	if kind == "storyboard" && (basis == nil || s.get(basis.Target, basis.At).Kind != "episode") {
		fail("INVALID_REFERENCE", "storyboard requires a single episode basis")
	}
	if kind == "screenplay" && basis != nil && s.get(basis.Target, basis.At).Kind != "novel" {
		fail("INVALID_REFERENCE", "script basis must be a novel")
	}
	var all []*Object
	idx := map[string]*Object{}
	root := build(kind, p, "", "", idx, &all)
	if basis != nil {
		root.Basis = basis
		root.link("basis", s.get(basis.Target, basis.At), basis.At)
		if kind == "storyboard" {
			root.sceneLinks(prior, basis.At)
		}
	}
	for _, l := range as[[]M](r["links"]) {
		if basis == nil {
			fail("INVALID_REFERENCE", "links need an input basis")
		}
		lookup(idx, need(l, "owner"), "").link(need(l, "kind"), lookup(prior, need(l, "target"), ""), basis.At)
	}
	// noteRefs cite workspace Markdown notes (persona/world/style docs)
	// from the new product, pinned by version and optional hash. Owner is
	// a product key, or empty for the root.
	for _, l := range as[[]M](r["noteRefs"]) {
		owner := root
		if k := str(l, "owner"); k != "" {
			owner = lookup(idx, k, "")
		}
		ensure(owner.Kind != "shot", "shot links are bound to their input")
		target := need(l, "target")
		ensure(isWorkspaceNote(target), "noteRefs target workspace/*.md")
		if str(l, "kind") == "basis" {
			fail("INVALID_REFERENCE", "basis is reserved for product inputs")
		}
		t := s.find(target, s.at, integer(l, "version"))
		if t == nil || t.Kind != "note" {
			fail("INVALID_REFERENCE", "missing note "+target)
		}
		if l["version"] == nil && s.dirty(target) {
			fail("INPUT_CHANGED", "pending file edit: "+target)
		}
		if h := str(l, "hash"); h != "" && h != t.Hash() {
			fail("INPUT_CHANGED", "referenced material has changed", target)
		}
		owner.link(need(l, "kind"), t, t.Commit)
	}
	keys := M{}
	var shotPaths []string
	if kind == "storyboard" {
		for i, scene := range as[[]M](root.Fields["scenes"]) {
			for j := range integer(scene, "count") {
				shotPaths = append(shotPaths, fmt.Sprintf("/product/scenes/%d/shots/%d", i, j))
			}
		}
	}
	for i, o := range all {
		if o.Kind == "shot" {
			o.shotLinks(prior, basis.At, shotPaths[i-1])
		}
		s.save(o, "create")
		if o.Key != "" {
			keys[o.Key] = o.ID
		}
	}
	if str(r, "op") == "import" || kind == "novel" {
		original := str(r, "novelText")
		if r["originalText"] != nil {
			ensure(kind == "novel" && original == "", "originalText needs a structured novel")
			original = need(r, "originalText")
			var src sourceNovel
			decode(enc(r["product"]), &src)
			ensure(src.matches([]byte(original)), "小说原件与结构化稿段落不符，未导入")
		}
		if original == "" {
			original = enc(r["product"])
		}
		s.event.Originals = map[string]string{root.ID: original}
	}
	out := M{"id": root.ID, "keys": keys, "count": len(all)}
	if kind == "storyboard" {
		out["scenes"] = root.Fields["scenes"]
		out["shots"] = shotReceipt(all[1:])
	}
	if r["records"] != nil {
		out["records"] = s.attachRecords(r, root, prior, idx)
	}
	return out
}
