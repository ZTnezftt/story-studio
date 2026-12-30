"""Private creative decisions, optional reading and direct sources in temporary projects."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import subprocess
import sys
import zipfile

from agent_workflow import Project, dump, note, read, run
from agent_workflow_edges import CFG, PLAN, NOTE, FIRST, sample, setup
from docdb_common import ENV, PREPARE


def original(n):
    ep = sample(n)
    for block in ep["scenes"][0]["blocks"]:
        if "from" in block:
            block["from"] = []
    return ep


def pure(p, tmp):
    note(p, CFG, '{"集数":2}', "cfg")
    note(p, PLAN, "@约束 1 保留雨声\n第1集 落雨\n@约束 2 带伞\n无对白\n第2集 天晴", "plan")
    note(p, NOTE, "甲还没回家", "note")
    first, ep, proof = tmp/"first", tmp/"ep", tmp/"proof"
    run(p, "context", 1, "--paragraphs", 1, "--out", first, error="检出文件")
    run(p, "context", 1, "--paragraphs", 1, "--chapters", 1, "--out", first, error="--chapters")
    ref = "workspace/参考.md"
    note(p, ref, "只作参考", "unused")
    args = ["context", 1, "--note", NOTE, "--reference", ref, "--out", first]
    text = run(p, *args)
    assert "只作参考" in text and "还没回家" in text and "带伞" not in text
    note(p, ref, "未采用的改动", "unused2", 1)
    save = ["save", first, ep, "--request-id", "draft1", "--cite", "s1", NOTE, "--cite", "b1_1", NOTE]
    dump(ep, sample(1))
    run(p, *save, error="未选择原文")
    assert p.call("episode-context", number=1)["current"]["missing"]
    dump(ep, original(1))
    run(p, *save, "--cite", "bad", NOTE, error="没有短名")
    run(p, *save, "--cite", "s1", ref, error="--note")
    assert "采用记忆1" in run(p, *save, "--out", proof)
    assert "已核回执" in run(p, *save, "--format", "agent")
    verified = json.loads(run(p, *save, "--format", "json"))
    assert verified == json.loads(proof.read_text())
    assert verified["summary"]["status"] == "notesOnly" and verified["summary"]["requestId"] == "draft1"
    data = p.call("read", target=FIRST)["object"]
    body = json.loads(data["fields"]["text"])
    assert "selection" not in body and ref not in body["planning"]["inputs"] and "basis" not in body and not data.get("refs")
    ctx = p.call("episode-context", number=1)
    assert not ctx["current"].get("missingBasisOrEpisode") and not ctx["sourceCount"]
    basis = ctx["current"]["creativeBasis"]
    assert basis["scopes"][NOTE] == ["s1", "b1_1"] and basis["planVersion"] == 1 and basis["inputs"][NOTE] == 1
    assert "创作依据" in run(p, "read", "--number", 1, "--sources")
    run(p, "context", 1, "--revise", 1, "--out", tmp/"skip", error="原稿笔记")
    run(p, *args[:-1], tmp/"rev", "--revise", 1)
    dump(ep, dict(original(1), title="归途"))
    assert "v2" in run(p, "save", tmp/"rev", ep, "--request-id", "rev", "--revise", 1)
    assert p.call("read", target=FIRST, version=1)["object"] == data
    text = run(p, "context", 2, "--seen", proof, "--out", tmp/"second")
    assert "归途" in text and "带伞" in text
    dump(ep, original(2))
    run(p, "save", tmp/"second", ep, "--request-id", "draft2")
    package = tmp/"pure"
    assemble = ["assemble", "--count", 2, "--title", "雨", "--record", "workspace/制作.md", "--out"]
    assert "省略 basisFile" in run(p, *assemble, package)
    bundle = read(package)
    assert "sourceBasis" not in bundle and not bundle["links"]
    assert len(bundle["records"][0]["uses"]) == 5
    req = dict(productFile=str(package), mode="create", requestId="pure")
    saved = p.call("submit", **req)
    adopted = p.call("checkout", target=saved["id"])
    assert "basis" not in adopted["object"] and adopted["product"] == bundle["product"]
    assert len(adopted["product"]["episodes"]) == 2
    assert not p.call("episode-context", target=saved["keys"]["e1"])["sourceCount"]
    assert NOTE not in json.dumps(adopted, ensure_ascii=False)
    eid = saved["keys"]["e1"]
    board = dict(format="storyboard/2", scenes=[dict(scene="雨中", shots=[dict(key="m", duration=2, size="近景",
                 angle="平视", move="固定", action="雨滴", links=[dict(kind="source",target="b1_0")])])])
    b = p.call("submit", mode="create", requestId="board", product=board, basis=p.call("checkout",target=eid)["basis"])
    p.call("export", output=str(tmp/"private.zip"))
    with zipfile.ZipFile(tmp/"private.zip") as archive:
        contents = b"".join(archive.read(name) for name in archive.namelist())
        for value in (NOTE, "甲还没回家", PLAN, "只作参考", "workspace/"):
            assert value.encode() not in contents
    note(p, NOTE, "甲已到家", "change", 1)
    assert p.call("episode-context", memory=ref)["total"] == 0
    first_page = p.call("episode-context",memory=NOTE,limit=1)
    assert first_page["total"] == 2 and first_page["items"][0]["needsReview"]
    row, = p.call("episode-context",memory=NOTE,offset=first_page["nextOffset"])["items"]
    assert row["episode"] == eid and row["keys"] == ["s1","b1_1"] and row["version"] == 1
    assert row["boards"] == [b["id"]] and row["needsReview"]
    assert p.call("episode-context",target=eid)["current"]["creativeBasis"]["changed"] == [NOTE]
    assert not p.call("episode-context",target=saved["keys"]["e2"])["current"]["creativeBasis"]["needsReview"]
    old = run(p, "read", "--target", eid, "--sources")
    assert "保留雨声" in old and "带伞" not in old and "无对白" in old
    assert NOTE in old and "甲还没回家" in old and "甲已到家" not in old and "第2集 天晴" not in old
    note(p, PLAN, "@约束 1 保留雨声\n第1集 落雨\n@约束 2 带伞\n无对白\n第2集 放晴", "late-plan", 1)
    plan_uses = p.call("episode-context", memory=PLAN)["items"]
    assert len(plan_uses) == 4 and all(row["needsReview"] == (row["number"] == 2) for row in plan_uses)
    p.request("episode-context",memory=NOTE,number=1,error="INVALID_REQUEST")
    p.request("episode-context",memory=NOTE,workspace="creative",error="INVALID_REQUEST")
    run(p, *assemble, tmp/"stale", error="汇总前请核对依据")
    assert p.call("check")["verified"]
    subprocess.run([sys.executable, "-B", PREPARE, ep, tmp/"offline", "--draft-request", "2",
                    "--request-id", "offline"], env=ENV, check=True, capture_output=True)
    assert "basis" not in read(tmp/"offline")
    dump(tmp/"whole", dict(title="归途", episodes=[original(1), original(2)]))
    subprocess.run([sys.executable, "-B", PREPARE, tmp/"whole", tmp/"prepared"],
                   env=ENV, check=True, capture_output=True)
    prepared = read(tmp/"prepared")
    assert "sourceBasis" not in prepared and not prepared["links"]
    p.call("preview", mode="create", productFile=str(tmp/"prepared"))
    other = Project(tmp/"other")
    other.call("init", title="另一个项目")
    with other.lock("agent/original"):
        run(other, *save, error="项目或草稿目标不符")
    for n, bad, flag in [
        (3, dict(episode=sample(3)), "invalidSources"),
        (4, dict(episode=original(4), basis={}), "missingBasisOrEpisode"),
    ]:
        bad["planning"] = body["planning"]
        note(p, f"workspace/drafts/剧本/{n:02}.json", json.dumps(bad), f"invalid-{n}")
        row = p.call("episode-context", number=n)["current"]
        assert row[flag]


def mixed(p, tmp):
    book = setup(p, tmp)

    note(p, PLAN, "第1集 甲\n第2集 乙\n第3集 丙", "numbered", 1)

    def write(n, is_original, rev=0):
        key = f"ep-{n}-{rev}"
        card = tmp/key
        extra = ["--revise", rev] if rev else []
        args = [n] if is_original else [tmp/"book", n, "--chapters", "1-2"]
        text = run(p, "context", *args, *extra, "--out", card)
        assert ("段1 🪟" in text) != is_original
        dump(tmp/"ep", original(n) if is_original else sample(n))
        run(p, "save", card, tmp/"ep", "--request-id", key, *extra)
        row = p.call("episode-context", number=n)
        assert row["sourceCount"] == (0 if is_original else 3)

    write(1, False)
    write(2, True)
    write(3, False)
    package = tmp/"mixed"
    args = ["--count", 3, "--title", "雨", "--record", "workspace/汇总.md", "--out", package]
    run(p, "assemble", *args, error="直接引用")
    assert "直接引用小说6处" in run(p, "assemble", tmp/"book", *args)
    data = read(package)
    assert data["sourceBasis"] == book["data"]["basis"] and len(data["links"]) == 6
    assert not any(link["owner"].startswith("b2_") for link in data["links"])
    saved = p.call("submit", mode="create", requestId="mixed", productFile=str(package), basisFile=str(tmp/"book"))
    for i, expected in enumerate([3, 0, 3], 1):
        assert p.call("episode-context", target=saved["keys"][f"e{i}"])["sourceCount"] == expected
    write(1, True, 1)
    assert not p.call("read", target=FIRST)["object"].get("refs")
    assert p.call("read", target=FIRST, version=1)["object"]["refs"]
    write(1, False, 2)
    assert "basis" not in json.loads(p.call("read", target=FIRST, version=2)["object"]["fields"]["text"])
    assert p.call("check")["verified"]


def continuity(p, tmp):
    note(p, CFG, '{"集数":3}', "cfg")
    note(p, PLAN, "第1集 甲\n第2集 乙\n第3集 丙", "plan")

    def save(n, rev=0, location=None):
        key = f"ep-{n}-{rev}"
        extra = ["--revise", rev] if rev else []
        run(p, "context", n, "--out", tmp/key, *extra)
        episode = original(n)
        if location:
            episode["scenes"][0]["location"] = location
        dump(tmp/"draft", episode)
        run(p, "save", tmp/key, tmp/"draft", "--request-id", key, *extra)

    for n in range(1, 4):
        save(n)
    third = FIRST.replace("01.json", "03.json")
    old = p.call("read", target=third)
    args = ["assemble", "--count", 3, "--title", "接戏", "--record", "workspace/汇总.md", "--out", tmp/"bundle"]
    save(1, 1, "车库")
    assert p.call("handoff")["draftProgress"]["review"] == [2]
    run(p, *args, error="第2集")
    save(2, 1)
    current = p.call("read", target=third)
    assert current["hash"] == old["hash"]
    assert not current["draftReview"]["needsReview"], current["draftReview"]
    assert p.call("handoff")["draftProgress"]["review"] == []
    assert "预览通过" in run(p, *args)
    save(2, 2, "码头")
    assert p.call("handoff")["draftProgress"]["review"] == [3]
    run(p, *args[:-1], tmp/"later", error="第3集")


def reading(p, tmp):
    book = setup(p, tmp)
    dump(tmp/"whole", dict(title="改写", episodes=[original(1)]))
    subprocess.run([sys.executable, "-B", PREPARE, tmp/"book", tmp/"whole", tmp/"prepared"],
                   env=ENV, check=True, capture_output=True)
    assert "sourceBasis" not in read(tmp/"prepared")
    run(p, "context", tmp/"book", 1, "--paragraphs", 1, "--out", tmp/"card")
    p.call("submit", requestId="change", mode="edit", basis=book["data"]["basis"],
           edits=[dict(key="p1", set=dict(text="事后修订的素材"))])
    dump(tmp/"draft", original(1))
    run(p, "save", tmp/"card", tmp/"draft", "--request-id", "one")
    assert not p.call("read",target=FIRST)["object"].get("refs")
    run(p, "assemble", "--count", 1, "--title", "改写", "--record", "workspace/采用.md", "--out", tmp/"bundle")
    bundle = read(tmp/"bundle")
    assert "sourceBasis" not in bundle and not bundle["links"]
    note(p, PLAN, "第一集重新写", "changed-plan", 1)
    p.request("submit", mode="create", requestId="changed", productFile=str(tmp/"bundle"), error="INPUT_CHANGED")


if __name__ == "__main__":
    for case in (continuity, pure, mixed, reading):
        with TemporaryDirectory() as folder:
            tmp = Path(folder)
            p = Project(tmp/"project")
            p.call("init", title="测试")
            with p.lock("agent/original"):
                case(p, tmp)
            print(case.__name__, "passed", flush=True)
