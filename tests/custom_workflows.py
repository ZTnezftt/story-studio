"""Replay management Skill procedures against the same novel in isolated stores."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory

from agent_workflow import Project, dump, note, read, run
from agent_workflow_edges import CFG, PLAN, NOTE, sample
from creative_intake import intake
from standalone_skills import selection

CHOICE = "workspace/工作流.json"
PROGRESS = "workspace/工作流进度.json"
NOVEL = dict(format="novel/1", title="雨", chapters=[
    dict(key="c1", title="站台", paragraphs=[dict(key=f"p{i}", text=f"雨声{i}") for i in range(1, 5)])
])


def saved(p, path, **options):
    return json.loads(p.call("read", target=path, **options)["object"]["fields"]["text"])


def existing_choice(tmp, name):
    """A new installation must leave a previous choice and its evidence recoverable."""
    p = Project(tmp / ("previous-" + name))
    p.call("init", title="换版核对")
    # Previously shipped definitions. The choice version is independent of the progress note.
    previous = {"free-first": "a7c993b5f71f6d4a0b1441a9854a028b036a09ae5c71b4d1a64407612dc1a4ed",
                "default": "86601cfd5e2a4767083f1b323db7d2a841f6848ac006c1ba21db157ca6af7c14"}
    old = dict(id=name, version=3 if name == "default" else 2, sha256=previous[name])
    stage = "free" if name == "free-first" else "draft"
    with p.lock("agent/original"):
        note(p, CFG, '{"集数":3}', "cfg")
        note(p, CHOICE, json.dumps(old), "select")
        note(p, PROGRESS, json.dumps(dict(workflowVersion=1, stage=stage)), "pause")
    p = Project(p.path)
    through = p.call("brief")["through"]
    p.call("handoff")
    latest = selection(old["id"])
    assert old["version"] < latest["version"] and old["sha256"] != latest["sha256"]
    assert saved(p, CHOICE) == old and saved(p, PROGRESS)["workflowVersion"] == 1
    assert p.call("check")["verified"] and p.call("brief")["through"] == through
    # Model an explicitly approved change. Old progress still belongs to selection v1.
    with p.lock("agent/upgrade"):
        note(p, CHOICE, json.dumps(latest), "upgrade", 1)
        assert saved(p, CHOICE, version=1) == old and saved(p, CHOICE) == latest
        assert saved(p, PROGRESS)["workflowVersion"] == 1
        note(p, PROGRESS, json.dumps(dict(workflowVersion=2, stage=stage, completed=[])), "recheck", 1)
        assert saved(p, PROGRESS, version=1)["workflowVersion"] == 1
        assert saved(p, PROGRESS)["workflowVersion"] == 2
        assert latest["version"] != old["version"]


def exercise(tmp, name):
    tmp.mkdir()
    p = Project(tmp / "project")
    p.call("init", title="同源对照")
    custom = name == "ending-first"
    order = [3, 1, 2] if custom else [1, 2, 3]
    branch = ["--no-plan"] if custom else []
    with p.lock("agent/manager"):
        note(p, CFG, '{"集数":3}', "cfg")
        note(p, CHOICE, json.dumps(selection(name)), "workflow")
        root = p.call("import", product=NOVEL, requestId="novel")
        book = tmp / "book"
        dump(book, p.request("checkout", target=root["id"]))
        note(p, NOTE, "乙知道去向", "character")
        if custom:
            for args, error in [([], "尚未保存"), (branch, "上集"),
                                (branch + ["--plan", PLAN], "--no-plan"),
                                (branch + ["--plan-lines", 1, 2], "--no-plan"),
                                (["--no-previous", "--previous-episode", "x"], "--no-previous")]:
                run(p, "context", 3, *args, "--out", tmp/"bad", error=error)
                assert not (tmp/"bad").exists()
        else:
            note(p, PLAN, "第1集 雨声\n第2集 站台\n第3集 回家", "plan")
            run(p, "context", 3, "--out", tmp/"bad", error="上集")

    def write(n, independent=False, revise=False):
        tag = str(n) + ("-rev" if revise else "")
        ctx, ep = tmp/("card"+tag), tmp/("source"+tag)
        opts = ["--revise", 1] if revise else []
        flags = ["--no-previous"] if independent else []
        text = run(p, "context", book, n, "--paragraphs", "1-4", "--note", NOTE,
                   *branch, *flags, *opts, "--out", ctx)
        assert ("上集 " in text) == (n > 1 and not independent)
        dump(ep, sample(n))
        save = ["save", ctx, ep, "--request-id", "write-"+tag, *opts]
        run(p, *save)
        assert "已核回执" in run(p, *save)
        basis = p.call("episode-context", number=n)["current"]["creativeBasis"]
        assert basis.get("noPlan", False) == custom and (PLAN == basis.get("plan")) != custom
        assert basis.get("noPrevious", False) == independent
        assert basis["inputs"][CFG] == basis["inputs"][NOTE] == 1
        assert "乙知道去向" in run(p, "read", "--number", n, "--sources")
        return basis

    with p.lock("agent/writer"):
        start = write(order[0], custom)
        note(p, PROGRESS, json.dumps(dict(workflowVersion=1, stage="draft",
             completed=[dict(target=start["draft"], version=1)], next=order[1])), "pause")

    p = Project(p.path)
    p.call("handoff")
    assert saved(p, CHOICE) == selection(name) and saved(p, PROGRESS)["next"] == order[1]
    with p.lock("agent/resume"):
        for n in order[1:]:
            write(n)
        if custom:
            ctx = p.call("episode-context", number=3, noPlan=True, noPrevious=True)
            assert "plan" not in ctx and "previous" not in ctx
            assert ctx["current"]["creativeBasis"] == start and not start["needsReview"]
            for fields in [dict(noPlan=True, plan=PLAN), dict(noPrevious=True, previousEpisode="x"),
                           dict(noPlan="yes"), dict(noPlan=True, config="workspace/drafts/剧本/01.json")]:
                p.request("episode-context", number=3, error="INVALID_REQUEST", **fields)
            assert "workspace/drafts/剧本/02.json" in write(3, revise=True)["inputs"]
            note(p, PLAN, "未采用的试验规划", "unrelated")
            assert not p.call("episode-context", number=3)["current"]["draftReview"]["needsReview"]
        bundle = tmp/"bundle"
        args = ["assemble", book, "--title", "雨", "--record", "workspace/交稿.md"]
        if custom:
            for extra in (["3,3"], ["3,0"], ["3,1", "--count", 2],
                          ["3", "--first", 1], ["3", "--tail-from", 3]):
                run(p, *args, "--episodes", *extra, "--out", bundle, error="--episodes")
            run(p, *args, "--episodes", "3,1", "--out", tmp/"sample")
            assert [e["key"] for e in read(tmp/"sample")["product"]["episodes"]] == ["e3", "e1"]
        seq = ["--episodes", "1,2,3"] if custom else ["--count", 3]
        run(p, *args, *seq, "--out", bundle)
        assert [e["key"] for e in read(bundle)["product"]["episodes"]] == ["e1", "e2", "e3"]
        assert all(path not in bundle.read_text() for path in (CHOICE, PROGRESS))
        if custom:
            # Saving progress is operational and must never invalidate the creative inputs.
            note(p, PROGRESS, json.dumps(dict(workflowVersion=1, stage="review")), "review", 1)
        result = p.save(dict(mode="create", requestId="take", productFile=str(bundle), basisFile=str(book)))
        target = result["keys"]["e3"]
        assert "乙知道去向" in run(p, "read", "--target", target, "--sources")
        note(p, NOTE, "乙还不知道", "changed", 1)
        assert NOTE in p.call("episode-context", target=target)["current"]["creativeBasis"]["changed"]
        if custom:
            run(p, *args, *seq, "--out", tmp/"stale", error="汇总前请核对依据")
            assert not (tmp/"stale").exists()
        assert p.call("check")["verified"]
        return p.call("brief")["project"]


def free_first(tmp):
    """Replay the file handoff after confirmation. Agent isolation needs a separate creative trial."""
    tmp.mkdir()
    brief = tmp / "给编剧的简报"
    brief.write_text("红果风格。父亲隐瞒了救女儿的代价。")
    scene = "workspace/manuscripts/rain/door.md"
    index = "workspace/handoffs/rain.json"
    spec = {"集数": 1, "每集毫秒": 57000, "风格": "红果"}
    free = tmp / "free"
    free.mkdir()
    natural = free / "自然稿.md"
    natural.write_text("她递上欠条。“是你签的？”父亲点头，把一张医院的收据压在欠条上。")
    frozen = natural.read_bytes()
    packet = [brief.read_text(), natural.read_text()]
    assert not any(k in "".join(packet) for k in ("集数", "毫秒", "57000"))
    (free / "估算.md").write_text("自然停点在收据出现后。估计 40 秒，未实测。")
    dump(free / "规格.json", spec)
    review = "委托一集 57 秒。补写认账后的反应。未实测。"
    (free / "规格复盘.md").write_text(review)
    final = free / "确认稿.md"
    final.write_text("女儿　是你签的？\n父亲点头。她抓起欠条，一张医院收据飘落。")
    assert natural.read_bytes() == frozen

    package = tmp / "交接"
    package.mkdir()
    raw = final.read_text()
    (package / "确认稿.txt").write_text(raw)
    (package / "复盘.txt").write_bytes((free / "规格复盘.md").read_bytes())
    dump(package / "manifest.json", dict(items=[dict(id="door", kind="screenplay", file="确认稿.txt",
                                                      intent="preserve", visibility="private"),
                                                 dict(id="review", kind="note", file="复盘.txt",
                                                      intent="preserve", visibility="private")]))
    free.rename(tmp / "停用")
    p = Project(tmp/"project")
    p.call("init", title="先写戏再定集")
    with p.lock("agent/manager"):
        note(p, CFG, json.dumps(spec, ensure_ascii=False), "cfg")
        note(p, CHOICE, json.dumps(selection("free-first")), "flow")
        targets = [("review", "workspace/规格复盘.md")]
        assert intake(p, package, tmp / "request", key="rain", targets=targets)["status"] == "prepared"
        p.save(read(tmp / "request"))
        note(p, PROGRESS, json.dumps(dict(workflowVersion=1, stage="received",
             completed=[dict(target=scene, version=1)], next="convert")), "pause")

    # Continue from a received copy alone. Neither the package nor a new
    # planning note is needed to convert an already confirmed episode.
    package.rename(tmp/"接收完成")
    assert p.call("backup", destination=str(tmp/"resume"))["verified"]
    p = Project(tmp/"resume")
    assert not p.call("handoff").get("draftProgress", {}).get("saved")
    assert saved(p, CHOICE) == selection("free-first")
    assert saved(p, PROGRESS)["completed"] == [dict(target=scene, version=1)]
    def text(path):
        return p.call("read", target=path)["object"]["fields"]["text"]

    assert text(scene) == raw and raw != frozen.decode()
    assert saved(p, index)["items"][0]["target"] == scene
    assert saved(p, CFG) == spec
    assert "57000" in run(p, "context", 1, "--no-plan", "--out", tmp/"manager-only")
    with p.lock("agent/convert"):
        assert text("workspace/规格复盘.md") == review
        ctx, draft = tmp/"card", tmp/"draft"
        view = run(p, "context", 1, "--no-plan", "--note", scene, "--reference", "workspace/规格复盘.md", "--out", ctx)
        assert all(line in view for line in raw.splitlines()) and "57000" in view
        dump(draft, dict(key="e1", scenes=[dict(key="s1", blocks=[
            dict(key="ask", kind="dialogue", speaker="女儿", text="是你签的？"),
            dict(key="answer", kind="action", text="父亲点头。她抓起欠条，一张医院收据飘落。"),
        ])]))
        proof = json.loads(run(p, "save", ctx, draft, "--request-id", "cut", "--cite", "s1", scene,
                               "--target-ms", spec["每集毫秒"], "--scene-ms", "s1", 47000, "--format", "json"))
        assert proof["timing"]["budget"]["differenceMs"] == -10000 and "trialMs" not in proof["timing"]
        basis = p.call("episode-context", number=1)["current"]["creativeBasis"]
        assert basis["inputs"][scene] == 1 and basis["scopes"][scene] == ["s1"]
        assert text(scene) == raw and not basis["needsReview"]
        assert basis["noPlan"] and "workspace/规格复盘.md" not in basis["inputs"]
    # A new manager resumes after saving the draft and before adoption.
    assert p.call("backup", destination=str(tmp/"adoption"))["verified"]
    p = Project(tmp/"adoption")
    assert p.call("handoff")["draftProgress"]["saved"] == 1
    p.request("read", target=PLAN, error="NOT_FOUND")
    with p.lock("agent/receiver"):
        bundle = tmp / "confirmed"
        run(p, "assemble", "--count", 1, "--title", "雨", "--record", "workspace/汇总.md", "--out", bundle)
        result = p.save(dict(mode="create", requestId="adopt", productFile=str(bundle)))
        ep = result["keys"]["e1"]
        product = p.call("checkout", target=ep)["product"]
        assert product["episodes"] == [saved(p, basis["draft"])["episode"]]
        blocks = product["episodes"][0]["scenes"][0]["blocks"]
        assert "\n".join((b["speaker"]+"　" if "speaker" in b else "")+b["text"] for b in blocks) == raw
        adopted = p.call("episode-context", target=ep)["current"]["creativeBasis"]
        assert adopted == basis and adopted["targetMs"] == 57000
        assert adopted["draftBudget"]["sceneMs"] == {"s1": 47000} and "draftTrial" not in adopted
        note(p, scene, raw.replace("欠条", "字据"), "source-change", 1)
        uses = p.list("episode-context", memory=scene)
        assert len(uses) == 2 and all(x["needsReview"] and x["keys"] == ["s1"] for x in uses)
        assert [x["episode"] for x in uses if "episode" in x] == [ep]
        assert p.call("episode-context", target=ep)["current"]["creativeBasis"]["changed"] == [scene]
        assert p.call("checkout", target=ep)["product"] == product
        note(p, CFG, json.dumps(dict(spec, 每集毫秒=60000), ensure_ascii=False), "change", 1)
        assert CFG in p.call("episode-context", number=1)["current"]["draftReview"]["changed"]
        assert p.call("check")["verified"]


if __name__ == "__main__":
    with TemporaryDirectory() as folder:
        base = Path(folder)
        existing_choice(base, "free-first")
        existing_choice(base, "default")
        free_first(base/"free")
        assert exercise(base/"a", "default") != exercise(base/"b", "ending-first")
    print("自由戏稿后定集、顺写和结局先行的取材、断点恢复、修订、汇总及采用依据通过")
