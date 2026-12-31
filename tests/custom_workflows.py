"""Replay two management Skill procedures against the same novel in isolated stores."""
import hashlib
import json
from pathlib import Path
from tempfile import TemporaryDirectory

from agent_workflow import Project, dump, note, read, run
from agent_workflow_edges import CFG, PLAN, NOTE, sample
from docdb_common import ROOT

CHOICE = "workspace/工作流.json"
PROGRESS = "workspace/工作流进度.json"
NOVEL = dict(format="novel/1", title="雨", chapters=[
    dict(key="c1", title="站台", paragraphs=[dict(key=f"p{i}", text=f"雨声{i}") for i in range(1, 5)])
])


def selection(name):
    path = ROOT / ".agents/skills/story-project/workflows" / name / "WORKFLOW.md"
    raw = path.read_bytes()
    assert f"标识 `{name}`，版本 `1`" in raw.decode()
    return dict(id=name, version=1, sha256=hashlib.sha256(raw).hexdigest())


def saved(p, path):
    return json.loads(p.call("read", target=path)["object"]["fields"]["text"])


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


if __name__ == "__main__":
    with TemporaryDirectory() as folder:
        base = Path(folder)
        assert exercise(base/"a", "default") != exercise(base/"b", "ending-first")
    print("顺写和结局先行的取材、断点恢复、修订、汇总及采用依据通过")
