package studio

import (
	"encoding/base64"
	"encoding/hex"
	"maps"
	"slices"
	"strconv"
	"strings"

	"story.studio/headless/third_party/docdb"
)

// SavePublic is the write boundary of the local HTTP editor. The caller
// cannot substitute an actor, submit private inputs or invoke another op.
func (st *Store) SavePublic(r M, token string) M {
	if r["op"] != "save" {
		return errorReply(Failure{Code: "INVALID_REQUEST", Message: "expected a public save request"})
	}
	for _, k := range []string{"workspace", "actor", "session", "requires"} {
		if _, ok := r[k]; ok {
			return errorReply(Failure{Code: "INVALID_REQUEST", Message: "unexpected public save argument: " + k})
		}
	}
	r = maps.Clone(r)
	r["actor"], r["session"] = "human/ui", token
	out := st.run(r, true)
	// The local conflict report can name a stale private note.
	if f, ok := out["error"].(Failure); ok && f.Code == "INPUT_CHANGED" {
		return errorReply(Failure{Code: f.Code, Message: "an input changed, review the latest saved sources"})
	}
	return out
}

func checkPublicSave(r M) {
	ops := as[[]M](r["ops"])
	ensure(len(ops) > 0, "expected public edits")
	for _, op := range ops {
		id := need(op, "id")
		kind, _ := typedID(id)
		asset := kind == "asset"
		ensure(asset || objectID(id), "expected a public asset or object id")
		ensure(op["op"] == "update" || asset && op["op"] == "create", "expected update or asset creation")
		for _, ref := range as[[]M](op["refs"]) {
			ensure(PublicID(need(ref, "target")), "expected a public reference")
		}
	}
}

func matchToken(o *Object) string {
	// Encode all 32 bytes, without truncating the object hash.
	digest, err := hex.DecodeString(o.Hash())
	must(err)
	return strconv.Itoa(o.Version) + "." + base64.RawURLEncoding.EncodeToString(digest)
}

// Preserve the original object revision on retries. Never replace the
// client's precondition with the latest hash just before applying the edit.
func parseMatch(m M, path string) (int, string) {
	v, h, ok := strings.Cut(str(m, "ifMatch"), ".")
	n, err := strconv.Atoi(v)
	digest, e := base64.RawURLEncoding.Strict().DecodeString(h)
	if !ok || err != nil || n < 1 || strconv.Itoa(n) != v || e != nil || len(digest) != 32 || base64.RawURLEncoding.EncodeToString(digest) != h {
		fail("BASE_REQUIRED", "use the ifMatch returned by get on the latest saved object", M{"path": path + "/ifMatch"})
	}
	return n, hex.EncodeToString(digest)
}

func keyPath(path, key string) string {
	return path + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key)
}

func saveKeys(d M, path, keys string) {
	names := strings.Fields(keys)
	for _, k := range slices.Sorted(maps.Keys(d)) {
		p := keyPath(path, k)
		if !slices.Contains(names, k) {
			panic(&docdb.RequestError{Code: "UNKNOWN_ARGUMENT", Path: p, Message: "unknown save argument", Suggestions: names})
		}
		if d[k] == nil {
			panic(&docdb.RequestError{Code: "INVALID_ARGUMENT", Path: p, Message: "null argument"})
		}
	}
}

const shotOrderHint = "镜头顺序由分镜根保存。用本地 save 更新分镜根 id 和 ifMatch，传 swap:[\"m2\",\"m3\"] 互换两个短名，或在分镜根传全部镜头 ID 的 order。"

// Check patch names before a null can erase an unknown field and make
// an invalid edit look like a successful no-op.
func checkPatch(kind string, fields M, path string) {
	schema := logicalSchemas()[collections[kind]]
	props, _ := schema["properties"].(M)
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		switch {
		case kind == "shot" && (k == "order" || k == "swap"):
			panic(&docdb.RequestError{Code: "UNKNOWN_FIELD", Path: keyPath(path, k), Message: shotOrderHint})
		case kind == "type" || kind == "asset":
			if k == "data" {
				continue
			}
		case kind == "shot" && k == "duration", kind == "storyboard" && k == "insert":
			continue
		case kind == "scene" && k == "blocks":
			continue
		case props[k] != nil && !reservedField(k) && k != "format":
			continue
		}
		panic(&docdb.RequestError{Code: "UNKNOWN_FIELD", Path: keyPath(path, k), Message: "unknown or read-only field for " + kind})
	}
}

// save uses Studio's edit planner and publisher. The serialized request, not
// a re-read or normalized copy, is the idempotency key's content.
func (s *session) saveBatch(r M, dry, public bool) M {
	edits := as[[]M](r["ops"])
	ensure(len(edits) > 0, "save requires a nonempty ops array")
	for i, item := range edits {
		path := "/ops/" + strconv.Itoa(i)
		target := need(item, "id")
		edit := M{"target": target}
		kind, _ := typedID(target)
		if kind == "" && notePath(target) {
			kind = "note"
		}
		switch need(item, "op") {
		case "create":
			saveKeys(item, path, "op id set refs")
			ensure(kind != "", "use submit to create a complete work")
			if s.actual[target] != "" && s.revision(target, s.at, 0) == nil {
				fail("FILE_CONFLICT", "pending file at new target", target)
			}
			ensure(item["set"] != nil, "create requires set")
			edit["base"] = 0
		case "update":
			if public {
				saveKeys(item, path, "op id ifMatch set refs order")
			} else {
				saveKeys(item, path, "op id ifMatch set refs order swap")
			}
			edit["base"], edit["baseHash"] = parseMatch(item, path)
			rev := s.revision(target, s.at, 0)
			if rev == nil {
				failAt("NOT_FOUND", path+"/id", target)
			}
			if s.dirty(target) {
				fail("FILE_CONFLICT", "pending edit at target", target)
			}
			kind = rev.Kind
			ensure(kind != "file" && kind != "type", "target is not editable")
		default:
			fail("INVALID_REQUEST", "save accepts create or update", M{"path": path + "/op"})
		}
		if set, ok := item["set"]; ok {
			data := as[M](set)
			ensure(len(data) > 0, "empty set")
			checkPatch(kind, data, path+"/set")
			edit["set"] = data
		}
		if swap, ok := item["swap"]; ok {
			ensure(kind != "shot", shotOrderHint)
			ensure(kind == "storyboard" && item["order"] == nil, "swap requires a storyboard update without order")
			keys := as[[]string](swap)
			ensure(len(keys) == 2 && keys[0] != "" && keys[1] != "" && keys[0] != keys[1], "swap requires two distinct shot keys from the same board")
			order := s.get(target, s.at).Children
			left, right := -1, -1
			for i, id := range order {
				switch s.get(id, s.at).Key {
				case keys[0]:
					left = i
				case keys[1]:
					right = i
				}
			}
			ensure(left >= 0 && right >= 0, "unknown shot key in swap. Check shot-context with this board ID and outline=true")
			order[left], order[right] = order[right], order[left]
			edit["order"] = order
		}
		if order, ok := item["order"]; ok {
			ensure(kind != "shot", shotOrderHint)
			edit["order"] = as[[]string](order)
		}
		if refs, ok := item["refs"]; ok {
			if public && item["op"] == "update" {
				// A replacement list must never delete a reference that
				// was invisible to the editor or reveal it in the preview.
				for _, l := range s.get(target, s.at).Refs {
					ensure(PublicID(l.Target), "use the local CLI to edit references with private inputs")
				}
			}
			links := as[[]M](refs)
			for j, link := range links {
				saveKeys(link, path+"/refs/"+strconv.Itoa(j), "kind target version hash")
				need(link, "kind")
				need(link, "target")
				if link["version"] != nil {
					ensure(integer(link, "version") > 0, "expected positive reference version")
				}
				if link["hash"] != nil {
					ensure(validDigest(str(link, "hash")), "invalid reference hash")
				}
			}
			edit["refs"] = links
		}
		edits[i] = edit
	}
	req := M{"op": "submit", "mode": "edit", "edits": edits, "saveBatch": true}
	if v, ok := r["requires"]; ok {
		inputs := as[[]M](v)
		for j, input := range inputs {
			path := "/requires/" + strconv.Itoa(j)
			saveKeys(input, path, "id ifMatch")
			version, hash := parseMatch(input, path)
			inputs[j] = M{"target": need(input, "id"), "version": version, "hash": hash}
		}
		req["requires"] = inputs
	}
	if dry {
		req["op"] = "preview"
	}
	data := s.write("submit", req)
	if !dry {
		for _, row := range data["written"].([]M) {
			if obj := s.staged[str(row, "id")]; obj.Kind != "type" {
				row["ifMatch"] = matchToken(obj)
			}
		}
	}
	return data
}
