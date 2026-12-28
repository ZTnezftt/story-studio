package main

import (
	"fmt"
	"story.studio/headless/examples/ferry"
	"story.studio/headless/internal/studio"
)

// demo exercises the public API on a fresh project. It never replaces a work in progress.
func demo(s *studio.Store) (out studio.M) {
	type M = studio.M
	type abort struct{ reply M }
	defer func() {
		if v := recover(); v != nil {
			if a, ok := v.(abort); ok {
				out = a.reply
			} else {
				panic(v)
			}
		}
	}()
	var key string
	run := func(op string, r M) M {
		if key != "" {
			r["session"] = key
		}
		r["op"] = op
		if op == "import" || op == "submit" {
			r["actor"] = "agent/example"
			r["requestId"] = "sample-" + fmt.Sprint(r["part"])
			delete(r, "part")
		}
		result := s.Run(r)
		if result["ok"] != true {
			panic(abort{result})
		}
		return result["data"].(M)
	}
	product := func(b []byte) M {
		v, err := studio.Parse(b)
		if err != nil {
			panic(err)
		}
		return v
	}
	run("init", M{"title": "零号渡口 · 试用"})
	key = run("lock", M{"actor": "agent/example"})["session"].(string)
	defer s.Run(M{"op": "unlock", "session": key})
	n := run("import", M{"product": product(ferry.Novel), "part": "novel"})
	a := run("read", M{"target": n["id"], "as": "novel/1"})
	script := run("submit", M{"product": product(ferry.Screenplay), "basis": a["basis"], "links": []M{{"owner": "b9", "kind": "adapted_from", "target": "p5"}}, "part": "script"})
	keys := script["keys"].(M)
	b := run("read", M{"target": keys["e1"], "as": "screenplay/1"})
	board := run("submit", M{"product": product(ferry.Storyboard), "basis": b["basis"], "part": "shots"})
	shots := board["keys"].(M)
	result := run("export", M{"target": board["id"]})
	run("submit", M{"mode": "edit", "part": "notes", "edits": []M{
		{"target": "workspace/README.md", "base": 0, "set": M{"text": fmt.Sprintf("# 零号渡口\n单集试读。剧本集 %s，分镜 %s。原著写「有人」，剧本标明说话者是父亲。唐禾是否认出他，仍需创作决定。", keys["e1"], board["id"])}, "refs": []M{{"kind": "about", "target": keys["b9"]}}},
		{"target": "workspace/progress.md", "base": 0, "set": M{"text": "# 接手\n已核对两个工作区到提交 3。第一集有可读剧本和 8 镜，未签发。没有在运行的创作 Skill。下次从 after=3、workspace=both 补读，留意导演是否改变最后一镜。"}, "refs": []M{{"kind": "about", "target": shots["m8"]}}},
	}})
	return M{"api": 1, "ok": true, "commit": 4, "data": M{"novel": n["id"], "episode": keys["e1"], "dialogue": keys["b9"], "lastAction": keys["b10"], "board": board["id"], "lastShot": shots["m8"], "durationMs": result["durationMs"]}}
}
