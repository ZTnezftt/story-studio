"""Use the managed creator contracts directly, without an external author or intake."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory

from agent_workflow import Project, dump, note, read, run
from agent_workflow_edges import CFG, FIRST, PLAN
from custom_workflows import CHOICE, PROGRESS, saved
from docdb_common import ROOT
from standalone_skills import selection

ROLE = "workspace/人物/林秋.md"
PAYOFF = "workspace/门口这场戏/伏笔与回收.md"
SCENE = "workspace/试写/开门.md"
ALTERNATIVE = "workspace/另一种收尾.md"
CUT = "workspace/拍摄/挂牌何时翻面.md"


def design(p):
    guide = (ROOT / ".agents/skills/story-project/references/workspace.md").read_text()
    request = json.loads(guide.split("```json\n")[1].split("```")[0])
    with p.lock("agent/writer"):
        note(p, CFG, '{"集数":1}', "cfg")
        note(p, CHOICE, json.dumps(selection("free-first")), "flow")
        summary = p.save(request)["summary"]
        assert summary["status"] == "notesOnly" and summary["created"] == 2
        pin, = p.call("read", target=PAYOFF)["referencedNotes"]
        assert pin["path"] == ROLE and pin["version"] == 1 and not pin["stale"]
        assert pin["text"] == request["edits"][0]["set"]["text"]
        ref, = p.call("refs", target=ROLE, workspace="both")["users"]
        assert ref["id"] == PAYOFF and ref["usesVersion"] == 1
        note(p, ALTERNATIVE, "留作备选。姐姐拿回钥匙。", "alternate")
        note(p, SCENE, "弟弟拧不开门。林秋伸出手，转去擦门牌。林秋：往上提。弟弟提着门把打开门。", "scene")
        note(p, PROGRESS, json.dumps(dict(workflowVersion=1, stage="review",
             completed=[dict(target=SCENE, version=1)])), "pause")
        assert not p.call("handoff").get("draftProgress", {}).get("saved")
        p.request("read", target=FIRST, error="NOT_FOUND")
        p.request("preview", mode="edit", edits=[dict(target="free/试稿.md", base=0,
                  set=dict(text="不应入库"))], error="NOT_FOUND")


def write(p, tmp):
    assert saved(p, PROGRESS)["completed"] == [dict(target=SCENE, version=1)]
    assert saved(p, CHOICE) == selection("free-first")
    with p.lock("agent/resume"):
        note(p, "workspace/规格复盘.md", "单集，未指定时长。保留开门动作与末句。", "review")
        note(p, PLAN, "第1集 林秋让弟弟自己开门，交出钥匙。", "plan")
        ctx, bundle = tmp / "card", tmp / "bundle"
        run(p, "context", 1, "--note", SCENE, "--note", ROLE, "--note", PAYOFF,
            "--reference", ALTERNATIVE, "--out", ctx)
        script = ROOT / "examples/creative/keys.episode.json"
        run(p, "save", ctx, script, "--request-id", "draft", "--cite", "s1", SCENE,
            "--cite", "b3", ROLE, "--cite", "b6", PAYOFF)
        assert saved(p, FIRST)["episode"] == read(script)
        note(p, ALTERNATIVE, "保留旧结尾，不再追加。", "alternate-2", 1)
        run(p, "assemble", "--count", 1, "--title", "交钥匙", "--record", "workspace/交稿.md", "--out", bundle)
        receipt = p.save(dict(mode="create", productFile=str(bundle), requestId="script"))
        assert p.call("export", target=receipt["id"], format="zip", preview=True)["noteCounts"]["selected"] == 0
        ep = receipt["keys"]["e1"]
        pinned = p.call("episode-context", target=ep)["current"]["creativeBasis"]
        assert pinned["inputs"] == {SCENE: 1, ROLE: 1, PAYOFF: 1, CFG: 1} and not pinned["needsReview"]
        assert not p.call("episode-context", memory=ALTERNATIVE)["total"]
        return ep


def produce(p, tmp, ep):
    with p.lock("agent/director"):
        checkout = p.call("checkout", target=ep)
        assert checkout["product"]["episodes"] == [read(ROOT / "examples/creative/keys.episode.json")]
        payoff = p.call("read", target=PAYOFF)
        record = dict(path=CUT, text="等弟弟开门后再露出空白的一面。", outputs=["tag"],
                      uses=[dict(target=PAYOFF, version=payoff["object"]["version"], hash=payoff["hash"])])
        shots = [dict(key="lock", action="弟弟试钥匙。林秋抹门牌，弟弟提门把开门。",
                      audio=[dict(speaker="弟弟", text="姐，搭把手。"), dict(speaker="林秋", text="往上提。"),
                             dict(speaker="弟弟", text="进来坐会儿？")]),
                 dict(key="tag", action="林秋翻过钥匙圈上的挂牌，背面空白。",
                      audio=[dict(speaker="林秋", text="写你名字吧。", note="画外")])]
        board = p.save(dict(mode="create", requestId="board", basis=checkout["basis"], records=[record],
                       product=dict(format="storyboard/2", scenes=[dict(scene="旧居门口 日", shots=shots)])))
        assert CUT in {row["id"] for row in p.call("refs", target=PAYOFF, workspace="both")["users"]}
        assert CUT not in str(p.call("refs", target=board["keys"]["tag"]))
    with p.lock("agent/art"):
        head = p.call("brief")
        card = dict(kind="prop", key="label", name="挂牌", visual="背面空白。", evidence=[board["keys"]["tag"]])
        dump(tmp / "cards", dict(project=head["project"], at=head["through"], requestId="props", elements=[card]))
        p.save(p.asset("plan", tmp / "cards"))
    return board["id"]


def resume(p, ep, board):
    assert p.call("check")["verified"]
    assert p.asset("read", "label")["data"]["name"] == "挂牌"
    shots = p.call("checkout", target=board)["product"]
    assert shots["scenes"][0]["shots"][1]["key"] == "tag"
    script = p.call("checkout", target=ep)["product"]
    assert saved(p, FIRST)["episode"] == script["episodes"][0]
    original = p.call("read", target=ROLE)["object"]["fields"]["text"]
    with p.lock("human/author"):
        note(p, ROLE, "林秋第一次来，还不熟悉这把锁。", "revision", 1)
    pin, = p.call("read", target=PAYOFF)["referencedNotes"]
    assert pin["stale"] and pin["version"] == 1 and pin["currentVersion"] == 2 and pin["text"] == original
    uses = p.call("episode-context", memory=ROLE)["items"]
    assert len(uses) == 2 and all(row["needsReview"] and row["version"] == 1 for row in uses)
    row, = (row for row in uses if "episode" in row)
    assert row["episode"] == ep and row["boards"] == [board] and row["keys"] == ["b3"]
    assert p.call("episode-context", target=ep)["current"]["creativeBasis"]["changed"] == [ROLE]
    assert p.call("checkout", target=board)["product"] == shots
    assert p.call("checkout", target=ep)["product"] == script
    assert p.call("check")["verified"]


if __name__ == "__main__":
    with TemporaryDirectory() as folder:
        root = Path(folder).resolve()
        path = root / "project"
        p = Project(path)
        p.call("init", title="交钥匙")
        design(p)
        with TemporaryDirectory() as work:
            tmp = Path(work)
            ep = write(Project(path), tmp)
            board = produce(Project(path), tmp, ep)
        assert list(root.iterdir()) == [path]
        assert not any((path / name).exists() for name in ("free", "handoff", "workspace/handoffs"))
        backup = root / "backup"
        assert p.call("backup", destination=str(backup))["verified"]
        path.rename(root / "offline")
        resume(Project(backup), ep, board)
    print("受管创作直存、私有引用、单集采用、分镜与资产、备份换人和改稿反查通过")
