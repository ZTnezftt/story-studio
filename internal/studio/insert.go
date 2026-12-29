package studio

import (
	"encoding/json"
	"strings"
)

// Accept a scene's updated block list only if the existing keys, contents and
// relative order are intact. A partial checkout must never imply deletion.
func (s *session) insertBlocks(scene *Object, input any) {
	var items []M
	ensure(json.Unmarshal([]byte(enc(input)), &items) == nil && items != nil,
		"set.blocks requires a full array of block objects with key, kind and text. Start from the scene checkout")
	ensure(len(items) > len(scene.Children), "set.blocks requires the existing sequence plus new blocks")
	previous := scene.Children
	order := make([]string, 0, len(items))
	n := 0
	for _, p := range items {
		key := str(p, "key")
		ensure(strings.TrimSpace(key) != "", "set.blocks requires a non-empty key on each block")
		if n < len(previous) {
			o := s.get(previous[n], s.at)
			if key == o.Key {
				if enc(s.assemble(o, s.at, nil)) != enc(p) {
					fail("VERSION_CONFLICT", "existing block changed: "+key)
				}
				order = append(order, o.ID)
				n++
				continue
			}
		}
		for _, id := range s.log.order {
			if s.log.versions[id][0].Root == scene.Root {
				ensure(s.get(id, s.at).Key != key, "duplicate or moved key: "+key)
			}
		}
		for _, obj := range s.staged {
			ensure(obj.Root != scene.Root || obj.Key != key, "duplicate or moved key: "+key)
		}
		validate("block", p)
		var created []*Object
		o := build("block", p, scene.Root, scene.ID, map[string]*Object{}, &created)
		o.Protected = strings.HasPrefix(s.actor, "human/")
		s.save(o, "create")
		order = append(order, o.ID)
	}
	ensure(n == len(previous), "missing existing block")
	scene.Children = order
}
