package skill

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"story.studio/headless/internal/outfile"
	"story.studio/headless/internal/studio"
	"story.studio/headless/third_party/docdb"
)

// Normalize typed Store replies only at the interchange boundary. In
// particular, input numbers must not be rounded into float64.
func wire(m M) M {
	b, err := json.Marshal(m)
	check(err == nil, "项目回执编码失败")
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var out M
	check(d.Decode(&out) == nil, "项目回执格式无效")
	return out
}

type requestFunc func(string, M) (M, error)

func verified(run requestFunc, receipt M, kind string) (M, error) {
	data := object(receipt, "data")
	basis, root := object(data, "basis"), object(data, "object")
	check(receipt["ok"] == true && root["kind"] == kind && nonempty(str(basis, "editHead")) && basis["at"] != nil, "请提供完整的 "+kind+" 检出回执")
	reply, err := run("checkout", M{"target": basis["target"], "at": basis["at"]})
	if err != nil {
		return nil, err
	}
	original := wire(reply["data"].(M))
	for _, k := range []string{"basis", "object", "product", "hash"} {
		check(reflect.DeepEqual(original[k], data[k]), kind+" 检出内容与原件不一致")
	}
	return data, nil
}

func boardShots(product M) []M {
	var shots []M
	for _, scene := range rows(product, "scenes") {
		shots = append(shots, rows(scene, "shots")...)
	}
	return shots
}

func patchShot(before, after M) M {
	patch := M{}
	for k, v := range before {
		if next, ok := after[k]; !ok || !reflect.DeepEqual(next, v) {
			patch[k] = next
		}
	}
	for k, v := range after {
		if !has(before, k) {
			patch[k] = v
		}
	}
	if has(patch, "audio") && has(after, "links") {
		patch["links"] = after["links"]
	}
	return patch
}

func rebindRequest(run requestFunc, ep, board M, shots []M, id string, insert M) (M, error) {
	script, err := verified(run, ep, "episode")
	if err != nil {
		return nil, err
	}
	old, err := verified(run, board, "storyboard")
	if err != nil {
		return nil, err
	}
	root, basis := object(old, "object"), object(old, "basis")
	check(object(root, "basis")["target"] == object(script, "object")["id"], "分镜不属于该集")
	previous := boardShots(object(old, "product"))
	ids := stringsOf(root, "children")
	index := map[string]int{}
	for i, s := range previous {
		index[required(s, "key")] = i
	}
	check(len(index) == len(previous) && len(ids) == len(previous), "原分镜顺序与检出不符")
	const preserve = "请保留全部原镜头的 key 各一次，插镜请另传 --insert，不能靠省略删除"
	check(len(shots) == len(previous), preserve)
	req := M{"mode": "rebind", "requestId": id, "target": root["id"], "boardBasis": basis, "basis": script["basis"]}
	order := make([]string, len(shots))
	var keys []string
	patches := map[string]M{}
	for n, shot := range shots {
		key := required(shot, "key")
		i, ok := index[key]
		check(ok, preserve)
		delete(index, key)
		order[n] = ids[i]
		if patch := patchShot(previous[i], shot); len(patch) > 0 {
			keys = append(keys, key)
			patches[key] = patch
		}
	}
	if !slices.Equal(order, ids) {
		req["order"] = order
	}
	if insert != nil {
		check(len(rows(insert, "shots")) > 0, "--insert 需要场次和新镜头")
		req["insert"] = insert
	}
	var edits []M
	for page := range slices.Chunk(keys, 1000) {
		reply, err := run("locate", M{"basis": basis, "keys": page})
		if err != nil {
			return nil, err
		}
		located := reply["data"].(M)
		items := rows(located, "items")
		const mismatch = "镜头定位与检出不符，请重新核对"
		check(located["target"] == root["id"] && fmt.Sprint(located["at"]) == fmt.Sprint(basis["at"]) && len(items) == len(page), mismatch)
		for i, row := range items {
			check(row["key"] == page[i] && row["root"] == root["id"], mismatch)
			edits = append(edits, M{"target": row["target"], "base": row["base"], "baseHash": row["baseHash"], "set": patches[page[i]]})
		}
	}
	if len(edits) > 0 {
		req["edits"] = edits
	}
	return req, nil
}

func insertedShots(board, insert, preview M, shots []M) []M {
	if insert == nil {
		return shots
	}
	plan := object(preview, "plan")
	if has(plan, "proposed") {
		plan = object(plan, "proposed")
	}
	added, items := rows(plan, "inserted"), rows(insert, "shots")
	original := map[string]M{}
	for _, s := range boardShots(object(object(board, "data"), "product")) {
		original[str(s, "key")] = s
	}
	check(len(added) == len(items), "请核对新增镜头的预览")
	for i, row := range added {
		item := items[i]
		if has(item, "copy") {
			item = original[required(object(item, "copy"), "key")]
		}
		n, ok := row["number"].(int)
		check(item != nil && ok && n >= 1 && n <= len(shots)+1, "请核对新增镜头的预览位置")
		shot := maps.Clone(item)
		shot["key"] = row["key"]
		shots = slices.Insert(shots, n-1, shot)
	}
	return shots
}

func rebind(args []string) (any, error) {
	if len(args) < 5 {
		return nil, flag.ErrHelp
	}
	project, epPath, boardPath, shotPath, dest := args[0], args[1], args[2], args[3], args[4]
	args = args[5:]
	var o timing
	var id, reason, addition string
	candidate := false
	for len(args) > 0 {
		key := args[0]
		args = args[1:]
		switch key {
		case "--candidate":
			candidate = true
		case "--request-id":
			id = take(&args, key)
		case "--reason":
			reason = strings.TrimSpace(take(&args, key))
		case "--insert":
			addition = take(&args, key)
		default:
			check(o.option(key, &args), "未知选项 "+key)
		}
	}
	check(id != "", "请提供 --request-id")
	if err := outfile.CheckPath(project, dest, false); err != nil {
		return nil, err
	}
	ep, err := readJSON(epPath)
	if err != nil {
		return nil, err
	}
	board, err := readJSON(boardPath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(shotPath)
	if err != nil {
		return nil, err
	}
	var shots []M
	if err = docdb.Decode(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &shots); err != nil {
		return nil, err
	}
	check(shots != nil, "请提交包含原镜头短名的完整数组")
	var insert M
	if addition != "" {
		insert, err = readJSON(addition)
		if err != nil {
			return nil, err
		}
	}
	st := studio.Open(project)
	defer st.Close()
	run := func(op string, r M) (M, error) { return call(st, op, r) }
	req, err := rebindRequest(run, ep, board, shots, id, insert)
	if err != nil {
		return nil, err
	}
	if candidate {
		req["asCandidate"] = true
	}
	if reason != "" {
		req["reason"] = reason
	}
	reply, err := run("preview", req)
	if err != nil {
		return nil, err
	}
	preview := reply["data"].(M)
	if o.target > 0 || o.short || len(o.shots) > 0 {
		revised := insertedShots(board, insert, preview, shots)
		eps := rows(object(object(ep, "data"), "product"), "episodes")
		check(len(eps) == 1, "请检出单集剧本")
		preview["timing"] = o.boardStats(str(eps[0], "key"), revised, nil)
	}
	return preview, writeJSON(dest, req)
}
