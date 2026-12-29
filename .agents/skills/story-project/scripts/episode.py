"""StoryStudio manager's single-episode workflow. All project I/O goes through bin/studio."""
import argparse
from contextlib import contextmanager
from decimal import Decimal
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

import episode_timing
import prepare
from prepare import require

STUDIO = Path(__file__).resolve().parents[4] / "bin/studio"
SKILL = "novel-to-screenplay"


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False)


def decode(raw):
    def unique(pairs):
        obj = dict(pairs)
        require(len(obj) == len(pairs), "JSON 有重复字段")
        return obj

    def number(token):
        x = float(token)
        require(Decimal(token).is_finite() and Decimal(str(x)) == Decimal(token), "JSON 数字无法无损转换")
        return x

    return json.loads(raw, object_pairs_hook=unique, parse_float=number, parse_constant=number)


def load(path):
    return decode(path.read_bytes())


def digest(value):
    data = json.dumps(value, sort_keys=True, ensure_ascii=False, allow_nan=False)
    return hashlib.sha256(data.encode()).hexdigest()


def output_path(project, dest):
    # Resolve symlinks before "..", including paths via aliases of the project.
    parent = dest.parent.resolve(strict=True)
    require(dest.name not in ("", ".", "..") and parent.is_dir(), "请使用已有私有临时目录下的新文件")
    require(not any(p.samefile(project) for p in (parent, *parent.parents)), "输出文件不能放在作品中")
    path = parent / dest.name
    require(not os.path.lexists(path), "输出文件已存在，请另选新文件路径")
    return path


def write_new(path, value):
    data = (encode(value) + "\n").encode()
    with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as out:
        out.write(data)


@contextmanager
def studio(project):
    # Keep full receipts on a local pipe. An external writer never needs this
    # process, the checkout receipt, or the manager's STUDIO_SESSION.
    with subprocess.Popen([STUDIO, project], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as cli:
        def call(op, **args):
            cli.stdin.write((encode(dict(op=op, **args)) + "\n").encode())
            cli.stdin.flush()
            line = cli.stdout.readline()
            require(line, "未收到 CLI 回执，若在提交请先查 receipt")
            reply = decode(line)
            require(reply.get("ok") is True, f"{op} {encode(reply.get('error'))}")
            require(not reply.get("warning"), f"{op} @{reply.get('commit')} {reply.get('warning')}")
            return reply

        yield call
        cli.stdin.close()
        require(cli.wait() == 0, "CLI 异常退出，请先核对回执")


def draft_path(n):
    require(type(n) is int and n > 0, "需要正集号")
    return f"workspace/drafts/剧本/{n:02}.json"


def check_current_source(call, book):
    # locate checks the complete tree before resolving any individual key.
    data = book["data"]
    key = data["product"]["chapters"][0]["key"]
    call("locate", basis=data["basis"], keys=[key])


def original(call, basis, supplied):
    # Validate the manager's file against the historical checkout, then ask
    # Studio to check the entire source tree for version-only and disk edits.
    book = call("checkout", target=basis["target"], at=basis["at"])
    data = book["data"]
    require(data["basis"] == basis and data["object"]["kind"] == "novel", "小说检出依据与项目不符")
    if supplied is not None:
        require(supplied.get("ok") is True and all(digest(data[k]) == digest(supplied["data"][k])
                for k in ("basis", "product", "hash", "object")), "本地检出与库内原件不符，请重新检出")
    check_current_source(call, book)
    return book


def detail(obj, keys):
    prefix = ""
    if keys:
        links = "←" + ",".join(obj["from"]) if obj.get("from") else ""
        prefix = f"[{obj['key']}{links}] "
    extra = " " + encode(obj["extra"]) if "extra" in obj else ""
    return prefix, extra


def line(block, keys=False, draft=False):
    label = {"action": "△", "dialogue": "", "narration": "【旁白】", "sound": "【音效】",
             "subtitle": "【字幕】", "transition": "【转场】"}[block["kind"]]
    pre, extra = detail(block, keys)
    if draft and not block.get("from"):
        pre += "+"
    who = block.get("speaker", "")
    if "delivery" in block:
        who += "〔" + block["delivery"] + "〕"
    if "tone" in block:
        who += "（" + block["tone"] + "）"
    return pre + label + who + ("　" if who else "") + block["text"] + extra


def render(ep, keys=False, draft=True, ending=False):
    prepare.validate_episode(ep)
    pre, extra = detail(ep, keys)
    rows = [pre + ep["title"] + extra]
    if "summary" in ep:
        rows.append(ep["summary"])
    skip = max(0, sum(len(s["blocks"]) for s in ep["scenes"]) - 2) if ending else 0
    for i, scene in enumerate(ep["scenes"], 1):
        blocks = scene["blocks"][skip:]
        skip = max(0, skip - len(scene["blocks"]))
        if not blocks:
            continue
        pre, extra = detail(scene, keys)
        rows.append(f"{pre}{i} {scene['location']} {scene['time']} {scene['setting']} "
                    + "、".join(scene["cast"]) + extra)
        rows.extend(line(block, keys, draft) for block in blocks)
    return "\n".join(rows)


def excerpt(raw):
    rows = [raw["title"] + detail(raw, False)[1]]
    for c in raw["chapters"]:
        rows.append(f"[{c['key']}] {c.get('title', '')}" + detail(c, False)[1])
        for p in c["paragraphs"]:
            rows.append(p["key"] + " " + p["text"] + detail(p, False)[1])
    return "\n".join(rows)


def read_note(call, path, at=None):
    result = call("read", target=path, at=at)
    data = result["data"]
    obj = data["object"]
    through = result["commit"] if at is None else at
    require(obj["kind"] == "note" and obj["id"] == path and obj["commit"] <= through and data["hash"],
            f"{path} 回读对象不符")
    return data


def pin(data):
    obj = data["object"]
    return dict(target=obj["id"], version=obj["version"], hash=data["hash"])


def references(book):
    root = book["data"]["object"]
    return [dict(kind="about", target=root["id"], version=root["version"], at=root["commit"])]


def draft(data, book, n):
    obj = data["object"]
    payload = decode(obj["fields"]["text"])
    require(set(payload) == {"basis", "selection", "episode"} and payload["basis"] == book["data"]["basis"]
            and references(book)[0] in obj.get("refs", []), f"第{n}集的原始依据或引用不符，请核对原检出")
    region = payload["selection"]
    require(region == {"all": True} or set(region) in ({"chapters"}, {"paragraphs"}) and
            all(isinstance(v, str) and v for v in region.values()), f"第{n}集选区不符")
    ep = payload["episode"]
    prepare.draft_request(book, ep, n, "check", region.get("chapters"), region.get("paragraphs"), SKILL)
    return ep


def alerts(ctx):
    rows = []
    for k, label in (("pendingCount", "待同步"), ("diagnosticCount", "诊断"), ("openCount", "全库候选")):
        if ctx[k]:
            rows.append(label + str(ctx[k]))
    for k, total in (("candidates", "relatedOpenCount"), ("humanChanges", "humanChangeCount"),
                     ("notes", "noteCount")):
        if ctx[total]:
            rows.append(f"{k} {len(ctx[k])}/{ctx[total]} " + encode(ctx[k]))
    return rows


def inputs(call, book, spec):
    n = spec["number"]
    target = draft_path(n)
    ctx = call("episode-context", number=n, after=spec["after"], planLines=spec["lines"],
               config=spec["config"], plan=spec["plan"], textLimit=10000, limit=100)["data"]
    require(ctx["project"] == book["data"]["basis"]["project"] and ctx["current"]["id"] == target,
            "项目或草稿目标不符")
    require(not ctx["diagnosticCount"] and not ctx["current"].get("pending"), "请先查 status 核对诊断或未同步草稿")
    notes, pins = {}, {}

    def material(path):
        data = read_note(call, path, ctx["at"])
        pins[path] = pin(data)
        # A decision can itself cite a pinned workspace note. Never silently
        # reuse it after that citation has become stale or has a pending edit.
        for ref in data.get("referencedNotes", []):
            require(not ref.get("pending") and not ref.get("stale"),
                    f"{path} 的引用 {ref['path']} 有变化，请先核对原依据")
            pins[ref["path"]] = dict(target=ref["path"], version=ref["version"], hash=ref["hash"])
        return data

    for key in ("config", "plan"):
        row = ctx[key]
        require(not row.get("missing") and not row.get("pending"), f"{row['id']} 尚未保存或有外部修改")
        saved = material(row["id"])
        if row.get("truncated"):
            text = saved["object"]["fields"]["text"]
            if row.get("lines"):
                lo, hi = row["lines"]
                text = "\n".join(text.split("\n")[lo-1:hi])
            row["text"] = text
        require(row["text"].strip(), f"{row['id']} 所选内容为空")
    if spec["notes"]:
        pending = {x["path"] for x in call("status")["data"]["files"]} if ctx["pendingCount"] else set()
        for path in spec["notes"]:
            require(path.startswith("workspace/") and path not in pending, f"请核对内部笔记 {path}")
            notes[path] = material(path)
    prev = None
    if n > 1:
        p = ctx["previous"]
        require(not p.get("missing") and not p.get("pending"), "请先核对上集草稿与待同步文件")
        prev = material(draft_path(n-1))
        draft(prev, book, n-1)
    marks = dict(config=digest(ctx["config"]), plan=digest({k: ctx["plan"][k] for k in ("id", "version", "commit")}),
                 notes={k: v["hash"] for k, v in notes.items()}, previous=prev and prev["hash"])
    # Bind the range, full plan excerpt and relevant decisions, not unrelated saves.
    card = dict(spec=spec, requires=list(pins.values()),
                guard=digest([spec, pins, marks, ctx["plan"], ctx["notes"], ctx["candidates"]]))
    return ctx, notes, prev, marks, card


def context(call, supplied, spec, seen=None):
    require(bool(spec["chapters"]) != bool(spec["paragraphs"]), "请指定有效的章节或段落范围")
    book = original(call, spec["basis"], supplied)
    selected = prepare.extract(book, spec["chapters"], spec["paragraphs"], SKILL)
    ctx, notes, prev, marks, card = inputs(call, book, spec)
    n = spec["number"]
    require(ctx["current"].get("missing"), f"第{n}集已有稿，请 read 后按版本修订")
    # Reuse is explicit and only for the preceding verified read in this conversation.
    known = {}
    if (seen and prev and seen.get("basis") == spec["basis"] and seen.get("number") == n-1
            and seen.get("hash") == prev["hash"] and seen.get("commit") == prev["object"]["commit"]):
        known = seen["marks"]
    rows = [f"第{n}集 @{ctx['at']}", *alerts(ctx)]
    if known.get("config") != marks["config"]:
        rows.append("配置 " + ctx["config"]["text"])
    if prev and not known:
        ep = decode(prev["object"]["fields"]["text"])["episode"]
        rows.append("上集 " + render(ep, ending=True))
    for path, data in notes.items():
        if known.get("notes", {}).get(path) != data["hash"]:
            rows.append(path + " " + data["object"]["fields"]["text"])
    if known and known["plan"] != marks["plan"]:
        rows.append("规划已更新，请复核行号和跨集约束")
    rows.append("规划 " + ctx["plan"]["text"])
    rows.append(excerpt(selected))
    return "\n".join(rows), card


def verify_row(row, path):
    require(row["id"] == path and row["version"] == 1 and type(row["protected"]) is bool and not row.get("warning"),
            f"{path} 写入目标、版本或保护状态异常 {row.get('warning', '')}")


def save(call, card, ep, request_id, keys=False, timing=None):
    spec = card["spec"]
    n = spec["number"]
    book = original(call, spec["basis"], None)
    req, report = prepare.draft_request(book, ep, n, request_id, spec["chapters"], spec["paragraphs"], SKILL, timing)
    path = report["target"]
    expected = req["edits"][0]["set"]["text"]
    refs = references(book)
    ctx, _, _, marks, checked = inputs(call, book, spec)
    require(checked == card, "创作依据或选区变化，请重新加载本集上下文并核对差异")
    req["requires"] = checked["requires"]
    replay = not ctx["current"].get("missing")
    if replay:
        # Never retry an edit on an existing target. Only an exact, still-current
        # read of the original receipt can recover a previously successful save.
        result = call("receipt", requestId=request_id)["data"]["record"]
    else:
        plan = call("preview", **req)["data"]
        require(plan["preview"] is True and plan["changes"] == 1, "预览包含意外变更")
        row, = plan["plan"]["written"]
        verify_row(row, path)
        require(row["after"] == dict(text=expected, refs=refs) and row["before"] == dict(refs=None),
                "预览内容或引用不符，未提交")
        result = call("submit", **req)
        require(call("receipt", requestId=request_id)["data"]["record"] == result, "提交回执不符")
    commit = result["commit"]
    saved, = result["data"]["written"]
    verify_row(saved, path)
    require(replay or saved["protected"] == row["protected"], "保护状态变化")
    data = read_note(call, path, commit)
    obj = data["object"]
    require(obj["version"] == 1 and obj["commit"] == commit and obj["root"] == path
            and obj.get("protected", False) == saved["protected"] and obj["fields"] == {"text": expected}
            and obj.get("refs") == refs, f"{path} @{commit} 回读与本次请求不符")
    current, _, _, _, now = inputs(call, book, spec)
    live = current["current"]
    check_current_source(call, book)
    require(now == checked and live.get("version") == 1 and live.get("commit") == commit
            and not live.get("invalidBasis") and not live.get("invalidSources")
            and read_note(call, path) == data, f"{path} 或依据已变化，请核对现行稿")
    # Always render the persisted copy, never the draft file.
    parsed = decode(obj["fields"]["text"])
    require(digest(parsed["episode"]) == digest(ep), "单集回读不符")
    label = "已核回执" if replay else "已核"
    header = f"{label} {n} v1@{commit}" + (" 受保护" if saved["protected"] else "")
    if report["unlinkedBlocks"]:
        header += f" +无取材{len(report['unlinkedBlocks'])}"
    if timing and any(timing.values()):
        header += " " + episode_timing.summary(report["episodeStats"][0])
    proof = dict(basis=spec["basis"], number=n, commit=commit, hash=data["hash"], marks=marks)
    return header + "\n" + render(parsed["episode"], keys), proof


def review(call, number, target, keys, board=None, timing=None):
    require(board is None or (target and board.strip()), "--board 请配合 --target 指定已采用单集和分镜 ID")
    timing = timing or {}
    args = dict(target=target) if target else dict(number=number)
    ctx = call("episode-context", **args)["data"]
    cur = ctx["current"]
    require(not cur.get("missing"), "没有已保存的单集")
    if target:
        data = call("checkout", target=target, at=ctx["at"])["data"]
        ep, = data["product"]["episodes"]
    else:
        data = read_note(call, draft_path(number), ctx["at"])
        payload = decode(data["object"]["fields"]["text"])
        ep = payload["episode"]
    rows = [f"已保存 v{cur['version']}@{cur['commit']}", *alerts(ctx)]
    flags = {k: v for k, v in cur.items() if v is True}
    if flags:
        rows.append(encode(flags))
    if ctx["sourceCount"] > len(ctx["sources"]) or any(
            s.get("pending") or s.get("stale") or s.get("truncated") for s in ctx["sources"]):
        rows.append("取材有变化或未展开，请查 episode-context 和 impact")
    rows[0] += " 剧本 " + episode_timing.summary(episode_timing.estimate(ep, **timing))
    if target and not board:
        if ctx["boardCount"] == 1:
            board = ctx["boards"][0]["id"]
        elif ctx["boardCount"] > 1:
            rows.append(f"有 {ctx['boardCount']} 份分镜，请用 --board 指定复盘稿 " +
                        " ".join(row["id"] for row in ctx["boards"]))
    if board:
        selected = call("checkout", target=board, at=ctx["at"])["data"]
        obj = selected["object"]
        require(obj["kind"] == "storyboard" and obj["basis"]["target"] == target, "请提供本集的分镜 ID")
        # A saved board may still play a previous version of the script.
        basis = obj["basis"]
        source = ep
        if basis["snapshot"] != data["basis"]["snapshot"]:
            rows.append(f"分镜沿用旧依据 @{basis['at']}，按原对白复核")
            source, = call("checkout", target=target, at=basis["at"])["data"]["product"]["episodes"]
        stats = episode_timing.estimate(source, selected["product"]["shots"], **timing)
        rows.append(board + " " + episode_timing.summary(stats))
    rows.append(render(ep, keys, not target))
    return "\n".join(rows)


def assemble(call, supplied, count, title, record):
    """Build a package only. Keep the drafts pinned across preview, submit and candidate adoption."""
    require(count > 0 and title.strip(), "请指定总集数和剧名")
    book = original(call, supplied["data"]["basis"], supplied)
    status = call("status")
    require(not status["data"]["diagnostics"], "请核对项目诊断")
    pending = {f["path"] for f in status["data"]["files"]}
    episodes, uses = [], []
    for n in range(1, count+1):
        path = draft_path(n)
        require(path not in pending, f"{path} 有未同步修改")
        data = read_note(call, path, status["commit"])
        episodes.append(draft(data, book, n))
        uses.append(pin(data))
    note = dict(path=record, text=f"《{title}》按集号汇总第 1 至 {count} 集，所用内部草稿版本见引用。", uses=uses)
    package, report = prepare.prepare(book, dict(title=title, episodes=episodes, records=[note]), skill=SKILL)
    check = call("preview", mode="create", basis=book["data"]["basis"], **package)
    require(check["commit"] == status["commit"], "汇总期间项目已变动，请复核")
    summary = (f"{count}集 总块数{report['blocks']} 关联块{report['linkedBlocks']} "
               f"未关联{len(report['unlinkedBlocks'])} 引用边{report['sourceLinks']} 预览通过，尚未提交")
    return summary, package


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    commands = parser.add_subparsers(dest="command", required=True)
    c = commands.add_parser("context", help="按已检出原著、保存的配置和计划加载当前集")
    c.add_argument("book", type=Path)
    c.add_argument("number", type=int)
    choice = c.add_mutually_exclusive_group(required=True)
    choice.add_argument("--chapters")
    choice.add_argument("--paragraphs")
    c.add_argument("--plan-lines", type=int, nargs=2)
    c.add_argument("--config", default="workspace/创作配置.json")
    c.add_argument("--plan", default="workspace/分集规划.md")
    c.add_argument("--note", action="append", default=[])
    c.add_argument("--after", type=int, default=0)
    c.add_argument("--seen", type=Path, help="仅同一对话刚复盘过的上集 save 回执")
    c.add_argument("--out", type=Path, required=True)
    s = commands.add_parser("save", help="仅新建本集内部草稿，核对后回读")
    s.add_argument("context", type=Path)
    s.add_argument("episode", type=Path)
    s.add_argument("--request-id", required=True)
    s.add_argument("--out", type=Path, help="供下一集显式复用的核验回执")
    s.add_argument("--keys", action="store_true")
    episode_timing.options(s)
    r = commands.add_parser("read", help="复盘已保存的草稿或已采用单集")
    which = r.add_mutually_exclusive_group(required=True)
    which.add_argument("--number", type=int)
    which.add_argument("--target")
    r.add_argument("--keys", action="store_true")
    r.add_argument("--board", help="明确选用本集的一份分镜 ID")
    episode_timing.options(r)
    a = commands.add_parser("assemble", help="按集号组装并预览，不提交")
    a.add_argument("book", type=Path)
    a.add_argument("--count", type=int, required=True)
    a.add_argument("--title", required=True)
    a.add_argument("--record", required=True, help="新内部 Markdown 路径，用以绑定汇总所用的草稿版本")
    a.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    try:
        dest = output_path(args.project, args.out) if getattr(args, "out", None) else None
        with studio(args.project) as call:
            if args.command == "context":
                book = load(args.book)
                spec = dict(number=args.number, basis=book["data"]["basis"], chapters=args.chapters,
                            paragraphs=args.paragraphs, lines=args.plan_lines, after=args.after,
                            config=args.config, plan=args.plan, notes=args.note)
                text, value = context(call, book, spec, load(args.seen) if args.seen else None)
            elif args.command == "save":
                text, value = save(call, load(args.context), load(args.episode), args.request_id, args.keys,
                                   episode_timing.settings(args))
            elif args.command == "read":
                text = review(call, args.number, args.target, args.keys, args.board, episode_timing.settings(args))
            else:
                text, value = assemble(call, load(args.book), args.count, args.title, args.record)
        if dest:
            write_new(dest, value)
        print(text)
    except (ValueError, OSError, KeyError, TypeError, AttributeError, IndexError) as exc:
        print(f"{args.command} 失败　{exc}", file=sys.stderr)
        if args.command == "save":
            print(f"如提交结果不明，先查 receipt 请求号 {args.request_id}，核对后再继续。", file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
