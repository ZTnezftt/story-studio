"""Exercise original drafts and mixed adaptations in disposable projects."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import subprocess
import sys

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
    note(p, PLAN, "第1集 落雨\n第2集 天晴\n@约束 2 带伞", "plan")
    note(p, NOTE, "甲还没回家", "note")
    first, ep, proof = tmp/"first", tmp/"ep", tmp/"proof"
    run(p, "context", 1, "--paragraphs", 1, "--out", first, error="需提供原著")
    run(p, "context", 1, "--original", "--chapters", 1, "--out", first, error="--chapters")
    args = ["context", 1, "--original", "--note", NOTE, "--out", first]
    text = run(p, *args)
    assert "本集原创" in text and "还没回家" in text and "带伞" not in text
    save = ["save", first, ep, "--request-id", "draft1"]
    dump(ep, sample(1))
    run(p, *save, error="不能引用原文")
    assert p.call("episode-context", number=1)["current"]["missing"]
    dump(ep, original(1))
    assert "原创" in run(p, *save, "--out", proof)
    assert "已核回执" in run(p, *save)
    data = p.call("read", target=FIRST)["object"]
    body = json.loads(data["fields"]["text"])
    assert body["selection"] == {"original": True} and "basis" not in body and not data.get("refs")
    ctx = p.call("episode-context", number=1)
    assert ctx["current"]["original"] and not ctx["current"].get("missingBasisOrEpisode") and not ctx["sourceCount"]
    assert "原创" in run(p, "read", "--number", 1, "--sources")
    run(p, "context", 1, "--original", "--revise", 1, "--out", tmp/"skip", error="原稿笔记")
    run(p, *args[:-1], tmp/"rev", "--revise", 1)
    dump(ep, dict(original(1), title="归途"))
    assert "v2" in run(p, "save", tmp/"rev", ep, "--request-id", "rev", "--revise", 1)
    assert p.call("read", target=FIRST, version=1)["object"] == data
    text = run(p, "context", 2, "--original", "--seen", proof, "--out", tmp/"second")
    assert "归途" in text and "带伞" in text
    dump(ep, original(2))
    run(p, "save", tmp/"second", ep, "--request-id", "draft2")
    package = tmp/"pure"
    assemble = ["assemble", "--count", 2, "--title", "雨", "--record", "workspace/制作.md", "--out"]
    assert "原创集：1-2" in run(p, *assemble, package, "--original")
    bundle = read(package)
    assert "sourceBasis" not in bundle and not bundle["links"]
    assert len(bundle["records"][0]["uses"]) == 5
    req = dict(productFile=str(package), mode="create", requestId="pure")
    saved = p.call("submit", **req)
    adopted = p.call("checkout", target=saved["id"])
    assert "basis" not in adopted["object"] and adopted["product"] == bundle["product"]
    assert len(adopted["product"]["episodes"]) == 2
    assert not p.call("episode-context", target=saved["keys"]["e1"])["sourceCount"]
    note(p, NOTE, "甲已到家", "change", 1)
    run(p, *assemble, tmp/"stale", error="汇总前请核对依据")
    assert p.call("check")["verified"]
    subprocess.run([sys.executable, "-B", PREPARE, "--original", ep, tmp/"offline", "--draft-request", "2",
                    "--request-id", "offline"], env=ENV, check=True, capture_output=True)
    assert "basis" not in read(tmp/"offline")
    dump(tmp/"whole", dict(title="归途", episodes=[original(1), original(2)]))
    subprocess.run([sys.executable, "-B", PREPARE, "--original", tmp/"whole", tmp/"prepared"],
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
        (4, dict(episode=original(4), basis={}), "invalidBasis"),
    ]:
        bad["selection"] = {"original": True}
        note(p, f"workspace/drafts/剧本/{n:02}.json", json.dumps(bad), f"invalid-{n}")
        row = p.call("episode-context", number=n)["current"]
        assert row[flag] and not row.get("original")


def mixed(p, tmp):
    book = setup(p, tmp)

    note(p, PLAN, "第1集 甲\n第2集 乙\n第3集 丙", "numbered", 1)

    def write(n, is_original, rev=0):
        key = f"ep-{n}-{rev}"
        card = tmp/key
        extra = ["--revise", rev] if rev else []
        args = [n, "--original"] if is_original else [tmp/"book", n, "--chapters", "1-2"]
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
    run(p, "assemble", "--original", *args, error="有改编取材")
    assert "原创集：2" in run(p, "assemble", tmp/"book", *args)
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


if __name__ == "__main__":
    for case in (pure, mixed):
        with TemporaryDirectory() as folder:
            tmp = Path(folder)
            p = Project(tmp/"project")
            p.call("init", title="测试")
            with p.lock("agent/original"):
                case(p, tmp)
            print(case.__name__, "passed", flush=True)
