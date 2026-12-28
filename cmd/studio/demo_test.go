package main

import (
	"story.studio/headless/internal/studio"
	"testing"
)

func submitTest(s *studio.Store, r studio.M) studio.M {
	key := s.Run(studio.M{"op": "lock", "actor": r["actor"]})["data"].(studio.M)["session"]
	defer s.Run(studio.M{"op": "unlock", "session": key})
	r["session"] = key
	if list, ok := r["edits"].([]studio.M); ok {
		for _, e := range list {
			if e["base"] != 0 {
				e["baseHash"] = s.Run(studio.M{"op": "read", "target": e["target"]})["data"].(studio.M)["hash"]
			}
		}
	}
	return s.Run(r)
}

func TestDirectorHandoff(t *testing.T) {
	type M = studio.M
	path := t.TempDir()
	first := studio.Open(path)
	p := demo(first)
	if p["ok"] != true {
		t.Fatal(p)
	}
	keys := p["data"].(M)
	change := submitTest(first, M{"op": "submit", "actor": "human/director", "requestId": "d1", "mode": "edit", "edits": []M{
		{"target": keys["lastShot"], "base": 1, "set": M{"visual": "角色乙拔钥匙。"}},
		{"target": "comments/director.md", "base": 0, "set": M{"text": "先不解释他为什么拔钥匙。"}},
	}})
	if change["ok"] != true {
		t.Fatal(change)
	}
	first.Close()
	next := studio.Open(path)
	defer next.Close()
	if again := demo(next); again["ok"] != false {
		t.Fatal("overwrote project")
	}
	c := next.Run(M{"op": "changes", "workspace": "both", "after": 3})
	if c["ok"] != true || len(c["data"].(M)["items"].([]M)) != 4 {
		t.Fatal(c)
	}
	proposal := submitTest(next, M{"op": "submit", "mode": "candidate", "actor": "agent/next", "requestId": "c1", "edits": []M{
		{"target": keys["lastAction"], "base": 1, "set": M{"text": "角色乙拔走钥匙。"}},
	}})
	if proposal["ok"] != true {
		t.Fatal(proposal)
	}
	progress := submitTest(next, M{"op": "submit", "mode": "edit", "actor": "agent/next", "requestId": "p1", "edits": []M{
		{"target": "workspace/progress.md", "base": 1, "set": M{"text": "只读到 5。剧本末句有候选，尚未采用。"}},
	}})
	if progress["ok"] != true {
		t.Fatal(progress)
	}
	result := next.Run(M{"op": "read", "target": keys["lastAction"]})
	if result["data"].(M)["object"].(*studio.Object).Version != 1 {
		t.Fatal("candidate modified the script")
	}
	if next.Run(M{"op": "overview"})["commit"] != 7 {
		t.Fatal("unexpected revision")
	}
}
