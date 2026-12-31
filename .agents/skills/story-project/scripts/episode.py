"""StoryStudio manager's single-episode workflow. All project I/O goes through bin/studio."""
import argparse
from contextlib import contextmanager
import difflib
import hashlib
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys

import episode_timing
import prepare
from prepare import decode, read as load, require

STUDIO = Path(__file__).resolve().parents[4] / "bin/studio"


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"), allow_nan=False)


def digest(value):
    data = json.dumps(value, sort_keys=True, ensure_ascii=False, allow_nan=False)
    return hashlib.sha256(data.encode()).hexdigest()


def output_path(project, dest):
    # Resolve symlinks before "..", including paths via aliases of the project.
    parent = dest.parent.resolve(strict=True)
    require(dest.name not in ("", ".", "..") and parent.is_dir(), "请使用已有私有临时目录下的新文件")
    require(not any(p.samefile(project) for p in (parent, *parent.parents)), "输出文件不能放在作品中")
    path = parent / dest.name
    require(not os.path.lexists(path), f"输出文件已存在，请另选新文件路径，例如 {dest.name}.2。--out 也可用目录 DIR/ 自动取名。保存结果不明先查 receipt")
    return path


def write_new(path, value):
    data = (encode(value) + "\n").encode()
    with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "wb") as out:
        out.write(data)


@contextmanager
def studio(project, lock_actor=None):
    if lock_actor is not None:
        require(not os.getenv("STUDIO_SESSION"), "--with-lock 不能与已有 STUDIO_SESSION 同用")
    # Keep full receipts on a local pipe. An external writer never needs this
    # process, the checkout receipt, or the manager's STUDIO_SESSION.
    with subprocess.Popen([STUDIO, project], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as cli:
        session = None

        def call(op, **args):
            if session:
                args["session"] = session
            cli.stdin.write((encode(dict(op=op, **args)) + "\n").encode())
            cli.stdin.flush()
            line = cli.stdout.readline()
            require(line, "未收到 CLI 回执，若在提交请先查 receipt")
            reply = decode(line)
            require(reply.get("ok") is True, f"{op} {encode(reply.get('error'))}")
            require(not reply.get("warning"), f"{op} @{reply.get('commit')} {reply.get('warning')}")
            return reply

        if lock_actor is not None:
            session = call("lock", actor=lock_actor, ttl=120)["data"]["session"]
        try:
            yield call
        finally:
            if session:
                try:
                    call("unlock")
                except (ValueError, OSError) as exc:
                    raise ValueError("短锁释放未确认，请先查 lock-status 和本次回执") from exc
        cli.stdin.close()
        require(cli.wait() == 0, "CLI 异常退出，请先核对回执")


def draft_path(n):
    require(type(n) is int and n > 0, "需要正集号")
    return f"workspace/drafts/剧本/{n:02}.json"


def check_current_source(call, book, keys):
    """Resolve a reading range against the original history and today's versions."""
    result = {}
    for start in range(0, len(keys), 1000):
        group = keys[start:start+1000]
        page = call("locate", basis=book["data"]["basis"], sourceKeys=group)["data"]
        rows = page["items"]
        require([r["key"] for r in rows] == group and all(
                r["kind"] == "paragraph" and r["root"] == book["data"]["basis"]["target"] for r in rows),
                "原著选段与对象不符")
        result.update({r["key"]:r["target"] for r in rows})
        if page.get("otherChangeCount"):
            book["otherChanges"] = page["otherChanges"]
    require(result and len(result) == len(keys), "没有有效的取材段落")
    return result


def checked_book(call, basis, supplied):
    # Check the exact, original checkout before selecting a narrower range.
    book = call("checkout", target=basis["target"], at=basis["at"])
    data = book["data"]
    require(basis.get("editHead") and data["basis"] == basis and data["object"]["kind"] == "novel",
            "小说检出依据与项目不符")
    if supplied is not None:
        require(supplied.get("ok") is True and all(digest(data[k]) == digest(supplied["data"][k])
                for k in ("basis", "product", "hash", "object")), "本地检出与库内原件不符，请重新检出")
    return book


def detail(obj, keys):
    prefix = ""
    if keys:
        links = "←" + ",".join(obj["from"]) if obj.get("from") else ""
        prefix = f"[{obj['key']}{links}] "
    extra = " " + encode(obj["extra"]) if "extra" in obj else ""
    return prefix, extra


def line(block, keys=False):
    label = {"action": "△", "dialogue": "", "narration": "【旁白】", "sound": "【音效】",
             "subtitle": "【字幕】", "transition": "【转场】"}[block["kind"]]
    pre, extra = detail(block, keys)
    who = block.get("speaker", "")
    if block["kind"]=="dialogue" and not who:
        label = "【对白】"
    if "delivery" in block:
        who += "〔" + block["delivery"] + "〕"
    if "tone" in block:
        who += "（" + block["tone"] + "）"
    return pre + label + who + ("　" if who else "") + block["text"] + extra


def render(ep, keys=False, ending=False):
    prepare.validate_episode(ep)
    pre, extra = detail(ep, keys)
    rows = [pre + ep.get("title", "") + extra] if pre or ep.get("title") or extra else []
    if "summary" in ep:
        rows.append(ep["summary"])
    skip = max(0, sum(len(s["blocks"]) for s in ep["scenes"]) - 2) if ending else 0
    for i, scene in enumerate(ep["scenes"], 1):
        blocks = scene["blocks"][skip:]
        skip = max(0, skip - len(scene["blocks"]))
        if not blocks:
            continue
        pre, extra = detail(scene, keys)
        parts = [str(i), *(scene[k] for k in ("location","time","setting") if k in scene)]
        if scene.get("cast"):
            parts.append("、".join(scene["cast"]))
        rows.append(pre+" ".join(parts)+extra)
        rows.extend(line(block, keys) for block in blocks)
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


def scopes_for(episode, notes, citations):
    keys = {episode["key"]}
    for scene in episode["scenes"]:
        keys.add(scene["key"])
        keys.update(block["key"] for block in scene["blocks"])
    scopes = {}
    for key, path in citations:
        require(path in notes, f"请先用 --note 加载采用的记忆 {path}")
        require(key in keys, f"第 {episode['key']} 集没有短名 {key}")
        targets = scopes.setdefault(path, [])
        if key not in targets:
            targets.append(key)
    return scopes


def draft(data, book, n, *, assembling=False):
    obj = data["object"]
    payload = decode(obj["fields"]["text"])
    ep = payload["episode"]
    prepare.validate_episode(ep)
    planning = payload.get("planning", {})
    notes = planning.get("notes", [])
    scopes = planning.get("scopes", {})
    require(all(path in planning.get("inputs", {}) for path in notes), f"第{n}集记忆缺少版本")
    citations = [(key, path) for path, keys in scopes.items() for key in keys]
    require(scopes_for(ep, notes, citations) == scopes, f"第{n}集引用范围不符")
    if "basis" not in payload:
        require(set(payload) <= {"planning", "episode"} and not obj.get("refs"), f"第{n}集有未核实的素材引用")
        prepare.draft_request(None, ep, n, "check", None, None)
    else:
        # Previous scenes are read as saved work. Their source checkout is
        # needed only when actually assembling their direct quotations.
        region = payload["selection"]
        require(set(payload) <= {"planning", "basis", "selection", "episode"} and
                (region == {"all": True} or set(region) in ({"chapters"}, {"paragraphs"}) and
                 all(isinstance(v, str) and v for v in region.values())), f"第{n}集选区不符")
        if assembling:
            require(book is not None, f"第{n}集直接引用了小说段落，汇总请提供原检出文件")
            require(payload["basis"] == book["data"]["basis"] and obj.get("refs") == references(book),
                    f"第{n}集的原始依据或引用不符，请核对原检出")
            _, report = prepare.draft_request(book, ep, n, "check", region.get("chapters"), region.get("paragraphs"))
            require(report["sourceLinks"], f"第{n}集没有直接引用，请先核对草稿")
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


def picked_note(data, limits):
    obj = data["object"]
    text = obj["fields"]["text"]
    if not limits:
        return text
    lines = text.split("\n")
    lo, hi = limits
    require(1 <= lo <= hi <= len(lines), f"{obj['id']} 笔记行号已失效，请重新定位")
    selected = "\n".join(lines[lo-1:hi])
    require(selected.strip(), f"{obj['id']} 所选行为空")
    return selected


def formal_previous(call, n, basis):
    """Validate a chosen adopted episode's position and pin its whole tree."""
    data = call("checkout", target=basis["target"], at=basis["at"])["data"]
    require(basis.get("editHead") and data["basis"] == basis and data["object"]["kind"] == "episode",
            "上集检出凭据与原稿不符")
    script = call("read", target=data["object"]["parent"], at=basis["at"])["data"]
    require(script["object"]["children"].index(basis["target"]) == n-2,
            f"请选择剧本中的第{n-1}集作为前情")
    ep, = data["product"]["episodes"]
    keys = [node["key"] for _,node in prepare.episode_nodes(ep, n-1)]
    pins = [pin(script)]
    for start in range(0, len(keys), 1000):
        rows = call("locate", basis=basis, keys=keys[start:start+1000])["data"]["items"]
        pins.extend(dict(target=r["target"], version=r["base"], hash=r["baseHash"]) for r in rows)
    return data, pins


def previous_diff(call, planning, n, previous):
    """Show actual edits anywhere in the preceding episode on recheck."""
    if not previous or n < 2:
        return []
    historic = planning.get("previous")
    old_version = planning.get("inputs", {}).get(draft_path(n-1))
    if historic:
        old = call("checkout", target=historic["target"], at=historic["at"])["data"]
        require(old["basis"] == historic, "请核对上集历史检出")
        before, = old["product"]["episodes"]
    elif old_version:
        old = call("read", target=draft_path(n-1), version=old_version)["data"]
        before = decode(old["object"]["fields"]["text"])["episode"]
    else:
        return []
    if "product" in previous:
        after, = previous["product"]["episodes"]
    else:
        after = decode(previous["object"]["fields"]["text"])["episode"]
    if before == after:
        return ["上集正文相同，请核对来源或版本变化"]
    left, right = render(before, keys=True).splitlines(), render(after, keys=True).splitlines()
    if left == right:
        left, right = [json.dumps(ep, ensure_ascii=False, sort_keys=True, indent=2).splitlines()
                       for ep in (before, after)]
    return ["上集正文变更（含节选以外的改动）", *difflib.unified_diff(
        left, right,
        fromfile="采用时", tofile="现行", n=1, lineterm="")]


def inputs(call, book, spec, draft_keys=None):
    n = spec["number"]
    target = draft_path(n)
    ctx = call("episode-context", number=n, after=spec["after"], planLines=spec["lines"],
               config=spec["config"], plan=spec["plan"], draftKeys=draft_keys,
               previousEpisode=spec.get("previousEpisode"), textLimit=10000, limit=100)["data"]
    if ctx.get("keyConflicts"):
        conflict = ctx["keyConflicts"][0]
        other = conflict["number"]
        raise ValueError(f"重复 key {conflict['key']}，第{n}集 {target} 与第{other}集 {draft_path(other)} 冲突，请核对后指定短名")
    project = book["data"]["basis"]["project"] if book is not None else spec["project"]
    require(ctx["project"] == project and ctx["current"]["id"] == target,
            "项目或草稿目标不符")
    require(not ctx["diagnosticCount"] and not ctx["current"].get("pending"), "请先查 status 核对诊断或未同步草稿")
    require(not ctx.get("planningChoices"), "有多份规划依据，请按 handoff 的 planningChoices 指定 --config、--plan")
    spec = dict(spec, config=ctx["config"]["id"], plan=ctx["plan"]["id"])
    require(spec["config"] != spec["plan"] and not set(spec["notes"]) & {spec["config"], spec["plan"], target},
            "配置、规划和本集草稿不能重复指定为记忆")
    notes, pins = {}, {}
    note_lines = spec.get("noteLines", {})
    require(set(note_lines) <= set(spec["notes"]), "笔记行号与输入不符")
    cited_paths = set()

    def material(path):
        data = read_note(call, path, ctx["at"])
        pins[path] = pin(data)
        # A decision can itself cite a pinned workspace note. Never silently
        # reuse it after that citation has become stale or has a pending edit.
        for ref in data.get("referencedNotes", []):
            require(not ref.get("pending") and not ref.get("stale"),
                    f"{path} 的引用 {ref['path']} 有变化，请先核对原依据")
            cited_paths.add(ref["path"])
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
            if row.get("constraintsTruncated"):
                lines = saved["object"]["fields"]["text"].split("\n")
                numbers = row["constraintLines"]
                require(saved["object"]["version"] == row["version"] and len(numbers) == row["constraintCount"]
                        and all(1 <= i <= len(lines) and lines[i-1].strip().startswith("@约束") for i in numbers),
                        "无法按原版本回读全部约束，请核对规划与行号")
                row["constraints"] = [lines[i-1].strip() for i in numbers]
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
            picked_note(notes[path], note_lines.get(path))
    prev, formal_pins = None, []
    if n > 1:
        p = ctx["previous"]
        require(not p.get("missing") and not p.get("pending"), "请先核对上集草稿与待同步文件，沿用正式上集可传 --previous-episode 单集ID")
        if p.get("adopted"):
            require(p["position"] == n-1 and not p.get("pendingDescendants") and not p.get("pendingParent"),
                    f"请核实第{n-1}集的顺序、内容与待同步修改")
            basis = spec.get("previousBasis") or call("checkout", target=p["id"], at=ctx["at"])["data"]["basis"]
            require(basis["target"] == p["id"], "上集选择与已核对依据不符")
            prev, formal_pins = formal_previous(call, n, basis)
            spec = dict(spec, previousEpisode=p["id"], previousBasis=basis)
        else:
            prev = material(draft_path(n-1))
            draft(prev, book, n-1)
    marks = dict(config=digest(ctx["config"]), plan=digest({k: ctx["plan"][k] for k in ("id", "version", "commit")}),
                 notes={k: v["hash"] for k, v in notes.items() if k not in note_lines})
    # Verify the adopted content first, then guard the complete latest versions
    # for the atomic write. A separate explicit citation keeps the whole input.
    plan = ctx["plan"]
    scoped = plan.get("numbered", False)
    partial = {spec["config"], spec["plan"], *note_lines} - cited_paths
    stable = {k: v for k, v in pins.items() if k not in partial}
    ranges = {path: [picked_note(notes[path], lines), notes[path]["object"].get("refs", [])]
              for path, lines in note_lines.items()}
    section = [plan["text"], plan.get("constraints", []), plan_refs, ctx["config"]["creativeHash"], ranges]
    # Revising this draft makes a prior assembly note's backlink stale.
    # Guard its actual version and content, not that derived flag.
    related = [{k: v for k, v in item.items() if k != "viaStale"} for item in ctx["notes"]]
    card = dict(spec=spec, requires=list(pins.values()), numbered=scoped,
                guard=digest([spec, stable, section, related, ctx["candidates"], formal_pins]))
    if cited_paths:
        card["wholeInputs"] = sorted(cited_paths)
    if formal_pins:
        card["formalPins"] = formal_pins
    if book is not None:
        card["sourceIds"] = book["sourceIds"]
    return ctx, notes, prev, marks, card


def source_book(call, spec, supplied=None):
    if spec["basis"] is None:
        require(spec["chapters"] is None and spec["paragraphs"] is None, "选取章段需要原著检出文件")
        return None
    require(bool(spec["chapters"]) != bool(spec["paragraphs"]), "请指定有效的章节或段落范围")
    book = checked_book(call, spec["basis"], supplied)
    keys = prepare.selected_keys(book, spec["chapters"], spec["paragraphs"])
    book["sourceIds"] = check_current_source(call, book, keys)
    return book


def context(call, supplied, spec, seen=None, reading=()):
    book = source_book(call, spec, supplied)
    if book is not None:
        selected = prepare.extract(book, spec["chapters"], spec["paragraphs"], expected="screenplay/1")
    ctx, notes, prev, marks, card = inputs(call, book, spec)
    card["marks"] = marks
    spec = card["spec"]
    n = spec["number"]
    rev = spec.get("revise")
    if rev is not None:
        require(rev > 0 and ctx["current"].get("version") == rev, "请先 read 核对要修订的草稿版本")
        current = read_note(call, draft_path(n), ctx["at"])
        prior = draft(current, book, n)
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
    if (seen and prev and "product" not in prev and seen.get("number") == n-1 and seen.get("project") == ctx["project"]
            and seen.get("hash") == prev["hash"] and seen.get("commit") == prev["object"]["commit"]):
        known = seen["marks"]
    rows = [f"第{n}集 @{ctx['at']}", *alerts(ctx, notes)]
    if known.get("config") != marks["config"]:
        rows.append("配置 " + ctx["config"]["text"])
    if prev and not known:
        if "product" in prev:
            ep, = prev["product"]["episodes"]
            rows.append(f"已采用上集 {prev['object']['id']} @{prev['basis']['at']}")
        else:
            ep = decode(prev["object"]["fields"]["text"])["episode"]
        rows.append("上集 " + render(ep, ending=True))
        total = ctx["previous"].get("blockCount",0)
        if total > 2:
            rows.append(f"上集结尾节选 2/{total} 块，完整前情请按版本回读")
    if rev and prev:
        changed = ctx["current"].get("draftReview", {}).get("changed", [])
        if prev["object"]["id"] in changed or old.get("previous",{}).get("target") != spec.get("previousEpisode"):
            rows.extend(previous_diff(call, old, n, prev))
    for path in dict.fromkeys(reading):
        require(path.startswith("workspace/") and path not in notes, "只读参考须为未列入 --note 的内部笔记")
        item = read_note(call, path, ctx["at"])["object"]
        rows.append(f"仅参考 {path} v{item['version']} " + item["fields"]["text"])
    for path, data in notes.items():
        limits = spec.get("noteLines", {}).get(path)
        if limits or known.get("notes", {}).get(path) != data["hash"]:
            scope = f" 第{limits[0]}至{limits[1]}行" if limits else ""
            rows.append(f"采用 {path} v{data['object']['version']}{scope} " + picked_note(data, limits))
    if known and known["plan"] != marks["plan"]:
        rows.append("规划已更新，请复核本集内容和跨集约束")
    if rev is not None:
        if spec.get("dropNotes"):
            rows.append("本次不再跟踪 " + "、".join(spec["dropNotes"]))
        if old.get("targetMs"):
            rows.append(f"原委托目标 {old['targetMs']} 毫秒，修订时沿用。请复核新稿再提供试读。")
        if old.get("scopes"):
            rows.append("原稿记忆范围 " + encode(old["scopes"]))
        rows.append(f"待修订 v{rev} " + render(prior, keys=True))
    if n > 1 and ctx["previous"].get("draftReview", {}).get("needsReview"):
        rows.append(f"第{n-1}集依据有变化，请核对 episode-context 的 previous.draftReview")
    plan = ctx["plan"]
    if plan.get("preambleLines"):
        lo, hi = plan["preambleLines"]
        rows.append(f"规划第{lo}至{hi}行含未纳入本集的总纲，按需回读 {plan['id']} v{plan['version']}，跨集依据用 @约束 指定")
    if ctx["current"].get("draftReview", {}).get("preambleChanged"):
        rows.append("原稿之后总纲有变动，请核对其适用范围")
    rows.extend(plan.get("constraintIssues", []))
    rows.append("规划 " + plan["text"])
    rows.extend(ctx["plan"].get("constraints", []))
    if book is None:
        return "\n".join(rows), card
    length = sum(len(c["paragraphs"]) for c in selected["chapters"])
    total = sum(len(c["paragraphs"]) for c in book["data"]["product"]["chapters"])
    rows.append(f"本集选取 {length}/{total} 段")
    if book.get("otherChanges"):
        rows.append("原著选区外有变化，仍按原检出读取。示例 " + "、".join(book["otherChanges"]))
    rows.append("参考素材，直接引用时才填 from")
    rows.append(excerpt(selected))
    return "\n".join(rows), card


def verify_row(row, path, version=1):
    require(row["id"] == path and row["version"] == version and type(row["protected"]) is bool and not row.get("warning"),
            f"{path} 写入目标、版本或保护状态异常 {row.get('warning', '')}")


def trial_fingerprint(ep):
    # "from" moves into versioned links on assembly. All performed
    # material, stage directions, scene order and keys must still agree.
    scenes = [dict(scene, blocks=[{k:v for k,v in block.items() if k != "from"}
                                  for block in scene["blocks"]]) for scene in ep["scenes"]]
    return digest(dict(ep, scenes=scenes))


def timing_for_episode(ep, options, target, trial, budget):
    """A target belongs to the commission. All readings and estimates belong to a cut."""
    timing, notes = dict(options or {}), []
    if timing.get("target_ms") is None and target is not None:
        require(type(target) is int and 0 < target <= episode_timing.MAX_MS, "请复核本集委托目标")
        timing["target_ms"] = target
    if not trial and not budget:
        return timing, notes
    key = trial_fingerprint(ep)
    if trial:
        if trial.get("episodeHash") != key:
            notes.append("正文有变化，旧版试读未套用")
        elif timing.get("trial_ms") is None:
            ms, scope = trial.get("trialMs"), trial.get("scope")
            require(type(ms) is int and 0 < ms <= episode_timing.MAX_MS and scope in (None, "speech", "performance"),
                    "请复核本集试读计时与范围")
            timing.update(trial_ms=ms, trial_scope=scope)
    if budget:
        if budget.get("episodeHash") != key:
            notes.append("正文有变化，旧版场次预算未套用")
        elif not timing.get("scene_ms"):
            require(budget.get("sceneMs"), "请复核本集场次预算")
            timing["scene_ms"] = budget["sceneMs"]
    return timing, notes


def bind_inputs(req, card, citations=(), timing=None):
    """Keep private versions available to a successor without publishing note links."""
    spec = card["spec"]
    pins = {p["target"]: p["version"] for p in card["requires"]}
    planning = dict(config=spec["config"], plan=spec["plan"], version=pins.pop(spec["plan"]), inputs=pins)
    if "wholeInputs" in card:
        planning["wholeInputs"] = card["wholeInputs"]
    if spec.get("previousBasis"):
        planning["previous"] = spec["previousBasis"]
    if req.get("sourceKeys"):
        planning["sourceIds"] = card["sourceIds"]
    if spec.get("noteLines"):
        planning["noteLines"] = spec["noteLines"]
    if spec["notes"]:
        planning["notes"] = spec["notes"]
    if not card["numbered"] and spec["lines"]:
        planning["lines"] = spec["lines"]
    edit = req["edits"][0]
    body = decode(edit["set"]["text"])
    if timing and timing.get("target_ms") is not None:
        planning["targetMs"] = timing["target_ms"]
    if timing and timing.get("trial_ms") is not None:
        planning["trial"] = dict(trialMs=timing["trial_ms"], episodeHash=trial_fingerprint(body["episode"]))
        if timing.get("trial_scope"):
            planning["trial"]["scope"] = timing["trial_scope"]
    if timing and timing.get("scene_ms"):
        planning["budget"] = dict(sceneMs=timing["scene_ms"], episodeHash=trial_fingerprint(body["episode"]))
    if citations:
        planning["scopes"] = scopes_for(body["episode"], spec["notes"], citations)
    edit["set"]["text"] = encode(dict(body, planning=planning))
    req["requires"] = [*card["requires"], *card.get("formalPins", [])]


def draft_window(call, n, at, timing, first=1):
    # The author chooses the interval. Chunk only the database query.
    require(1 <= first <= n, "--review-from 需要在本集或之前的正集号")
    rows = {}
    for start in range(first, n+1, 100):
        paths = {draft_path(i):i for i in range(start, min(start+100,n+1))}
        query = dict(at=at, workspace="internal", collection="notesJSON", where={"id":{"in":list(paths)}},
                     select=["id","text"], limit=100, maxBytes=1048576)
        while True:
            page = call("find", **query)["data"]
            for row in page["items"]:
                try:
                    ep = decode(row["text"])["episode"]
                    prepare.validate_episode(ep)
                    rows[paths[row["id"]]] = episode_timing.stats(ep)
                except (KeyError, ValueError, TypeError, AttributeError, IndexError):
                    continue
            if not page.get("next"):
                break
            query["cursor"] = page["next"]
    return dict(episode_timing.pace_window(rows, first, n), at=at)


def save(call, card, ep, request_id, keys=False, timing=None, revise=None, citations=(), review_from=None, clear_target=False):
    spec = card["spec"]
    n = spec["number"]
    require(review_from is None or 1 <= review_from <= n, "--review-from 需要在本集或之前的正集号")
    require(spec.get("revise") == revise and (revise is None or revise > 0),
            "修订时 context 与 save 须明确指定相同的 --revise 原版本号")
    timing = dict(timing or {})
    require(not clear_target or (revise and timing.get("target_ms") is None),
            "--clear-target 只用于撤销原目标的修订，不能同时指定 --target-ms")
    version = (revise or 0) + 1
    if revise:
        prior = call("read", target=draft_path(n), version=revise)["data"]
        require(prior["hash"] == card["baseHash"], "草稿已变化，请重新 read 后核对")
        previous_body = decode(prior["object"]["fields"]["text"])
        if not clear_target and timing.get("target_ms") is None:
            target = previous_body.get("planning", {}).get("targetMs")
            if target is not None:
                require(type(target) is int and 0 < target <= episode_timing.MAX_MS,
                        "原目标无效，请明确 --target-ms 或 --clear-target")
                timing["target_ms"] = target
    prepare.validate_episode(ep)
    cites = any(b.get("from") for scene in ep["scenes"] for b in scene["blocks"])
    book = source_book(call, spec) if cites else None
    req, report = prepare.draft_request(book, ep, n, request_id,
                                        spec["chapters"] if cites else None, spec["paragraphs"] if cites else None, timing)
    path = report["target"]
    refs = references(book)
    ep = decode(req["edits"][0]["set"]["text"])["episode"]
    keys_in_draft = [node["key"] for _,node in prepare.episode_nodes(ep, n)]
    ctx, _, _, marks, checked = inputs(call, book, spec, keys_in_draft)
    require(checked["guard"] == card["guard"] and checked["numbered"] == card["numbered"],
            "创作依据或选区变化，请重新加载本集上下文并核对差异")
    replay = ctx["current"].get("version", 0) == version
    # A lost receipt refers to the original pins, even if a later unrelated
    # planning section changed. Never reissue an edit to recover a receipt.
    if revise:
        previous = previous_body.get("planning", {}).get("scopes", {})
        if report.get("generatedKeys"):
            supplied = set(keys_in_draft) - set(report["generatedKeys"].values())
            original = {node["key"] for _,node in prepare.episode_nodes(previous_body["episode"], n)}
            require(original <= supplied, "修订请用 read --keys 保留原短名。新增可省略 key，若同时删除或替换请明确所有短名")
        override = {p for _, p in citations}
        citations = list(citations) + [(k, p) for p, keys in previous.items()
                                      if p in spec["notes"] and p not in override for k in keys]
    bind_inputs(req, checked, citations, timing)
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
                # Only replace a previously verified novel link, never unrelated references.
                old_basis = decode(before["text"]).get("basis")
                prior_book = call("checkout", target=old_basis["target"], at=old_basis["at"]) if old_basis else None
                if prior_book:
                    require(prior_book["data"]["basis"] == old_basis and prior_book["data"]["object"]["kind"] == "novel",
                            "原稿小说出处不符")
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
        summary = plan["summary"]
        require(summary["status"] == "notesOnly" and summary["objectCount"] == 1, "预览包含其他写入，未提交")
        result = call("submit", **req)
        require(result["data"]["summary"] == dict(summary, requestId=request_id), "提交回执与预览不符")
    commit = result["commit"]
    saved, = result["data"]["written"]
    verify_row(saved, path, version)
    require(replay or saved["protected"] == row["protected"], "保护状态变化")
    data = read_note(call, path, commit)
    obj = data["object"]
    if replay:
        # A later change outside the selected passage must not rewrite or
        # invalidate the receipt. Verify every input as of the original save.
        payload = decode(expected)
        old = payload["planning"]
        old["version"] = read_note(call, spec["plan"], commit)["object"]["version"]
        for source in old["inputs"]:
            old["inputs"][source] = read_note(call, source, commit)["object"]["version"]
        expected = encode(payload)
    require(obj["version"] == version and obj["commit"] == commit and obj["root"] == path
            and obj.get("protected", False) == saved["protected"] and obj["fields"] == {"text": expected}
            and obj.get("refs", []) == refs, f"{path} @{commit} 回读与本次请求不符")
    current, _, _, _, now = inputs(call, book, spec)
    live = current["current"]
    if book is not None:
        require(check_current_source(call, book, req["sourceKeys"]) == checked["sourceIds"],
                "取材对象有变化，请核对现行稿")
    current_read = read_note(call, path)
    require(now == checked and live.get("version") == version and live.get("commit") == commit
            and not live.get("invalidBasis") and not live.get("invalidSources")
            and not live.get("missingBasisOrEpisode") and live.get("creativeBasis")
            and not live["draftReview"].get("needsReview")
            and current_read["hash"] == data["hash"] and current_read["object"] == obj,
            f"{path} 或依据已变化，请核对现行稿")
    # Always render the persisted copy, never the draft file.
    parsed = decode(obj["fields"]["text"])
    require(digest(parsed["episode"]) == digest(ep), "单集回读不符")
    label = "已核回执" if replay else "已核"
    header = f"{label} {n} v{version}@{commit}" + (" 受保护" if saved["protected"] else "")
    if report["sourceParagraphs"]:
        header += f" 已引{report['linkedParagraphs']}/{report['sourceParagraphs']}段"
    header += f" 规划 v{parsed['planning']['version']} 采用记忆{len(spec['notes'])} 直引{report['sourceLinks']}"
    # A later operational edit may be safe to save. Do not mark it as read.
    proof = dict(project=ctx["project"], number=n, commit=commit, hash=data["hash"], marks=card["marks"])
    if report.get("generatedKeys"):
        proof["generatedKeys"] = report["generatedKeys"]
        header += f" 已分配{len(proof['generatedKeys'])}个短名"
        keys = True
    if (timing and any(timing.values())) or review_from is not None:
        proof["timing"] = report["episodeStats"][0]
        header += " " + episode_timing.summary(proof["timing"])
    if review_from is not None:
        proof["paceWindow"] = draft_window(call, n, commit, timing, review_from)
        header += "\n" + episode_timing.window_summary(proof["paceWindow"])
    if "summary" in result["data"]:
        proof["summary"] = result["data"]["summary"]
    return header + "\n" + render(parsed["episode"], keys), proof


def review(call, number, target, keys, board=None, timing=None, sources=False, review_from=None):
    require(board is None or (target and board.strip()), "--board 请配合 --target 指定已采用单集和分镜 ID")
    timing = dict(timing or {})
    shot_trials = timing.pop("shot_trials", None)
    require(not shot_trials or board, "--shot-trial-ms 请用 --target 和 --board 明确本次试读的分镜稿")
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
    if cur.get("draftReview", {}).get("preambleChanged"):
        rows.append("规划总纲有变化，尚未登记为全局依据，请核对适用范围")
    if cur.get("draftReview", {}).get("untracked"):
        rows.append("未登记规划依据，汇总前按当前版本核对并修订")
    if number:
        planning = payload.get("planning", {})
        if number > 1 and cur.get("draftReview", {}).get("needsReview"):
            previous_id = planning.get("previous",{}).get("target",draft_path(number-1))
            if previous_id in cur["draftReview"]["changed"]:
                op = "checkout" if planning.get("previous") else "read"
                current = call(op, target=previous_id, at=ctx["at"])["data"]
                rows.extend(previous_diff(call, planning, number, current))
        if keys and planning.get("notes"):
            rows.append("原稿笔记 " + "、".join(planning["notes"]))
        if keys and "selection" in payload:
            rows.append("原选区 " + encode(payload["selection"]))
    basis = cur.get("creativeBasis")
    if basis:
        recorded = timing.get("trial_ms") is None
        explicit_target = timing.get("target_ms") is not None
        timing, changes = timing_for_episode(ep, timing, basis.get("targetMs"), basis.get("draftTrial"),
                                             basis.get("draftBudget"))
        rows.extend(changes)
        if recorded and timing.get("trial_ms") is not None:
            label = f"试读来自第{basis['number']}集草稿 v{basis['draftVersion']}"
            rows.append(label + ("，按本次目标对照" if explicit_target else ""))
    if basis and (sources or keys or basis["needsReview"]):
        rows.append("创作依据 " + encode(basis))
    flags = {k: v for k, v in cur.items() if v is True}
    if flags:
        rows.append(encode(flags))
    if ctx["sourceCount"] > len(ctx["sources"]) or any(
            s.get("pending") or s.get("stale") or s.get("truncated") for s in ctx["sources"]):
        rows.append("取材有变化或未展开，请查 episode-context 和 impact")
    rows[0] += " 剧本 " + episode_timing.summary(episode_timing.stats(ep, **timing))
    require(number or review_from is None, "--review-from 只用于已存草稿 --number")
    if number and (review_from is not None or timing.get("short_drama")):
        first = 1 if review_from is None else review_from
        rows.append(episode_timing.window_summary(draft_window(call, number, ctx["at"], timing, first)))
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
        board_basis = obj["basis"]
        source = ep
        if board_basis["snapshot"] != data["basis"]["snapshot"]:
            rows.append(f"分镜沿用旧依据 @{board_basis['at']}，按分镜实际对白复核")
            source, = call("checkout", target=target, at=board_basis["at"])["data"]["product"]["episodes"]
        stats = episode_timing.stats(source, episode_timing.board_shots(selected["product"]),
                                     shot_trials=shot_trials, target_ms=timing.get("target_ms"),
                                     short_drama=timing.get("short_drama", False))
        rows.append(board + " " + episode_timing.summary(stats))
    rows.append(render(ep, keys or sources))
    if sources and basis:
        points = [(basis["plan"], basis["planVersion"])]
        points.extend((k, basis["inputs"][k]) for k in basis["notes"] or [])
        for path, version in points[:20]:
            item = call("read", target=path, version=version)["data"]["object"]
            text = picked_note(dict(object=item), (basis.get("noteLines") or {}).get(path))
            if path == basis["plan"]:
                lines = text.split("\n")
                lo, hi = basis.get("lines") or (1, len(lines))
                selected = [line for line in lines[lo-1:hi] if not line.strip().startswith("@约束")]
                selected.extend(lines[i-1] for i in basis.get("constraintLines") or [])
                text = "\n".join(selected)
            rows.append(f"{path} v{version} " + text[:240] + ("…（节选）" if len(text) > 240 else ""))
        if len(points) > 20:
            rows.append(f"已列 20/{len(points)} 份创作依据，余项按路径和版本回读")
    if sources and ctx["sourceCount"]:
        rows.append(f"原依据摘录 {len(ctx['sources'])}/{ctx['sourceCount']} 段，按首次引用列出")
        for src in ctx["sources"]:
            flags = [k for k in ("pending","stale","truncated","viaStale") if src.get(k)]
            rows.append(f"{src['key']} v{src['version']} ← {src['via']} {src['text']}" +
                        (" [" + ",".join(flags) + "]" if flags else ""))
    return "\n".join(rows)


def assemble(call, supplied, count, title, record, timing=None, tail_from=None, first=1):
    """Build a package only. Keep the drafts pinned across preview, submit and candidate adoption."""
    require(first > 0 and count > 0 and title.strip(), "请指定正起始集号、集数和剧名")
    last = first + count - 1
    if tail_from is not None:
        require(first <= tail_from <= last, "--tail-from 需指定成稿中的收尾起始集")
    book = checked_book(call, supplied["data"]["basis"], supplied) if supplied is not None else None
    status = call("status")
    require(not status["data"]["diagnostics"], "请核对项目诊断")
    pending = {f["path"] for f in status["data"]["files"]}
    episodes, uses, issues, dependencies = [], [], [], {}
    timing_review = []
    cited, selected = [], {}
    history = {digest(book["data"]["basis"]):book} if book is not None else {}
    for n in range(first, last+1):
        path = draft_path(n)
        require(path not in pending, f"{path} 有未同步修改")
        data = read_note(call, path, status["commit"])
        # Validate each draft at its own checkout, even when another checkout
        # has the same visible text. Never replace the saved historical pins.
        body = decode(data["object"]["fields"]["text"])
        source = None
        if "basis" in body:
            require(book is not None, f"第{n}集直接引用了小说段落，汇总请提供原检出文件")
            original = body["basis"]
            require(original["target"] == book["data"]["basis"]["target"], f"第{n}集引用了另一部小说")
            ident = digest(original)
            if ident not in history:
                history[ident] = checked_book(call, original, None)
            source = history[ident]
            region = body["selection"]
            keys = prepare.selected_keys(source, region.get("chapters"), region.get("paragraphs"))
            ids = body["planning"].get("sourceIds", {})
            require(set(ids) == set(keys), f"第{n}集选区和原始取材对象不符")
            if source is not book:
                require(check_current_source(call, source, keys) == ids, f"第{n}集的原始依据有变化")
            for key in keys:
                require(selected.setdefault(key,ids[key]) == ids[key], f"第{n}集取材身份有变化 {key}")
            cited.append(n)
        episodes.append(draft(data, source, n, assembling=True))
        # Keep operational measurements out of the public screenplay.
        plan = body.get("planning", {})
        inputs, changes = timing_for_episode(episodes[-1], timing, plan.get("targetMs"), plan.get("trial"),
                                              plan.get("budget"))
        if any(inputs.get(k) for k in ("target_ms", "trial_ms", "scene_ms")) or changes:
            stats = episode_timing.stats(episodes[-1], **inputs)
            timing_review.append(f"第{n}集 " + "，".join([episode_timing.summary(stats), *changes]))
        uses.append(pin(data))
        review = data.get("draftReview", {})
        if review.get("needsReview") or review.get("untracked") or not review:
            issues.append(f"第{n}集 " + "、".join(review.get("changed", ["未登记规划依据"])))
        else:
            planning = decode(data["object"]["fields"]["text"])["planning"]
            if planning.get("previous"):
                _, earlier = formal_previous(call, n, planning["previous"])
                for item in earlier:
                    dependencies[item["target"]] = item
            for key in [planning["plan"], *planning["inputs"]]:
                if key not in dependencies:
                    dependencies[key] = pin(read_note(call, key, status["commit"]))
    require(book is None or cited, "没有直接引用小说的段落，请省略检出文件和提交时的 basisFile")
    # Report duplicate keys and invalid structure even when a plan is stale.
    if issues:
        prepare.prepare(book, dict(title=title, episodes=episodes), expected="screenplay/1")
        raise ValueError("汇总前请核对依据，按版本 --revise 修订或确认沿用原文：" + "；".join(issues))
    linked = {x["target"] for x in uses}
    uses.extend(v for k, v in dependencies.items() if k not in linked)
    note = dict(path=record, text=f"《{title}》按集号汇总第 {first} 至 {last} 集，创作依据见对应草稿版本。",
                outputs=[ep["key"] for ep in episodes], uses=uses)
    package, report = prepare.prepare(book, dict(title=title, episodes=episodes, records=[note]),
                                      expected="screenplay/1", timing=timing)
    basis = {"basis": book["data"]["basis"]} if book is not None else {}
    if book:
        package["sourceKeys"] = list(selected)
        require(check_current_source(call, book, list(selected)) == selected, "汇总检出与各集取材对象不符")
    check = call("preview", mode="create", **basis, **package)
    require(check["commit"] == status["commit"], "汇总期间项目已变动，请复核")
    summary = (f"{count}集 总块数{report['blocks']} 直接引用小说{report['sourceLinks']}处 "
               f"预览通过，尚未提交" + ("，提交带原 basisFile" if cited else "，提交省略 basisFile"))
    if first != 1:
        summary += f"。独立汇总第{first}至{last}集，未复制前稿"
    if book and book.get("otherChanges"):
        summary += "\n原著选区外有变化，保留原依据。示例 " + "、".join(book["otherChanges"])
    if len(history)>1:
        summary += f"\n已核对 {len(history)} 次同一原著检出，各集原依据保留在草稿中"
    if timing and timing.get("target_ms") is not None:
        summary += f"\n单集目标 {timing['target_ms']} 毫秒"
    for line in timing_review:
        summary += "\n" + line
    for window in report.get("paceWindows", []):
        summary += "\n" + episode_timing.window_summary(dict(window, first=first, last=last))
    if tail_from is not None:
        tail = episode_timing.pace_window(dict(enumerate(report["episodeStats"],first)), tail_from, last)
        summary += "\n收尾 " + episode_timing.window_summary(tail)
        summary += f"。占成稿 {last-tail_from+1}/{count} 集（{(last-tail_from+1)/count:.1%}）"
    return summary, package


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    commands = parser.add_subparsers(dest="command", required=True)
    c = commands.add_parser("context", help="由已存规划和记忆加载本集，可补读小说素材")
    c.add_argument("book", nargs="?", type=Path, help="仅需补读小说章段时提供检出文件")
    c.add_argument("number", type=int)
    choice = c.add_mutually_exclusive_group()
    choice.add_argument("--chapters")
    choice.add_argument("--paragraphs")
    c.add_argument("--previous-episode", help="显式选择已采用的上集对象 ID，核对集序及完整版本")
    c.add_argument("--plan-lines", type=int, nargs=2)
    c.add_argument("--config", help="自定义配置路径，默认沿用已保存的唯一选择")
    c.add_argument("--plan", help="自定义规划路径，默认沿用已保存的唯一选择")
    c.add_argument("--note-lines", nargs=3, action="append", default=[], metavar=("PATH", "FIRST", "LAST"),
                   help="仅采用此笔记的连续行，含首尾，从 1 开始。不同笔记可重复")
    c.add_argument("--note", action="append", default=[], help="采用的内部方案或记忆路径，锁定版本，可重复")
    c.add_argument("--reference", action="append", default=[], help="仅供阅读的内部笔记，不作为写作依据")
    c.add_argument("--drop-note", action="append", default=[], help="仅修订时明确放弃一份原笔记")
    c.add_argument("--after", type=int, default=0)
    c.add_argument("--seen", type=Path, help="仅同一对话刚复盘过的上集 save 回执")
    c.add_argument("--out", required=True, help="作品外的新文件或已有目录 DIR/，目录模式自动取名")
    c.add_argument("--revise", type=int, help="已核对的内部草稿版本，修订时才传")
    s = commands.add_parser("save", help="保存本集内部草稿并核对，默认仅新建")
    s.add_argument("--revise", type=int, help="修订时再次确认原版本号")
    s.add_argument("context", type=Path)
    s.add_argument("episode", type=Path)
    s.add_argument("--request-id", required=True)
    s.add_argument("--format", choices=("agent", "json"), default="agent",
                   help="默认显示核验和库内正文。json 仅输出与 --out 相同的核验回执")
    s.add_argument("--out", help="供下一集复用的核验回执。指定作品外的新文件或已有目录 DIR/")
    s.add_argument("--keys", action="store_true")
    s.add_argument("--with-lock", metavar="ACTOR", help="本次保存自动领120秒短锁，核验或失败后释放，不能与已有会话同用")
    s.add_argument("--cite", nargs=2, action="append", default=[], metavar=("KEY", "PATH"),
                   help="将 --note 笔记限定到集、场或内容块短名，可重复。默认整集")
    s.add_argument("--clear-target", action="store_true", help="仅修订时明确取消原单集目标，与 --target-ms 互斥")
    episode_timing.options(s)
    r = commands.add_parser("read", help="复盘已保存的草稿或已采用单集")
    which = r.add_mutually_exclusive_group(required=True)
    which.add_argument("--number", type=int)
    which.add_argument("--target")
    r.add_argument("--keys", action="store_true")
    r.add_argument("--sources", action="store_true", help="按保存版本查规划、记忆与直引段落，标出待核和截断")
    r.add_argument("--board", help="明确选用本集的一份分镜 ID")
    episode_timing.options(r, board=True)
    for cmd in (s, r):
        cmd.add_argument("--review-from", type=int, help="从指定集到本集汇总草稿发声字数")
        cmd.add_argument("--trial-ms", type=int, help="整集实测试读毫秒数。save 记入本版内部草稿，read 只作本次对照")
        cmd.add_argument("--trial-scope", choices=("speech", "performance"),
                         help="本次计时范围。speech 只计发声，performance 包括动作、停顿和静默")
        cmd.add_argument("--scene-ms", nargs=2, metavar=("场次短名", "毫秒"), action="append",
                         help="逐场预计时长，可重复指定不同场次。只适用于本版剧本，不作为试读实测")
    a = commands.add_parser("assemble", help="按集号组装并预览，不提交")
    a.add_argument("book", nargs="?", type=Path, help="仅有 from 段落直引时传原检出文件")
    a.add_argument("--first", type=int, default=1, help="独立汇总的起始草稿集号，--count 仍为本次集数")
    a.add_argument("--count", type=int, required=True)
    a.add_argument("--title", required=True)
    a.add_argument("--record", required=True, help="新内部 Markdown 路径，用以绑定汇总所用的草稿版本")
    a.add_argument("--out", required=True, help="作品外的新文件或已有目录 DIR/，目录模式自动取名")
    episode_timing.options(a)
    a.add_argument("--tail-from", type=int, help="按成稿实际起始集单看收尾")
    args = parser.parse_args()
    try:
        dest = None
        if getattr(args, "out", None) is not None:
            auto = args.out.endswith(os.sep)
            path = Path(args.out)
            if auto:
                path /= "studio-" + secrets.token_hex(8) + ".json"
            dest = output_path(args.project, path)
        with studio(args.project, getattr(args, "with_lock", None)) as call:
            if args.command == "context":
                require(bool(args.book) == (args.chapters is not None or args.paragraphs is not None),
                        "补读原文请同时提供检出文件和章节或段落范围，否则只传集号")
                book = load(args.book) if args.book else None
                basis = book["data"]["basis"] if args.book else None
                project = basis["project"] if args.book else call("brief")["data"]["project"]
                ranges = {}
                for path, lo, hi in args.note_lines:
                    require(path not in args.note and path not in ranges, "同一笔记请选择整份或一段连续行")
                    ranges[path] = [int(lo), int(hi)]
                spec = dict(number=args.number, project=project, basis=basis, chapters=args.chapters,
                            paragraphs=args.paragraphs, lines=args.plan_lines, after=args.after,
                            config=args.config, plan=args.plan, notes=list(dict.fromkeys([*args.note, *ranges])), noteLines=ranges,
                            revise=args.revise, dropNotes=args.drop_note, previousEpisode=args.previous_episode)
                text, value = context(call, book, spec, load(args.seen) if args.seen else None, args.reference)
            elif args.command == "save":
                text, value = save(call, load(args.context), load(args.episode), args.request_id, args.keys,
                                   episode_timing.settings(args), args.revise, args.cite, args.review_from, args.clear_target)
            elif args.command == "read":
                text = review(call, args.number, args.target, args.keys, args.board, episode_timing.settings(args), args.sources, args.review_from)
            else:
                text, value = assemble(call, load(args.book) if args.book else None, args.count, args.title,
                                       args.record, episode_timing.settings(args), args.tail_from, args.first)
        if dest:
            write_new(dest, value)
            if auto:
                print("studio output " + encode(str(dest)), file=sys.stderr)
        print(encode(value) if args.command == "save" and args.format == "json" else text)
    except (ValueError, OSError, KeyError, TypeError, AttributeError, IndexError) as exc:
        print(f"{args.command} 失败　{exc}", file=sys.stderr)
        if args.command == "save":
            print(f"如提交结果不明，先查 receipt 请求号 {args.request_id}，核对后再继续。", file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
