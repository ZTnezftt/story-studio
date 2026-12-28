"""Real CLI, 60 synthetic episodes. No model, real project or tokenizer required."""
import argparse
from collections import defaultdict
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from docdb_common import ENV, PREPARE, STUDIO
from agent_io import compact

sys.path.insert(0, str(PREPARE.parent))
import prepare


LINES = ["雨水打在玻璃窗上，老钟又慢了三分钟。", "她从抽屉里找出一张折痕发白的旧车票。",
         "桌边那个人把门带上，走廊里顿时静了下来。", "这张收据到底是你写的，还是他写的？",
         "他停了一会儿，把柜台上的钥匙推过去。"]


def episode(i):
    scenes = []
    count = 10 + (i <= 21)
    start = (i - 1) * 10 + min(21, i - 1)
    for j, block_range in enumerate(([range(5), range(5, count)] if i <= 18 else [range(count)]), 1):
        blocks = []
        for k in block_range:
            block = dict(key=f"b{i}_{j}_{k+1}", kind="action", text=LINES[k % 5])
            if k % 2:
                block.update(kind="dialogue", speaker="角色甲" if k % 4 == 1 else "角色乙")
                block["from"] = [f"p{start+k+1}"]
            if k == 1:
                block["tone"] = "低声"
            if k == 7:
                block["delivery"] = "录音"
            blocks.append(block)
        scenes.append(dict(key=f"s{i}_{j}", time="夜", setting="内景", location="商店门口",
                           cast=["角色甲", "角色乙"], blocks=blocks))
    return dict(key=f"e{i}", title=f"第{i:02}集 车票上的号码", scenes=scenes)


def measure(stream, batch):
    session = None
    samples = defaultdict(list)

    def call(op, **fields):
        req = dict(fields, op=op)
        if session:
            req["session"] = session
        stream.stdin.write(compact(req) + "\n")
        stream.stdin.flush()
        result = json.loads(stream.stdout.readline())
        assert result["ok"], (op, result.get("error"))
        return result

    def pair(group, op, **args):
        full = call(op, **args)
        short = call(op, view="compact", **args)
        assert full["commit"] == short["commit"]
        samples[group + ".full"].append(compact(full))
        samples[group + ".compact"].append(compact(short))
        return full, short

    def note(path, text, request_id):
        args = dict(mode="edit", requestId=request_id, edits=[dict(target=path, base=0, set=dict(text=text))])
        call("preview", **args)
        call("submit", **args)
        assert call("read", target=path)["data"]["object"]["fields"]["text"] == text

    call("init", title="测试样本")
    session = call("lock", actor="agent/bench", ttl=900)["data"]["session"]
    try:
        if not batch:
            note("workspace/创作配置.json", compact({"集数": 60}), "config")
        chapters = [dict(key=f"c{i+1}", title=f"第{i+1}章", paragraphs=[
            dict(key=f"p{k}", text=LINES[k % 5]) for k in range(i*635//11+1, (i+1)*635//11+1)
        ]) for i in range(11)]
        imported, _ = pair("receipts", "import", product=dict(format="novel/1", title="测试样本", chapters=chapters),
                           requestId="novel")
        book, short_book = pair("book", "checkout", target=imported["data"]["id"])
        for chapter in short_book["data"]["content"]["chapters"]:
            chapter["paragraphs"] = [dict(key=key, text=text, **(meta[0] if meta else {}))
                                     for key, text, *meta in chapter["paragraphs"]]
        assert short_book["data"]["content"] == book["data"]["product"]
        plan = "# 分集规划\n" + "\n".join(f"第{i:02}集 核对第{i}组。" for i in range(1, 61))
        if not batch:
            note("workspace/分集规划.md", plan, "plan")
        episodes = []
        for i in range(1, 61):
            ep = episode(i)
            if not batch:
                args, report = prepare.draft_request(book, ep, i, f"draft-{i}", "1-11", None, "novel-to-screenplay")
                pair("drafts", "preview", **args)
                saved, _ = pair("drafts", "submit", **args)
                read, short = pair("drafts", "read", target=report["target"], at=saved["commit"])
                ep = json.loads(read["data"]["object"]["fields"]["text"])["episode"]
                assert short["data"]["episode"] == ep
            episodes.append(ep)
        records = [dict(path="workspace/分集规划.md", text=plan, outputs=[f"e{i}" for i in range(1, 61)])]
        records += [dict(path=f"workspace/设计{i}.md", text="核对依据。") for i in range(3)]
        package, _ = prepare.prepare(book, dict(title="测试样本", episodes=episodes, records=records if batch else []))
        args = dict(mode="create", basis=book["data"]["basis"], requestId="full", **package)
        _, preview = pair("receipts", "preview", **args)
        assert "id" not in preview["data"]["plan"] and preview["data"]["plan"]["count"] == 760
        saved, short = pair("receipts", "submit", **args)
        assert "keys" not in short["data"] and len(saved["data"]["keys"]) == 759
        assert call("receipt", requestId="full")["data"]["record"] == saved
        assert saved["commit"] == (2 if batch else 64)
        assert preview["data"]["plan"].get("records") == saved["data"].get("records") == short["data"].get("records")
        assert len(saved["data"].get("records", [])) == (4 if batch else 0)
        call("unlock")
        session = None
        check = call("check")["data"]
        assert check["objects"] == (1411 if batch else 1469)
        for op in ("brief", "status", "project-diff", "impact"):
            samples["handoff.full"].append(compact(call(op, workspace="both")))
        brief = call("handoff", limit=1)
        assert brief["data"]["diff"]["objectCount"] == check["objects"]
        samples["handoff.compact"].append(compact(brief))
        _, summary = pair("plan", "read", target="workspace/分集规划.md")
        assert summary["data"]["text"] == plan
        full_catalog = call("catalog", parent=saved["data"]["id"], limit=60)
        small_catalog = call("catalog", parent=saved["data"]["id"], limit=60, fields=["key", "title"])
        assert small_catalog["data"]["items"] == [dict(key=ep["key"], title=ep["title"]) for ep in episodes]
        assert full_catalog["data"]["at"] == small_catalog["data"]["at"]
        samples["catalog.full"].append(compact(full_catalog))
        samples["catalog.compact"].append(compact(small_catalog))
        for i in range(1, 61):
            full, short = pair("episodes", "checkout", target=saved["data"]["keys"][f"e{i}"])
            original = full["data"]["product"]["episodes"][0]
            reduced = short["data"]["content"]["episodes"][0]
            assert original["key"] == reduced["key"] == f"e{i}"
            for scene in reduced["scenes"]:
                scene["blocks"] = [dict(key=k, kind=t, text=v, **(meta[0] if meta else {}))
                                   for k, t, v, *meta in scene["blocks"]]
            assert reduced == original and short["data"]["content"] == full["data"]["product"]
        args = dict(workspace="both", after=0)
        count = 0
        while True:
            full, short = pair("changes", "changes", **args)
            restored = []
            for group in short["data"]["groups"]:
                restored.extend(dict(group, **row) for row in group.pop("items"))
            assert restored == full["data"]["items"]
            count += len(restored)
            if "next" not in full["data"]:
                break
            args = full["data"]["next"]
            args.pop("op")
        assert count == check["objects"]
        return samples
    finally:
        if session:
            call("unlock")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--batch", action="store_true", help="two-save baseline without per-episode drafts")
    parser.add_argument("--samples", type=Path, help="new file for offline tokenizer measurements")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="studio-scale-") as folder:
        with subprocess.Popen([STUDIO, Path(folder)/"project"], env=ENV, text=True,
                              stdin=subprocess.PIPE, stdout=subprocess.PIPE) as stream:
            samples = measure(stream, args.batch)
            stream.stdin.close()
            assert stream.wait(timeout=30) == 0
    for name, strings in samples.items():
        if name.endswith(".full"):
            group = name.split(".")[0]
            a, b = sum(map(len, strings)), sum(map(len, samples[group+".compact"]))
            print(group, a, "→", b, f"({1-b/a:.1%} fewer characters)")
            assert b < a
    if args.samples:
        with args.samples.open("x", encoding="utf8") as f:
            json.dump(samples, f, ensure_ascii=False)
