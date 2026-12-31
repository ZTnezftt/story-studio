"""Atomic rebind of reordered original shots, explicit insertion and multi-page patches."""
from pathlib import Path
import json
import subprocess
import sys
from tempfile import TemporaryDirectory

from docdb_common import ENV, PREPARE, Project, dump, read
sys.path.insert(0, str(PREPARE.parent))
import rebind


def seed(p, size):
    block = dict(key="word", kind="dialogue", text="旧词", speaker="甲")
    script = dict(format="screenplay/1", title="接续", episodes=[
        dict(key="ep", scenes=[dict(key="stage", blocks=[block])])])
    keys = p.call("submit", mode="create", product=script, requestId="script")["keys"]
    source = p.call("checkout", target=keys["ep"])["basis"]
    shots = [dict(key=f"m{i}", action="灯亮", duration=3) for i in range(size)]
    scenes = [dict(key="room", scene="前厅", shots=shots[:2]), dict(key="yard", scene="庭院", shots=shots[2:])]
    board = p.call("submit", mode="create", basis=source, requestId="cut",
                   product=dict(format="storyboard/2", scenes=scenes))
    p.call("submit", mode="edit", basis=source, requestId="revise",
           edits=[dict(key="word", set=dict(text="新词"))])
    return p.request("checkout", target=keys["ep"]), p.request("checkout", target=board["id"]), shots


def layout(p, tmp):
    ep, board, shots = seed(p, 4)
    bid = board["data"]["object"]["id"]
    ids = board["data"]["object"]["children"]
    revised = [shots[3], shots[1], shots[2], dict(shots[0], action="灯灭", duration=4)]
    addition = dict(key="new", action="开门", duration=2, audio=[dict(text="新词", speaker="甲")],
                    links=[dict(kind="audio", cue=0, target="word")])
    insert = dict(scene="room", before="m1", shots=[addition])
    for n, value in enumerate((revised[:-1], [*revised[:-1], revised[1]], [*revised[:-1], addition])):
        try:
            rebind.request(p.request, ep, board, value, f"bad{n}")
        except ValueError as err:
            assert "保留全部原镜头" in str(err)
        else:
            raise AssertionError("omitted or added a shot implicitly")
    for name, obj in [("ep", ep), ("board", board), ("revised", revised), ("insert", insert)]:
        dump(tmp/name, obj)
    command = [sys.executable, "-B", PREPARE.with_name("rebind.py"), p.path, tmp/"ep",
               tmp/"board", tmp/"revised", tmp/"request", "--request-id", "combined",
               "--insert", tmp/"insert", "--candidate", "--target-ms", "16000", "--shot-trial-ms", "new", "2500"]
    preview = subprocess.run(command, env=dict(ENV, STUDIO_SESSION=p.key), capture_output=True, check=True)
    timing = json.loads(preview.stdout.decode())["timing"]
    assert timing["durationMs"] == 15000 and timing["differenceMs"] == -1000
    inserted = timing["timeline"][1]
    assert inserted["key"] == "new" and inserted["shotTrialDifferenceMs"] == 500
    req = read(tmp/"request")
    assert "shotTrialMs" not in json.dumps(req)
    assert req["order"] == [ids[3], ids[1], ids[2], ids[0]]
    assert len(req["edits"]) == 1 and req["edits"][0]["target"] == ids[0]
    assert req["boardBasis"] == board["data"]["basis"] and not req.get("confirm")
    direct = {k:v for k,v in req.items() if k != "asCandidate"}
    for order in [ids[1:], [ids[0]] * 4, [*ids[:3], ep["data"]["object"]["id"]]]:
        p.request("preview", **dict(direct, order=order), error="INVALID_REQUEST")
    p.request("preview", **dict(direct, boardBasis=dict(req["boardBasis"], editHead="fork")), error="INPUT_CHANGED")
    p.request("preview", **dict(direct, baseAt=1), error="INVALID_REQUEST")
    p.request("preview", **dict(direct, insert=dict(insert, before="m0")), error="INVALID_REFERENCE")
    p.request("preview", **dict(direct, mode="edit"), error="INVALID_REQUEST")
    p.request("submit", **direct, error="INVALID_REQUEST")
    plan = p.call("preview", **direct)
    moves = plan["plan"]["orderChanges"]
    assert moves[0]["fromScene"] == "yard" and moves[0]["toScene"] == "room"
    assert moves[1]["from"] == 1 and moves[1]["to"] == 5
    assert plan["summary"]["shotsMoved"] == 2 and plan["summary"]["shotsCreated"] == 1
    assert plan["plan"]["contentChanged"] and plan["plan"]["inserted"][0]["number"] == 2
    cid = p.call("submit", **req)["candidate"]
    assert not p.call("proposal", target=cid)["stale"]
    assert p.call("checkout", target=bid)["product"] == board["data"]["product"]
    adopted = dict(candidate=cid, requestId="confirm", confirm=True)
    result = p.call("adopt", **adopted)
    assert p.call("adopt", **adopted) == result
    assert result["summary"]["objectCount"] == 3 and result["summary"]["shotsChanged"] == 1
    after = p.call("checkout", target=bid)
    assert after["object"]["children"] == [ids[3], result["inserted"][0]["id"], ids[1], ids[2], ids[0]]
    assert [s["shots"] for s in after["product"]["scenes"]] == [[revised[0], addition, revised[1]], revised[2:]]
    assert p.call("checkout", target=bid, at=board["commit"]) == board["data"]
    assert p.call("read", target=ids[3])["object"]["version"] == 1
    p.request("submit", **dict(direct, requestId="again", confirm=True), error="INPUT_CHANGED")
    assert p.call("check")["verified"]


def many(p, tmp):
    ep, board, shots = seed(p, 1001)
    bid = board["data"]["object"]["id"]
    for count, pages in [(999,[999]), (1000,[1000]), (1001,[1000,1])]:
        calls = []

        def tracked(op, **kwargs):
            if op == "locate":
                assert kwargs["basis"] == board["data"]["basis"]
                calls.append(len(kwargs["keys"]))
            return p.request(op, **kwargs)

        revised = [dict(s, duration=4) if i < count else s for i,s in enumerate(shots)]
        req = rebind.request(tracked, ep, board, revised, "many")
        assert calls == pages and len(req["edits"]) == count
    assert p.call("preview", **req)["summary"]["shotsChanged"] == 1001
    start = p.call("brief")["through"]
    saved = p.call("submit", **dict(req, confirm=True))
    assert saved["summary"]["shotsChanged"] == 1001
    assert p.call("brief")["through"] == start+1
    board = p.request("checkout", target=bid)
    assert rebind.episode_timing.board_shots(board["data"]["product"]) == revised
    calls = []

    def interrupted(op, **kwargs):
        reply = p.request(op, **kwargs)
        if op == "locate":
            calls.append(len(kwargs["keys"]))
            if len(calls) == 1:
                p.call("submit", mode="edit", requestId="other", basis=board["data"]["basis"],
                       edits=[dict(key="m0", set=dict(duration=9))])
        return reply

    try:
        rebind.request(interrupted, ep, board, shots, "interrupted")
    except RuntimeError as err:
        assert "INPUT_CHANGED" in str(err)
    else:
        raise AssertionError("a second page used a stale board")
    assert calls == [1000] and p.call("brief")["through"] == start+2
    assert p.call("check")["verified"]


if __name__ == "__main__":
    for case in (layout, many):
        with TemporaryDirectory() as folder:
            root = Path(folder)
            project = Project(root/"new")
            project.call("init", title="结构验证")
            with project.lock("agent/rebind"):
                case(project, root)
            print(case.__name__, "passed", flush=True)
