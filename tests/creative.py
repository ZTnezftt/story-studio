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
ENV = {k: v for k, v in os.environ.items() if k not in ("STUDIO_SESSION", "STUDIO_FORMAT")}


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
        if fails=="PREPARE_IO":
            error = json.loads(result.stderr)["error"]
            assert error["existingMtimeNs"] == args[-1].stat().st_mtime_ns
            assert error["path"] == str(args[-1]) and "勿提交旧稿" in error["message"]
            assert not result.stdout
        if fails=="INVALID_REQUEST":
            assert json.loads(result.stderr)["error"]["path"]=="/scenes/0/shots/1/audio/0/use"
    else:
        assert result.returncode == 0, result.stderr
        return json.loads(result.stdout)


def check_metrics(book, episode):
    script = load(DRAFTS / "script.draft.json")
    blocks = [b for s in script["episodes"][0]["scenes"] for b in s["blocks"]]
    for b in blocks:
        b["from"] = []
    blocks[0]["from"] = ["p1", "p2", "p1"]
    source = tmp / "metrics.json"
    save(source, script)
    opts = ["--target-ms", "20000"]
    metrics = prepare(book, source, tmp / "sparse.json", *opts)
    assert (metrics["blocks"], metrics["linkedBlocks"], metrics["sourceLinks"]) == (12, 1, 2)
    assert len(metrics["unlinkedBlocks"]) == 11
    row, = metrics["episodeStats"]
    assert (row["dialogueChars"], row["narrationChars"], row["spokenChars"]) == (21, 4, 25)
    assert row["targetMs"] == 20000 and not row["warnings"] and "durationMs" not in row and "readMs" not in row
    for key, bad in [("--target-ms", "0"), ("--chars-per-second", "4"),
                     ("--chars-per-second", "nan"), ("--chars-per-second", "inf")]:
        prepare(book, source, tmp / "invalid-time.json", key, bad, fails=key)
        assert not (tmp / "invalid-time.json").exists()
    prepare(book, "--excerpt", *opts, fails="选区模式")
    invalid = tmp / "invalid-trial.json"
    prepare(book, source, invalid, "--shot-trial-ms", "m1", "3000", fails="--shot-trial-ms")
    assert not invalid.exists()
    draft = load(DRAFTS / "board.draft.json")
    save(source, draft)
    metrics = prepare(episode, source, tmp / "timed.json", *opts)
    assert metrics["durationMs"] == 26000 and metrics["differenceMs"] == 6000
    assert metrics["spokenChars"] == 25 and "readMs" not in metrics
    assert [r["spokenChars"] for r in metrics["timeline"][:2]] == [6, 5]
    assert "overrunShots" not in metrics and metrics["targetMs"]==20000
    trial = tmp / "trial-board.json"
    opt = "--shot-trial-ms"
    measured = prepare(episode, source, trial, *opts, opt, "m1", "3000", opt, "m2", "2000")
    first, second = measured["timeline"][:2]
    assert first["shotTrialDifferenceMs"] == 300 and second["shotTrialMs"] == 2000
    assert trial.read_bytes() == (tmp / "timed.json").read_bytes()
    for args in [("m1", "1", opt, "m1", "2"), ("unknown", "1"), ("m1", "-1"),
                 ("m1", "0"), ("m1", "1.5"), ("m1", "9007199254740992")]:
        prepare(episode, source, invalid, opt, *args, fails=opt)
        assert not invalid.exists()
    fast = load(episode)
    fast["data"]["product"]["episodes"][0]["scenes"][0]["blocks"][4]["text"] = "长台词。" * 25
    save(tmp / "fast.json", fast)
    metrics = prepare(tmp / "fast.json", source, tmp / "fast-board.json")
    assert metrics["spokenChars"]==25
    draft["shots"][2]["audio"][0]["text"]="长台词。" * 25
    save(source,draft)
    metrics=prepare(episode, source, tmp/"fast-shot.json")
    assert not metrics["warnings"] and metrics["timeline"][2]["spokenChars"] == 75
    draft["shots"][0]["duration"] = 99999.999
    save(source, draft)
    metrics = prepare(episode, source, tmp / "long-take.json")
    assert not metrics["longShots"] and not metrics["warnings"]
    print("关联块与多条引用分开统计，跨镜正文、长镜和目标时长复核通过")


def review(ep, *args, fails=None):
    result = subprocess.run([sys.executable, "-B", TOOL.with_name("episode.py"), project,
                             "read", "--target", ep, *args], env=ENV, capture_output=True, timeout=20)
    if fails:
        assert result.returncode and fails in result.stderr.decode(), result.stderr
    else:
        assert result.returncode == 0, result.stderr
        return result.stdout.decode()


def check_drafts(book, episode):
    excerpt = prepare(book, "--excerpt", "--paragraphs", "1,3-4")
    assert [p["key"] for c in excerpt["chapters"] for p in c["paragraphs"]] == ["p1", "p3", "p4"]
    prepare(book, "--excerpt", "--chapters", "2", fails="越界")
    prepare(book, DRAFTS / "script.draft.json", tmp / "bad", "--paragraphs", "1-4", fails="笔记引用")
    draft = load(DRAFTS / "board.draft.json")
    source, dest = tmp / "test.json", tmp / "test-output.json"
    old = tmp / "prior-board.json"
    old.write_bytes(b"prior")
    prepare(episode, DRAFTS / "board.draft.json", old, fails="PREPARE_IO")
    assert old.read_bytes() == b"prior"
    prepare(episode, DRAFTS / "board.draft.json", tmp / "retry-board.json")
    for field, value, reason in [
        ("audio", [{"use":"missing"}], "INVALID_REQUEST"),
        ("audio", [{"text":"你好","span":[1,2]}], "不支持 span"),
        ("audio", [{"speaker":"甲"}], "text"),
        ("audio", [{"text":"甲","speaker":False}], "speaker"),
        ("scene", "wrong", "不支持 scene"),
        ("duration", 0, "正数"),
        ("duration", True, "正数"),
        ("duration", 1.0001, "整数毫秒"),
        ("start", "  ", "start"),
        ("move", "", "move"),
        ("sources", ["missing"], "不支持 sources"),
        ("links", [dict(kind="source",target="missing")], "关联目标"),
        ("links", [dict(kind="added"), dict(kind="audio",cue=0,target="b2")], "不能与其他关联混用"),
        ("links", [dict(kind="unlinked",cue=0), dict(kind="added",cue=0)], "冲突"),
        ("links", [dict(kind="source",target="b2")]*2, "重复关联"),
    ]:
        changed = copy.deepcopy(draft)
        changed["shots"][1][field] = value
        save(source, changed)
        prepare(episode, source, dest, fails=reason)
        assert not dest.exists()
    custom = copy.deepcopy(draft)
    first = custom["shots"][0]
    first.update(sound="衣料摩擦声", start="表盘上写着凌晨三点。")
    first["audio"].append({"text":"等一等"})
    custom["shots"].append({})
    save(source, custom)
    custom_out = tmp / "with-extras.json"
    report = prepare(episode, source, custom_out)
    shot = load(custom_out)["product"]["scenes"][0]["shots"][0]
    assert shot == first and report["missingDurations"]==1
    assert {i["issue"] for i in report["issues"]}=={"missingPicture","unknownSpeaker"}
    assert report["spokenChars"]==28 and "durationMs" not in report
    draft["shots"][2].pop("audio")
    save(source, draft)
    report=prepare(episode,source,dest)
    assert not load(dest)["product"].get("omit") and report["shots"]==8
    prepare(episode,source,dest,fails="准备失败")
    print("分镜独立文字、缺项提示、字段路径与输出保护通过")


def check_boundaries(novel, episode):
    script = load(DRAFTS / "script.draft.json")
    board = load(DRAFTS / "board.draft.json")
    src, dest = tmp / "mixed.json", tmp / "mixed-result.json"
    writer, director = "screenplay/1", "storyboard/2"
    for checkout_file, expected, draft, reason in [
        (novel, writer, dict(script, shots=board["shots"]), "只接受 screenplay/1"),
        (episode, director, dict(board, episodes=script["episodes"]), "只接受 storyboard/2"),
        (episode, director, dict(board, edits=[{"target": "upstream"}]), "只接受 storyboard/2"),
        (novel, writer, board, "只接受 screenplay/1"),
        (episode, director, script, "只接受 storyboard/2"),
        (episode, writer, board, "检出输入不匹配"),
        (novel, director, script, "检出输入不匹配"),
    ]:
        save(src, draft)
        prepare(checkout_file, src, dest, "--format", expected, fails=reason)
        assert not dest.exists()
    prepare(novel, "--format", director, "--excerpt", fails="检出输入不匹配")
    prepare(novel, "--format", "screenplay/2", "--excerpt", fails="--format")
    save(src, script["episodes"][0])
    prepare(novel, src, dest, "--format", director, "--draft-request", "1", "--request-id", "wrong",
            fails="逐集草稿只接受剧本")
    assert not dest.exists()
    request = tmp / "chapter.json"
    prepare(novel, src, request, "--format", writer, "--draft-request", "1", "--request-id", "draft")
    assert json.loads(load(request)["edits"][0]["set"]["text"])["episode"] == load(src)
    malformed = copy.deepcopy(script)
    malformed["episodes"][0]["scenes"][0]["blocks"][1]["speaker"]="   "
    save(src, malformed)
    prepare(novel, src, dest, "--format", writer, fails="speaker")
    save(src, dict(script, format=director))
    prepare(novel, src, dest, "--format", writer, fails="只接受 screenplay/1")
    # The screenplay root may contain just one episode. It still cannot bind a board.
    root = load(episode)
    root["data"]["object"]["kind"] = "screenplay"
    save(src, root)
    prepare(src, "--format", director, "--excerpt", fails="单集 ID")
    save(src, dict(script, shots=board["shots"]))
    prepare(novel, src, dest, fails="只接受 screenplay/1")
    assert not dest.exists()
    print("委托格式与输入不符、混交剧本和分镜、夹带另一稿修改均被拒绝")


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
    result = review(ep)
    assert "旧依据" in result and "分镜 27000 毫秒" in result and "发声 25 字" in result
    pinned, target, path = checkout(board, "rebind-board.json"), checkout(ep, "rebind-ep.json"), tmp / "rebind.json"
    shots = tmp / "shots.json"
    save(shots, load(pinned)["data"]["product"]["scenes"][0]["shots"])
    preview = subprocess.run([sys.executable, "-B", TOOL.with_name("rebind.py"), project, target, pinned,
                              shots, path, "--request-id", "timed-rebind", "--target-ms", "30000"],
                             env=ENV, capture_output=True, timeout=20)
    assert preview.returncode == 0, preview.stderr
    timing = json.loads(preview.stdout)["timing"]
    assert timing["differenceMs"] == -3000 and timing["spokenChars"] == 25 and "timing" not in load(path)
    candidate = tmp/"candidate-rebind.json"
    result = subprocess.run([sys.executable, "-B", TOOL.with_name("rebind.py"), project, target, pinned,
                             shots, candidate, "--request-id", "rebind-option", "--candidate",
                             "--reason", "核对对白变化", "--short-drama"], env=ENV, capture_output=True, timeout=20)
    assert result.returncode == 0, result.stderr
    assert load(candidate)["asCandidate"] and load(candidate)["reason"] == "核对对白变化"
    timing = json.loads(result.stdout)["timing"]
    assert "matchingPictureText" in timing and not {"targetMs", "readMs"} & timing.keys()
    rejected = tmp/"rate-rebind.json"
    result = subprocess.run([sys.executable, "-B", TOOL.with_name("rebind.py"), project, target, pinned,
                             shots, rejected, "--request-id", "rate", "--chars-per-second", "4"],
                            env=ENV, capture_output=True, timeout=20)
    assert result.returncode and b"--chars-per-second" in result.stderr and not rejected.exists()
    second = run("submit", mode="create", product=load(pinned)["data"]["product"],
                 basisFile=str(target), requestId="alternative")["data"]
    assert "--board" in review(ep) and "分镜 27000 毫秒" not in review(ep)
    assert "旧依据" not in review(ep, "--board", second["id"])
    print("单改镜长不碰剧本，另改台词保留原分镜依据")


def check_resume():
    """Resume a two-episode draft using only saved project data."""
    def read(path):
        return run("read", target=path)["data"]["object"]["fields"]["text"]

    def store(path, text, **extra):
        edit = dict(target=path, base=0, set=dict(text=text))
        if "basis" in extra:
            edit["refs"] = [dict(kind="about", target=source, version=1)]
        args = dict(mode="edit", requestId="save-" + Path(path).stem,
                    edits=[edit], **extra)
        run("preview", **args)
        receipt = run("submit", **args)
        assert read(path) == text
        return receipt["commit"]

    config = "workspace/创作配置.json"
    plan = "workspace/分集规划.md"
    first = "workspace/drafts/剧本/01.json"
    second = "workspace/drafts/剧本/02.json"
    start = store(config, json.dumps({"集数": 2, "单集目标秒数": 60}))
    imported = run("import", product=load(ROOT / "examples/fixture/novel.json"),
                   requestId="source")
    source = imported["data"]["id"]
    basis = run("checkout", target=source)["data"]["basis"]
    planned = store(plan, "# 分集规划\n第一集取 p1，第二集接 p2。", basis=basis)

    def draft(number, basis):
        block = dict(key=f"b{number}", kind="action", text=f"动作{number}。",
                     **{"from": [f"p{number}"]})
        scene = dict(key=f"s{number}", location="测试场地", setting="内景",
                     time="日", cast=["甲"], blocks=[block])
        episode = dict(key=f"e{number}", title=f"第{number}集", scenes=[scene])
        return json.dumps(dict(basis=basis, selection="1", episode=episode))

    saved = store(first, draft(1, basis), basis=basis)
    assert start < imported["commit"] < planned < saved
    run("unlock")
    ENV["STUDIO_SESSION"] = run("lock", actor="agent/next-writer")["data"]["session"]
    assert not run("brief")["data"]["pendingFiles"]
    assert json.loads(read(config))["集数"] == 2 and "接 p2" in read(plan)
    prior = json.loads(read(first))
    assert prior["episode"]["key"] == "e1"
    old = prior["basis"]
    book = run("checkout", target=old["target"], at=old["at"])
    assert book["data"]["basis"]["snapshot"] == old["snapshot"]
    assert saved < store(second, draft(2, old), basis=old)
    episodes = [json.loads(read(path))["episode"] for path in (first, second)]
    assert not run("catalog", kind="episode")["data"]["items"]
    save(tmp / "input.json", book)
    save(tmp / "draft.json", dict(title="测试", episodes=episodes))
    output = tmp / "merged.json"
    prepare(tmp / "input.json", tmp / "draft.json", output,
            "--format", "screenplay/1", "--chapters", prior["selection"])
    args = dict(mode="create", requestId="merged", productFile=str(output),
                basisFile=str(tmp / "input.json"))
    run("preview", **args)
    run("submit", **args)
    assert len(run("catalog", kind="screenplay")["data"]["items"]) == 1
    assert len(run("catalog", kind="episode")["data"]["items"]) == 2
    print("配置先行、设计落盘、逐集回读、换人续写与合稿通过")


def exercise(out, handoff):
    run("brief")
    book = run("import", product=load(ROOT / "examples/fixture/novel.json"), requestId="novel")["data"]
    novel = checkout(book["id"], "book.json")
    script = tmp / "script.json"
    report = prepare(novel, DRAFTS / "script.draft.json", script, "--chapters", "1",
                     "--format", "screenplay/1")
    assert load(script)["product"]["format"] == "screenplay/1"
    assert report["linkedParagraphs"] == 5 and report["unlinkedBlocks"] == ["b11"]
    assert (report["blocks"], report["linkedBlocks"], report["sourceLinks"]) == (12, 11, 12)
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
        check_metrics(novel, episode)
    prior = run("read", target=note)["data"]
    draft = load(DRAFTS / "board.draft.json")
    draft["records"][0]["uses"] = [dict(target=note, version=prior["object"]["version"], hash=prior["hash"])]
    draft["shots"][0]["sound"]="门外脚步声"
    draft["shots"][0]["start"]="字幕写着凌晨三点"
    save(tmp / "draft.json", draft)
    board = tmp / "board.json"
    stats = prepare(episode, tmp / "draft.json", board, "--format", "storyboard/2")
    assert load(board)["product"]["format"] == "storyboard/2"
    assert load(board)["sourceBasis"] == load(episode)["data"]["basis"]
    assert stats["shots"] == 8 and not stats["issues"] and not stats["warnings"]
    assert stats["durationMs"] == 26000 and stats["timeline"][-1]["endMs"] == 26000
    assert stats["spokenChars"] == 25 and "narrationChars" not in stats
    args = dict(mode="candidate", productFile=str(board), basisFile=str(episode), requestId="board")
    run("preview", **args)
    candidate = run("submit", **args)["data"]["candidate"]
    board_note = draft["records"][0]["path"]
    assert not (project / board_note).exists()
    assert board_note not in str(run("proposal", target=candidate))
    assert board_note in str(run("proposal", target=candidate, workspace="both"))
    adopted = run("adopt", candidate=candidate, confirm=True, requestId="adopt")["data"]
    at = run("status")["commit"]
    result = review(ep, "--board", adopted["id"], "--target-ms", "20000")
    assert all(term in result for term in ("分镜 26000 毫秒", "目标 20000 毫秒", "对白 21 字")) and "估读" not in result
    assert "旧依据" not in result
    review(ep, "--board", ep, fails="分镜")
    trial = ("--shot-trial-ms", "m1", "3000")
    review(ep, *trial, fails="--board")
    assert "超出镜长 300 毫秒" in review(ep, "--board", adopted["id"], *trial)
    assert "含停顿试读" not in review(ep, "--board", adopted["id"])
    assert run("status")["commit"] == at
    assert (project / board_note).is_file()
    assert board_note in str(run("refs", target=note, workspace="both"))
    assert board_note in str(run("refs", target=adopted["keys"]["m8"], workspace="both"))
    assert len(run("refs", target=story["keys"]["b2"])["data"]["users"]) == 0
    assert board_note in str(run("changes", after=0, workspace="both", limit=200))
    for name, fields in [("changes",dict(after=0,limit=200)), ("catalog",{}),
                         ("history",dict(target=ep,scope="tree"))]:
        assert "workspace/" not in str(run(name, **fields))
    for name, target in [("screenplay",ep), ("storyboard",adopted["id"])]:
        content = run("export", target=target, format="md")["data"]["content"]
        assert "workspace/" not in content and "知情边界" not in content and "接下一镜" not in content
        assert "这里是前半句，" in content and "这是后半句。" in content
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
    for handoff in (None, True, False):
        with tempfile.TemporaryDirectory(prefix="studio-creative-") as root:
            tmp = Path(root)
            project = tmp / "project"
            run("init", title="格式测试")
            ENV["STUDIO_SESSION"] = run("lock", actor="agent/writer")["data"]["session"]
            try:
                if handoff is None:
                    check_resume()
                else:
                    exercise(dest if handoff else None, handoff)
            finally:
                run("unlock")
                ENV.pop("STUDIO_SESSION")
