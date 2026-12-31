"""Failure, recovery and creative-fidelity checks for the episode manager."""
from copy import deepcopy
from pathlib import Path
import tempfile

from agent_workflow import Project, compact, dump, note, read, run, workflow

CFG = "workspace/创作配置.json"
PLAN = "workspace/分集规划.md"
NOTE = "workspace/人物.md"
FIRST = "workspace/drafts/剧本/01.json"


def sample(i):
    blocks = [
        dict(kind="action", text=" 窗台上一颗珠子。 \n雨水滑落。", extra={"道具": ["珠", "杯"]}),
        dict(kind="dialogue", speaker="甲", text="“你听见了？”", delivery="电话", tone="压低", **{"from": ["p1", "p4"]}),
        dict(kind="sound", text="咔嗒", delivery="门外", **{"from": ["p2"]}),
        dict(kind="subtitle", text="凌晨 02:01"),
        dict(kind="narration", text="还剩一秒。", speaker="乙", tone="迟疑"),
        dict(kind="transition", text="切黑 🌧️"),
    ]
    for j, block in enumerate(blocks):
        block["key"] = f"b{i}_{j}"
    return dict(key=f"e{i}", title=f"剧本{i}", summary="手里只剩一颗。", extra={"提示": 0.25},
                scenes=[dict(key=f"s{i}", location="站台", time="深夜", setting="外", cast=["甲", "乙"],
                             extra={"天气": "小雨"}, blocks=blocks)])


def setup(p, tmp):
    note(p, CFG, compact({"风格": "原配置" + "长" * 10000 + "配置末尾"}), "cfg")
    page = lambda k: dict(key=f"p{k}", text=f"段{k} 🪟\n下一行", extra={"页": k})
    novel = dict(format="novel/1", title="雨", extra={"序": 1}, chapters=[
        dict(key="c1", title="上", paragraphs=[page(1), page(2)]),
        dict(key="c2", title="下", extra={"页码": "二"}, paragraphs=[page(3), page(4)])])
    root = p.call("import", product=novel, requestId="book")
    book = p.request("checkout", target=root["id"])
    dump(tmp/"book", book)
    note(p, PLAN, "# 计划\n第一行\n第二行\n第三行", "plan")
    note(p, NOTE, "乙还没下车", "note")
    return book


def fault(p, card, ep, stage, marker):
    def intercept(op, **args):
        reply = p.request(op, **args)
        if stage == "preview" and op == stage:
            reply["data"]["plan"]["written"][0]["after"]["refs"][0]["at"] += 1
        if stage == "read" and op == stage and args["target"] == FIRST:
            # A same-length one-character substitution must also fail.
            fields = reply["data"]["object"]["fields"]
            fields["text"] = fields["text"].replace("咔嗒", "咔哒")
        if stage == "current" and op == "read" and args["target"] == FIRST and args.get("at") is None:
            reply["data"]["hash"] = "current-differs"
        return reply

    try:
        workflow.save(intercept, card, ep, "one")
    except ValueError as exc:
        assert marker in str(exc), exc
    else:
        raise AssertionError("accepted corrupted " + stage)


def cases(p, tmp):
    book = setup(p, tmp)
    options = ["--paragraphs", "1-2,4", "--note", NOTE]

    def context(n, out, *args, error=None):
        return run(p, "context", tmp/"book", n, *options, "--plan-lines", n+1, n+1,
                   "--out", out, *args, error=error)

    first, draft, proof = tmp/"first", tmp/"draft", tmp/"verified"
    alias = tmp/"alias"
    alias.symlink_to(p.path/"studio", target_is_directory=True)
    context(1, alias/".."/"unsafe", error="作品中")
    context(1, tmp/"book", error="另选新文件")
    fake = deepcopy(book)
    fake["data"]["product"]["chapters"][0]["paragraphs"][0]["text"] = "篡改"
    dump(tmp/"fake", fake)
    run(p, "context", tmp/"fake", 1, "--chapters", "1", "--out", first, error="原件不符")
    run(p, "context", tmp/"book", 1, "--chapters", "", "--out", first, error="范围")
    context(2, first, error="上集")
    text = context(1, first)
    assert "配置末尾" in text and "第一行" in text and "第二行" not in text and "乙还没下车" in text
    assert "段3" not in text and '段4 🪟\n下一行 {"页":4}' in text and '{"页码":"二"}' in text
    assert "STUDIO_SESSION" not in first.read_text() and p.key not in first.read_text()
    before = p.request("brief")["commit"]
    save = ["save", first, draft, "--request-id", "one"]
    draft.write_text('{"key":"a","key":"b"}')
    run(p, *save, error="重复字段")
    for change, err in [({"from": ["p3"]}, "超出选区"), ({"extra": "错"}, "extra"),
                        ({"speaker": 3}, "speaker"), ({"tone": " "}, "tone"), ({"from": [1]}, "短名")]:
        bad = sample(1)
        bad["scenes"][0]["blocks"][0].update(change)
        dump(draft, bad)
        run(p, *save, error=err)
    ep = sample(1)
    dump(draft, ep)
    run(p, *save, "--chars-per-second", "4", error="--chars-per-second")
    run(Project(p.path), *save, error="PROJECT_LOCKED")
    run(p, *save, "--out", p.path/"bad", error="作品中")
    damaged = read(first)
    damaged["spec"]["paragraphs"] = "1-4"
    dump(tmp/"damaged", damaged)
    run(p, "save", tmp/"damaged", draft, "--request-id", "one", error="依据或选区变化")
    fault(p, read(first), ep, "preview", "预览内容")
    assert p.request("brief")["commit"] == before
    fault(p, read(first), ep, "read", "回读与本次请求不符")
    fault(p, read(first), ep, "current", "核对现行稿")
    assert p.request("brief")["commit"] == before+1
    restored = run(p, *save, "--out", proof)
    assert "已核回执" in restored and p.request("brief")["commit"] == before+1
    for s in ("【音效】〔门外〕", "【字幕】", "【旁白】乙（迟疑）", "【转场】", "△", "甲〔电话〕（压低）",
              "手里只剩一颗。", "小雨", '"提示":0.25', "道具", " 窗台上一颗珠子。 \n雨水滑落。", "🌧️"):
        assert s in restored, s
    assert "b1_1" not in restored and "p1" not in restored
    assert "[b1_1←p1,p4]" in run(p, "read", "--number", 1, "--keys")
    run(p, "read", "--number", 1, "--board", "none", error="--target")
    # The target now belongs to the saved draft. A replay must match that draft.
    run(p, *save, "--target-ms", 4000, error="回读与本次请求不符")
    timed = run(p, "read", "--number", 1, "--target-ms", 4000)
    assert "对白 4 字，旁白 4 字，目标 4000 毫秒" in timed and "估读" not in timed
    assert run(Project(p.path), "read", "--number", 1).split("\n", 1)[1] == restored.split("\n", 1)[1]
    run(p, *save, "--out", proof, error="已存在")
    dump(draft, dict(ep, title="异稿"))
    run(p, *save, error="回读与本次请求不符")
    run(p, "save", first, draft, "--request-id", "different", error="NOT_FOUND")
    assert p.request("brief")["commit"] == before+1

    seen = ["--seen", proof]
    second = tmp/"second"
    cold = context(2, tmp/"cold")
    warm = context(2, second, *seen)
    assert "乙还没下车" in cold and "原配置" in cold and "上集 剧本1" in cold and "切黑 🌧️" in cold
    assert "站台 深夜 外 甲、乙" in cold and "手里只剩一颗。" in cold and "咔嗒" not in cold
    assert "乙还没下车" not in warm and "配置" not in warm and "上集" not in warm and "第二行" in warm
    dump(draft, sample(2))
    save = ["save", second, draft, "--request-id", "two"]
    note(p, CFG, compact({"风格": "新配置"}), "change", 1)
    run(p, *save, error="依据或选区变化")
    note(p, NOTE, "乙已经下车", "change-note", 1)
    note(p, PLAN, "# 新计划\n1\n2\n3", "change-plan", 1)
    text = context(2, tmp/"changed", *seen)
    assert "新配置" in text and "乙已经下车" in text and "规划已更新" in text
    pending = p.path/NOTE
    old = pending.read_bytes()
    pending.write_bytes(old + b" \n")
    context(2, tmp/"blocked", *seen, error="核对内部笔记")
    pending.write_bytes(old)
    pending = p.path/FIRST
    old = pending.read_bytes()
    pending.write_bytes(old + b"\n")
    context(2, tmp/"blocked", *seen, error="上集")
    assert "pending" in run(p, "read", "--number", 1)
    assert pending.read_bytes() == old + b"\n"
    pending.write_bytes(old)
    body = read(first)["spec"]
    assert body["basis"] == book["data"]["basis"]
    doc = p.call("read", target=FIRST)["object"]
    note(p, FIRST, doc["fields"]["text"].replace("切黑", "淡出"), "edit", 1)
    run(p, "save", tmp/"changed", draft, "--request-id", "two", error="依据或选区变化")
    assert "淡出" in context(2, tmp/"edited", *seen)
    assemble = ["assemble", tmp/"book", "--count", 2, "--title", "整稿", "--record", "workspace/整稿.md",
                "--out", tmp/"bundle"]
    run(p, *assemble, error="NOT_FOUND")
    dump(draft, dict(sample(2), key="e1"))
    conflict = run(p, "save", tmp/"edited", draft, "--request-id", "two", error="重复 key")
    assert FIRST in conflict and "02.json" in conflict
    assert p.call("handoff")["draftProgress"]["saved"]==1
    dump(draft, sample(2))
    run(p, "save", tmp/"edited", draft, "--request-id", "two")
    run(p, *assemble, error="汇总前请核对依据")
    assert not (tmp/"bundle").exists()
    # An explicitly selected note may itself rely on another private note.
    other = "workspace/判断.md"
    p.call("submit", mode="edit", requestId="decision", edits=[dict(target=other, base=0, set=dict(text="提前出现"),
           refs=[dict(kind="uses", target=NOTE, version=2)])])
    run(p, "context", tmp/"book", 3, "--chapters", 1, "--note", other, "--out", tmp/"linked")
    assert NOTE in {item["target"] for item in read(tmp/"linked")["requires"]}
    note(p, NOTE, "改为在站台等候", "new-place", 2)
    run(p, "context", tmp/"book", 3, "--chapters", 1, "--note", other, "--out", tmp/"stale-note", error="引用")
    p.call("submit", requestId="novel-change", mode="edit", basis=book["data"]["basis"],
           edits=[dict(key="p4", set=dict(text="改动"))])
    context(3, tmp/"stale", error="INPUT_CHANGED")
    assert "取材有变化" in run(p, "read", "--number", 1)
    assert p.call("check")["verified"]


if __name__ == "__main__":
    split = sample(3)
    left, right, last = (deepcopy(split["scenes"][0]) for _ in range(3))
    left["blocks"], right["blocks"], last["blocks"] = left["blocks"][:-2], right["blocks"][-2:-1], last["blocks"][-1:]
    right.update(key="s3_2", location="车里")
    last.update(key="s3_3", location="路口")
    split["scenes"] = [left, right, last]
    ending = workflow.render(split, ending=True)
    assert "站台" not in ending and "车里" in ending and "路口" in ending and "切黑" in ending
    with tempfile.TemporaryDirectory(prefix="studio-guard-") as folder:
        tmp = Path(folder)
        p = Project(tmp/"project")
        p.call("init", title="异常与恢复")
        with p.lock("agent/test"):
            cases(p, tmp)
    print("选区、长配置、内容保真、同长度差异、幂等恢复、外部手改、失效依据与整稿校验通过")
