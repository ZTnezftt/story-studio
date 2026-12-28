"""Run the two sample drafts through the real CLI in an empty project.

Requires Python 3.9+ and bin/studio. Pass --export NEW_DIR to keep readable
exports only. No model, external service, or pre-existing project is used.
"""
import argparse
import copy
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
DRAFTS = ROOT / "examples/creative"
TOOL = ROOT / ".agents/skills/story-project/scripts/prepare.py"
ENV = {k: v for k, v in os.environ.items() if k != "STUDIO_SESSION"}


def load(file):
    return json.loads(file.read_text(encoding="utf-8"))


def save(file, value):
    file.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def run(op, **fields):
    result = subprocess.run([ROOT / "bin/studio", project, op, json.dumps(fields)],
                            capture_output=True, env=ENV, timeout=20)
    reply = json.loads(result.stdout)
    assert result.returncode == 0 and reply["ok"], (op, reply.get("error"))
    return reply


def checkout(target, name):
    path = tmp / name
    save(path, run("checkout", target=target))
    return path


def prepare(*args, fails=None):
    result = subprocess.run([sys.executable, "-B", TOOL, *args], env=ENV,
                            capture_output=True, timeout=20)
    if fails:
        assert result.returncode and fails in result.stderr.decode(), result.stderr
    else:
        assert result.returncode == 0, result.stderr
        return json.loads(result.stdout)


def check_drafts(book, episode):
    excerpt = prepare(book, "--excerpt", "--paragraphs", "1,3-4")
    assert [p["key"] for c in excerpt["chapters"] for p in c["paragraphs"]] == ["p1", "p3", "p4"]
    prepare(book, "--excerpt", "--chapters", "2", fails="越界")
    prepare(book, DRAFTS / "script.draft.json", tmp / "bad", "--paragraphs", "1-4", fails="笔记引用")
    draft = load(DRAFTS / "board.draft.json")
    source, dest = tmp / "test.json", tmp / "test-output.json"
    for field, value, reason in [
        ("audio", [{"use":"b2", "span":[8,13]}], "缺漏"),
        ("audio", [{"use":"b2", "span":[6,13]}], "重复"),
        ("audio", [{"use":"b4"}], "不能引用"),
        ("scene", "wrong", "场次不在本集"),
        ("durationMs", 0, "正整数"),
        ("sources", ["missing"], "未知画面依据"),
    ]:
        changed = copy.deepcopy(draft)
        changed["shots"][1][field] = value
        save(source, changed)
        prepare(episode, source, dest, fails=reason)
        assert not dest.exists()
    # Extra sound and titles do not claim coverage of any script lines.
    custom = copy.deepcopy(draft)
    first = custom["shots"][0]
    first["audio"].append({"text": "衣料摩擦声"})
    first["subtitles"] = [{"text": "凌晨三点"}]
    save(source, custom)
    custom_out = tmp / "with-extras.json"
    prepare(episode, source, custom_out)
    shot = load(custom_out)["product"]["shots"][0]
    assert shot["audio"][-1] == {"text":"衣料摩擦声"} and shot["subtitles"] == [{"text":"凌晨三点"}]
    assert "visual" not in shot and all(k in shot and k not in shot.get("extra",{}) for k in ("start","action","end"))
    for cue, why in [({"use":"b2","text":"替换"},"不能混用"),({"text":"独立声音","span":[0,1]},"不能混用"),({"text":"  "},"缺少文本")]:
        first["audio"][-1]=cue
        save(source,custom)
        prepare(episode,source,tmp/"mixed-cue.json",fails=why)
    reversed_cues = copy.deepcopy(draft)
    shots = reversed_cues["shots"]
    shots[2]["audio"], shots[4]["audio"] = shots[4]["audio"], shots[2]["audio"]
    save(source, reversed_cues)
    warnings = prepare(episode, source, tmp / "reordered.json")["warnings"]
    assert any("顺序" in w for w in warnings)
    draft["shots"][2].pop("subtitles")
    save(source, draft)
    prepare(episode, source, dest, fails="b4")
    draft["omit"] = {"b4": "先试无字幕剪辑"}
    draft["shots"][1]["continuity"]["in"]["盒盖"] = "已打开"
    save(source, draft)
    report = prepare(episode, source, dest)
    assembled = load(dest)
    assert len(report["warnings"]) == 1 and report["omitted"] == draft["omit"]
    assert "无字幕剪辑" in assembled["records"][0]["text"]
    assert "无字幕剪辑" not in json.dumps(assembled["product"], ensure_ascii=False)
    prepare(episode, source, dest, fails="准备失败")
    print("选段、跨镜切分、声音与字幕、略过理由、连续性和输出保护通过")


def check_boundaries(novel, episode):
    script = load(DRAFTS / "script.draft.json")
    board = load(DRAFTS / "board.draft.json")
    src, dest = tmp / "mixed.json", tmp / "mixed-result.json"
    writer, director = "novel-to-screenplay", "screenplay-to-storyboard"
    for checkout_file, skill, draft, reason in [
        (novel, writer, dict(script, shots=board["shots"]), "只接受 screenplay/1"),
        (episode, director, dict(board, episodes=script["episodes"]), "只接受 storyboard/1"),
        (episode, director, dict(board, edits=[{"target": "upstream"}]), "只接受 storyboard/1"),
        (novel, writer, board, "只接受 screenplay/1"),
        (episode, director, script, "只接受 storyboard/1"),
        (episode, writer, board, "检出输入不匹配"),
        (novel, director, script, "检出输入不匹配"),
    ]:
        save(src, draft)
        prepare(checkout_file, src, dest, "--skill", skill, fails=reason)
        assert not dest.exists()
    prepare(novel, "--skill", director, "--excerpt", fails="检出输入不匹配")
    save(src, dict(script, shots=board["shots"]))
    prepare(novel, src, dest, fails="只接受 screenplay/1")
    assert not dest.exists()
    print("错用 Skill、混交剧本和分镜、夹带另一稿修改均被拒绝")


def check_local_edits(ep, board, block, shot):
    def patch(target, fields, rid):
        current = run("read", target=target)["data"]
        item = dict(target=target, base=current["object"]["version"],
                    baseHash=current["hash"], set=fields)
        request = dict(requestId=rid, mode="edit", edits=[item])
        run("preview", **request)
        run("submit", **request)

    def export(target):
        return run("export", target=target, format="md")["data"]["content"]

    before_script, before_board = export(ep), export(board)
    patch(shot, {"durationMs": 5100}, "modify-shot")
    assert export(ep) == before_script and export(board) != before_board
    revised_board = export(board)
    patch(block, {"text": "我想听听他当时说了什么。"}, "modify-line")
    assert export(ep) != before_script and export(board) == revised_board
    print("单改镜长不碰剧本，另改台词保留原分镜依据")


def exercise(out, handoff):
    run("brief")
    book = run("import", product=load(ROOT / "examples/ferry/novel.json"), requestId="novel")["data"]
    novel = checkout(book["id"], "book.json")
    script = tmp / "script.json"
    report = prepare(novel, DRAFTS / "script.draft.json", script, "--chapters", "1",
                     "--skill", "novel-to-screenplay")
    assert load(script)["product"]["format"] == "screenplay/1"
    assert report["linkedParagraphs"] == 5 and report["unlinkedBlocks"] == ["b11"]
    args = dict(mode="create", basisFile=str(novel), productFile=str(script), requestId="script")
    run("preview", **args)
    receipt = run("submit", **args)
    assert receipt == run("submit", **args)
    story = receipt["data"]
    ep, note = story["keys"]["e1"], story["records"][0]["id"]
    assert (project / note).is_file()
    assert note not in str(run("refs", target=ep))
    assert note in str(run("refs", target=ep, workspace="both"))
    assert book["keys"]["p5"] in str(run("refs", target=story["keys"]["b10"]))
    assert run("read", target=note)["data"]["object"]["commit"] == receipt["commit"]
    print("5 段原文 → 1 集，取材关系、同批笔记和重复请求通过")

    assert not run("catalog", kind="storyboard")["data"]["items"]
    if handoff:
        run("unlock")
        ENV["STUDIO_SESSION"] = run("lock", actor="agent/director")["data"]["session"]
    ep = run("catalog", kind="episode")["data"]["items"][0]["id"]
    users = run("refs", target=ep, workspace="both")["data"]["users"]
    note = next(u["id"] for u in users if u["id"].startswith("workspace/"))
    episode = checkout(ep, "episode.json")
    if handoff:
        check_boundaries(novel, episode)
        check_drafts(novel, episode)
    prior = run("read", target=note)["data"]
    draft = load(DRAFTS / "board.draft.json")
    draft["records"][0]["uses"] = [dict(target=note, version=prior["object"]["version"], hash=prior["hash"])]
    draft["shots"][0]["audio"].append({"text":"门外脚步声"})
    draft["shots"][0]["subtitles"]=[{"text":"凌晨三点"}]
    save(tmp / "draft.json", draft)
    board = tmp / "board.json"
    stats = prepare(episode, tmp / "draft.json", board, "--skill", "screenplay-to-storyboard")
    assert load(board)["product"]["format"] == "storyboard/1"
    assert load(board)["sourceBasis"] == load(episode)["data"]["basis"]
    assert stats["shots"] == 8 and stats["coveredBlocks"] == 12 and not stats["warnings"]
    assert stats["durationMs"] == 26000 and stats["timeline"][-1]["endMs"] == 26000
    args = dict(mode="candidate", productFile=str(board), basisFile=str(episode), requestId="board")
    run("preview", **args)
    candidate = run("submit", **args)["data"]["candidate"]
    board_note = draft["records"][0]["path"]
    assert not (project / board_note).exists()
    assert board_note not in str(run("proposal", target=candidate))
    assert board_note in str(run("proposal", target=candidate, workspace="both"))
    adopted = run("adopt", candidate=candidate, confirm=True, requestId="adopt")["data"]
    assert (project / board_note).is_file()
    assert board_note in str(run("refs", target=note, workspace="both"))
    assert board_note in str(run("refs", target=adopted["keys"]["m8"], workspace="both"))
    assert len(run("refs", target=story["keys"]["b2"])["data"]["users"]) == 2
    assert board_note in str(run("changes", after=0, workspace="both", limit=200))
    for name, fields in [("changes",dict(after=0,limit=200)), ("catalog",{}),
                         ("history",dict(target=ep,scope="tree"))]:
        assert "workspace/" not in str(run(name, **fields))
    for name, target in [("screenplay",ep), ("storyboard",adopted["id"])]:
        content = run("export", target=target, format="md")["data"]["content"]
        assert "workspace/" not in content and "知情边界" not in content and "接下一镜" not in content
        assert "明早就拆渡口，" in content and "你还找他吗？" in content
        if out:
            (out / (name + ".md")).write_text(content, encoding="utf-8")
    assert "门外脚步声" in content and "凌晨三点" in content
    shot = run("read", target=adopted["keys"]["m1"])["data"]["object"]["fields"]
    assert "visual" not in shot and shot["action"] == draft["shots"][0]["action"]
    assert not run("brief")["data"]["pendingFiles"]
    print("换人接手" if handoff else "同一人分两步", "· 候选采用、来源、笔记和导出通过")
    if not handoff:
        check_local_edits(ep, adopted["id"], story["keys"]["b7"], adopted["keys"]["m8"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--export", type=Path)
    dest = parser.parse_args().export
    if dest:
        dest.mkdir()
    for handoff in (True, False):
        with tempfile.TemporaryDirectory(prefix="studio-creative-") as root:
            tmp = Path(root)
            project = tmp / "project"
            run("init", title="零号渡口")
            ENV["STUDIO_SESSION"] = run("lock", actor="agent/writer")["data"]["session"]
            try:
                exercise(dest if handoff else None, handoff)
            finally:
                run("unlock")
                ENV.pop("STUDIO_SESSION")
