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
    require(not os.path.lexists(path), f"输出文件已存在，请另选新文件路径，例如 {dest.name}.2。保存结果不明先查 receipt")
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


def checked_book(call, basis, supplied):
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
    if book is None:
        return []
    root = book["data"]["object"]
    return [dict(kind="about", target=root["id"], version=root["version"], at=root["commit"])]


def draft(data, book, n, call=None):
    obj = data["object"]
    payload = decode(obj["fields"]["text"])
    region = payload["selection"]
    ep = payload["episode"]
    require(isinstance(region, dict), f"第{n}集选区不符")
    if set(region) == {"original"} and region["original"] is True:
        require(set(payload) - {"planning"} == {"selection", "episode"} and not obj.get("refs"),
                f"第{n}集原创稿不能带小说依据或额外引用")
        prepare.draft_request(None, ep, n, "check", None, None)
        return ep
    # An original episode can follow an adaptation without a local checkout.
    # Only the preceding draft is checked against its own saved source.
    if book is None and call is not None:
        require(payload.get("basis"), f"第{n}集缺少原始依据或原创标记")
        book = checked_book(call, payload["basis"], None)
    require(book is not None, f"第{n}集有改编取材，汇总请提供原小说检出文件")
    require(set(payload) - {"planning"} == {"basis", "selection", "episode"} and payload["basis"] == book["data"]["basis"]
            and references(book)[0] in obj.get("refs", []), f"第{n}集的原始依据或引用不符，请核对原检出")
    require(region == {"all": True} or set(region) in ({"chapters"}, {"paragraphs"}) and
            all(isinstance(v, str) and v for v in region.values()), f"第{n}集选区不符")
    prepare.draft_request(book, ep, n, "check", region.get("chapters"), region.get("paragraphs"))
    return ep


def alerts(ctx, explicit=()):
    rows = []
    for k, label in (("pendingCount", "待同步"), ("diagnosticCount", "诊断"), ("openCount", "全库候选")):
        if ctx[k]:
            rows.append(label + str(ctx[k]))
    for k, total in (("candidates", "relatedOpenCount"), ("humanChanges", "humanChangeCount"),
                     ("notes", "noteCount")):
        if ctx[total]:
            sample = ctx[k][:8]
            if k == "notes":
                sample = [dict(item) for item in sample]
                for item in sample:
                    if item["id"] in explicit:
                        item.pop("text", None)
                    elif len(item.get("text", "")) > 120:
                        item.update(text=item["text"][:120], truncated=True)
                if any(item.get("truncated") for item in sample):
                    rows.append("相关笔记有摘录，请核对原文，内部笔记可用 --note 路径")
            rows.append(f"{k} {len(sample)}/{ctx[total]} " + encode(sample))
            if len(sample) < ctx[total]:
                rows.append(f"{k} 未列完，按 episode-context、changes 和 refs 核对")
    return rows


def inputs(call, book, spec):
    n = spec["number"]
    target = draft_path(n)
    ctx = call("episode-context", number=n, after=spec["after"], planLines=spec["lines"],
               config=spec["config"], plan=spec["plan"], textLimit=10000, limit=100)["data"]
    project = book["data"]["basis"]["project"] if book is not None else spec["project"]
    require(ctx["project"] == project and ctx["current"]["id"] == target,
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

    plan_refs = []
    for key in ("config", "plan"):
        row = ctx[key]
        require(not row.get("missing") and not row.get("pending"), f"{row['id']} 尚未保存或有外部修改")
        require(not row.get("issue"), row.get("issue"))
        saved = material(row["id"])
        if key == "plan":
            plan_refs = saved["object"].get("refs", [])
            require(not row.get("constraintsTruncated"),
                    "本集约束超过 10000 字，先核对完整规划，将长资料移到按需 --note 的笔记并精简范围")
        if row.get("truncated"):
            text = saved["object"]["fields"]["text"]
            if row.get("lines"):
                lo, hi = row["lines"]
                text = "\n".join(text.split("\n")[lo-1:hi])
            if key == "plan":
                text = "\n".join(s for s in text.split("\n") if not s.strip().startswith("@约束"))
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
        draft(prev, book, n-1, call)
    marks = dict(config=digest(ctx["config"]), plan=digest({k: ctx["plan"][k] for k in ("id", "version", "commit")}),
                 notes={k: v["hash"] for k, v in notes.items()}, previous=prev and prev["hash"])
    # Only numbered plans can be rechecked across unrelated section changes.
    # The actual write still pins the complete latest plan atomically.
    plan = ctx["plan"]
    scoped = plan.get("numbered", False)
    stable = {k: v for k, v in pins.items() if not scoped or k != spec["plan"]}
    section = [plan["text"], plan.get("constraints", []), plan_refs]
    # Revising this draft makes a prior assembly note's backlink stale.
    # Guard its actual version and content, not that derived flag.
    related = [{k: v for k, v in item.items() if k != "viaStale"} for item in ctx["notes"]]
    card = dict(spec=spec, requires=list(pins.values()), numbered=scoped,
                guard=digest([spec, stable, section, related, ctx["candidates"]]))
    return ctx, notes, prev, marks, card


def source_book(call, spec, supplied=None):
    if spec.get("original") is True:
        require(spec["basis"] is None and spec["chapters"] is None and spec["paragraphs"] is None,
                "原创集不能同时选择原文")
        return None
    require(bool(spec["chapters"]) != bool(spec["paragraphs"]), "请指定有效的章节或段落范围")
    return checked_book(call, spec["basis"], supplied)


def context(call, supplied, spec, seen=None):
    book = source_book(call, spec, supplied)
    if book is not None:
        selected = prepare.extract(book, spec["chapters"], spec["paragraphs"], expected="screenplay/1")
    ctx, notes, prev, marks, card = inputs(call, book, spec)
    n = spec["number"]
    rev = spec.get("revise")
    if rev is not None:
        require(rev > 0 and ctx["current"].get("version") == rev, "请先 read 核对要修订的草稿版本")
        current = read_note(call, draft_path(n), ctx["at"])
        prior = draft(current, book, n, call)
        old = decode(current["object"]["fields"]["text"]).get("planning", {})
        prior_notes = set(old.get("notes", []))
        kept = set(spec["notes"])
        dropped = set(spec.get("dropNotes", []))
        require(not kept & dropped and dropped <= prior_notes, "--drop-note 只用于本次不再采用的原稿笔记")
        missing = sorted(prior_notes-kept-dropped)
        require(not missing, "原稿笔记未核对，请用 --note 继续跟踪，确认不再使用时显式 --drop-note " + "、".join(missing))
        card["baseHash"] = current["hash"]
    else:
        require(not spec.get("dropNotes"), "--drop-note 仅用于 --revise")
        require(ctx["current"].get("missing"), f"第{n}集已有稿，请 read 后按版本修订")
    # Reuse is explicit and only for the preceding verified read in this conversation.
    known = {}
    if (seen and prev and seen.get("basis") == spec["basis"] and seen.get("number") == n-1
            and (book is not None or seen.get("project") == ctx["project"])
            and seen.get("hash") == prev["hash"] and seen.get("commit") == prev["object"]["commit"]):
        known = seen["marks"]
    rows = [f"第{n}集 @{ctx['at']}", *alerts(ctx, notes)]
    if known.get("config") != marks["config"]:
        rows.append("配置 " + ctx["config"]["text"])
    if prev and not known:
        ep = decode(prev["object"]["fields"]["text"])["episode"]
        rows.append("上集 " + render(ep, ending=True))
    for path, data in notes.items():
        if known.get("notes", {}).get(path) != data["hash"]:
            rows.append(path + " " + data["object"]["fields"]["text"])
    if known and known["plan"] != marks["plan"]:
        rows.append("规划已更新，请复核本集内容和跨集约束")
    if rev is not None:
        if spec.get("dropNotes"):
            rows.append("本次不再跟踪 " + "、".join(spec["dropNotes"]))
        rows.append(f"待修订 v{rev} " + render(prior, keys=True))
    if n > 1 and ctx["previous"].get("draftReview", {}).get("needsReview"):
        rows.append(f"第{n-1}集依据有变化，请核对 episode-context 的 previous.draftReview")
    rows.append("规划 " + ctx["plan"]["text"])
    rows.extend(ctx["plan"].get("constraints", []))
    if book is None:
        rows.append("本集原创，不选原文。各块省略 from 或填空数组。")
        return "\n".join(rows), card
    length = sum(len(c["paragraphs"]) for c in selected["chapters"])
    total = sum(len(c["paragraphs"]) for c in book["data"]["product"]["chapters"])
    if length >= 100 and length * 2 >= total:
        rows.append(f"本集选取 {length}/{total} 段，请核对范围。跨段可用 --paragraphs 2-8,21")
    rows.append(excerpt(selected))
    return "\n".join(rows), card


def verify_row(row, path, version=1):
    require(row["id"] == path and row["version"] == version and type(row["protected"]) is bool and not row.get("warning"),
            f"{path} 写入目标、版本或保护状态异常 {row.get('warning', '')}")


def bind_inputs(req, card):
    """Keep private versions available to a successor without publishing note links."""
    spec = card["spec"]
    pins = {p["target"]: p["version"] for p in card["requires"]}
    planning = dict(plan=spec["plan"], version=pins.pop(spec["plan"]), inputs=pins)
    if spec["notes"]:
        planning["notes"] = spec["notes"]
    if not card["numbered"] and spec["lines"]:
        planning["lines"] = spec["lines"]
    edit = req["edits"][0]
    body = decode(edit["set"]["text"])
    edit["set"]["text"] = encode(dict(body, planning=planning))
    req["requires"] = card["requires"]


def save(call, card, ep, request_id, keys=False, timing=None, revise=None):
    spec = card["spec"]
    n = spec["number"]
    require(spec.get("revise") == revise and (revise is None or revise > 0),
            "修订时 context 与 save 须明确指定相同的 --revise 原版本号")
    version = (revise or 0) + 1
    book = source_book(call, spec)
    req, report = prepare.draft_request(book, ep, n, request_id, spec["chapters"], spec["paragraphs"], timing)
    path = report["target"]
    refs = references(book)
    ctx, _, _, marks, checked = inputs(call, book, spec)
    require(checked["guard"] == card["guard"] and checked["numbered"] == card["numbered"],
            "创作依据或选区变化，请重新加载本集上下文并核对差异")
    replay = ctx["current"].get("version", 0) == version
    # A lost receipt refers to the original pins, even if a later unrelated
    # planning section changed. Never reissue an edit to recover a receipt.
    bind_inputs(req, checked)
    edit = req["edits"][0]
    expected = edit["set"]["text"]
    if replay:
        result = call("receipt", requestId=request_id)["data"]["record"]
    else:
        before, after = {}, dict(text=expected)
        if refs:
            before["refs"], after["refs"] = None, refs
        if revise:
            old = read_note(call, path, ctx["at"])
            require(old["object"]["version"] == revise and old["hash"] == card["baseHash"],
                    "草稿已变化，请重新 read 后核对")
            old_refs = old["object"].get("refs", [])
            edit.update(base=revise, baseHash=old["hash"])
            before, after = dict(old["object"]["fields"]), dict(text=expected)
            if old_refs == refs:
                edit.pop("refs", None)
            else:
                # A mode switch may only replace the draft's own novel link.
                old_basis = decode(before["text"]).get("basis")
                prior_book = checked_book(call, old_basis, None) if old_basis else None
                require(old_refs == references(prior_book), "已有其他关联，请按原稿显式修订")
                edit.setdefault("refs", [])
                before["refs"], after["refs"] = old_refs or None, refs or None
        else:
            require(ctx["current"].get("missing"), "草稿已有其他修订，请先 read")
        plan = call("preview", **req)["data"]
        require(plan["preview"] is True and plan["changes"] == 1, "预览包含意外变更")
        row, = plan["plan"]["written"]
        verify_row(row, path, version)
        require(row["after"] == after and row["before"] == before, "预览内容或引用不符，未提交")
        result = call("submit", **req)
        require(call("receipt", requestId=request_id)["data"]["record"] == result, "提交回执不符")
    commit = result["commit"]
    saved, = result["data"]["written"]
    verify_row(saved, path, version)
    require(replay or saved["protected"] == row["protected"], "保护状态变化")
    data = read_note(call, path, commit)
    obj = data["object"]
    if replay and checked["numbered"]:
        # The commit can sit between two edits of unrelated sections. Validate
        # the stored revision at its own time and keep its original version.
        payload = decode(expected)
        payload["planning"]["version"] = read_note(call, spec["plan"], commit)["object"]["version"]
        expected = encode(payload)
    require(obj["version"] == version and obj["commit"] == commit and obj["root"] == path
            and obj.get("protected", False) == saved["protected"] and obj["fields"] == {"text": expected}
            and obj.get("refs", []) == refs, f"{path} @{commit} 回读与本次请求不符")
    current, _, _, _, now = inputs(call, book, spec)
    live = current["current"]
    if book is not None:
        check_current_source(call, book)
    current_read = read_note(call, path)
    require(now == checked and live.get("version") == version and live.get("commit") == commit
            and not live.get("invalidBasis") and not live.get("invalidSources")
            and live.get("original", False) == (book is None)
            and not live["draftReview"].get("needsReview")
            and current_read["hash"] == data["hash"] and current_read["object"] == obj,
            f"{path} 或依据已变化，请核对现行稿")
    # Always render the persisted copy, never the draft file.
    parsed = decode(obj["fields"]["text"])
    require(digest(parsed["episode"]) == digest(ep), "单集回读不符")
    label = "已核回执" if replay else "已核"
    header = f"{label} {n} v{version}@{commit}" + (" 受保护" if saved["protected"] else "")
    if report["sourceParagraphs"] >= 100 and report["linkedParagraphs"] * 4 < report["sourceParagraphs"]:
        header += f" 已引{report['linkedParagraphs']}/{report['sourceParagraphs']}段，请复核取材是否过宽"
    if book is None:
        header += " 原创"
    elif report["unlinkedBlocks"]:
        header += f" +无取材{len(report['unlinkedBlocks'])}"
    if timing and any(timing.values()):
        header += " " + episode_timing.summary(report["episodeStats"][0])
    proof = dict(basis=spec["basis"], number=n, commit=commit, hash=data["hash"], marks=marks)
    if book is None:
        proof["project"] = ctx["project"]
    return header + "\n" + render(parsed["episode"], keys), proof


def review(call, number, target, keys, board=None, timing=None, sources=False):
    require(board is None or (target and board.strip()), "--board 请配合 --target 指定已采用单集和分镜 ID")
    timing = timing or {}
    args = dict(target=target) if target else dict(number=number)
    if sources:
        args.update(limit=100, textLimit=160)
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
    if cur.get("draftReview", {}).get("needsReview"):
        rows.append("依据已变，请重核 " + "、".join(cur["draftReview"]["changed"]))
    if cur.get("draftReview", {}).get("untracked"):
        rows.append("未登记规划依据，汇总前按当前版本核对并修订")
    if number:
        if cur.get("original"):
            rows[0] += " 原创"
        planning = payload.get("planning", {})
        if keys and planning.get("notes"):
            rows.append("原稿笔记 " + "、".join(planning["notes"]))
        if keys:
            rows.append("原选区 " + encode(payload.get("selection")))
    flags = {k: v for k, v in cur.items() if v is True and k != "original"}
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
    rows.append(render(ep, keys or sources, not target))
    if sources:
        rows.append(f"原依据摘录 {len(ctx['sources'])}/{ctx['sourceCount']} 段，按首次引用列出")
        for src in ctx["sources"]:
            flags = [k for k in ("pending","stale","truncated","viaStale") if src.get(k)]
            rows.append(f"{src['key']} v{src['version']} ← {src['via']} {src['text']}" +
                        (" [" + ",".join(flags) + "]" if flags else ""))
    return "\n".join(rows)


def assemble(call, supplied, count, title, record):
    """Build a package only. Keep the drafts pinned across preview, submit and candidate adoption."""
    require(count > 0 and title.strip(), "请指定总集数和剧名")
    book = checked_book(call, supplied["data"]["basis"], supplied) if supplied is not None else None
    status = call("status")
    require(not status["data"]["diagnostics"], "请核对项目诊断")
    pending = {f["path"] for f in status["data"]["files"]}
    episodes, uses, issues, dependencies = [], [], [], {}
    originals = []
    for n in range(1, count+1):
        path = draft_path(n)
        require(path not in pending, f"{path} 有未同步修改")
        data = read_note(call, path, status["commit"])
        episodes.append(draft(data, book, n))
        if decode(data["object"]["fields"]["text"])["selection"].get("original"):
            originals.append(n)
        uses.append(pin(data))
        review = data.get("draftReview", {})
        if review.get("needsReview") or review.get("untracked") or not review:
            issues.append(f"第{n}集 " + "、".join(review.get("changed", ["未登记规划依据"])))
        else:
            planning = decode(data["object"]["fields"]["text"])["planning"]
            for key in [planning["plan"], *planning["inputs"]]:
                if key not in dependencies:
                    dependencies[key] = pin(read_note(call, key, status["commit"]))
    require(book is None or len(originals) < count, "全剧原创，汇总请省略小说检出文件")
    # Report duplicate keys and invalid structure even when a plan is stale.
    if issues:
        prepare.prepare(book, dict(title=title, episodes=episodes), expected="screenplay/1")
        raise ValueError("汇总前请核对依据，按版本 --revise 修订或确认沿用原文：" + "；".join(issues))
    linked = {x["target"] for x in uses}
    uses.extend(v for k, v in dependencies.items() if k not in linked)
    note = dict(path=record, text=f"《{title}》按集号汇总第 1 至 {count} 集，所用内部草稿版本见引用。", uses=uses)
    if originals:
        note_text = "原创集：" + prepare.paragraph_ranges(originals)
        note["text"] += "\n" + note_text
    package, report = prepare.prepare(book, dict(title=title, episodes=episodes, records=[note]), expected="screenplay/1")
    basis = {"basis": book["data"]["basis"]} if book is not None else {}
    check = call("preview", mode="create", **basis, **package)
    require(check["commit"] == status["commit"], "汇总期间项目已变动，请复核")
    summary = (f"{count}集 总块数{report['blocks']} 关联块{report['linkedBlocks']} "
               f"未关联{len(report['unlinkedBlocks'])} 引用边{report['sourceLinks']} 预览通过，尚未提交")
    if originals:
        summary += " " + note_text
    return summary, package


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    commands = parser.add_subparsers(dest="command", required=True)
    c = commands.add_parser("context", help="按配置和计划加载原创或改编集")
    c.add_argument("book", nargs="?", type=Path, help="改编时提供原著检出文件，原创集可省略")
    c.add_argument("number", type=int)
    choice = c.add_mutually_exclusive_group(required=True)
    choice.add_argument("--original", action="store_true", help="本集原创，无原文选区或段落引用")
    choice.add_argument("--chapters")
    choice.add_argument("--paragraphs")
    c.add_argument("--plan-lines", type=int, nargs=2)
    c.add_argument("--config", default="workspace/创作配置.json")
    c.add_argument("--plan", default="workspace/分集规划.md")
    c.add_argument("--note", action="append", default=[])
    c.add_argument("--drop-note", action="append", default=[], help="仅修订时明确放弃一份原笔记")
    c.add_argument("--after", type=int, default=0)
    c.add_argument("--seen", type=Path, help="仅同一对话刚复盘过的上集 save 回执")
    c.add_argument("--out", type=Path, required=True)
    c.add_argument("--revise", type=int, help="已核对的内部草稿版本，修订时才传")
    s = commands.add_parser("save", help="保存本集内部草稿并核对，默认仅新建")
    s.add_argument("--revise", type=int, help="修订时再次确认原版本号")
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
    r.add_argument("--sources", action="store_true", help="按原依据抽查引用段落，标出待核和截断")
    r.add_argument("--board", help="明确选用本集的一份分镜 ID")
    episode_timing.options(r)
    a = commands.add_parser("assemble", help="按集号组装并预览，不提交")
    a.add_argument("book", nargs="?", type=Path, help="含改编集须传原著检出文件，纯原创省略")
    a.add_argument("--original", action="store_true", help="仅汇总全剧原创，不传检出文件")
    a.add_argument("--count", type=int, required=True)
    a.add_argument("--title", required=True)
    a.add_argument("--record", required=True, help="新内部 Markdown 路径，用以绑定汇总所用的草稿版本")
    a.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    try:
        dest = output_path(args.project, args.out) if getattr(args, "out", None) else None
        with studio(args.project) as call:
            if args.command == "context":
                require(args.original or args.book, "改编集需提供原著检出文件，原创集用 --original")
                book = load(args.book) if args.book else None
                basis = None if args.original else book["data"]["basis"]
                spec = dict(number=args.number, basis=basis, chapters=args.chapters,
                            paragraphs=args.paragraphs, lines=args.plan_lines, after=args.after,
                            config=args.config, plan=args.plan, notes=args.note, revise=args.revise, dropNotes=args.drop_note)
                if args.original:
                    project = call("brief")["data"]["project"]
                    if args.book:
                        require(book["data"]["basis"]["project"] == project, "检出文件属于其他项目")
                    spec.update(original=True, project=project)
                text, value = context(call, book, spec, load(args.seen) if args.seen else None)
            elif args.command == "save":
                text, value = save(call, load(args.context), load(args.episode), args.request_id, args.keys,
                                   episode_timing.settings(args), args.revise)
            elif args.command == "read":
                text = review(call, args.number, args.target, args.keys, args.board, episode_timing.settings(args), args.sources)
            else:
                require(not (args.original and args.book), "全剧原创请省略小说检出文件")
                text, value = assemble(call, load(args.book) if args.book else None, args.count, args.title, args.record)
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
