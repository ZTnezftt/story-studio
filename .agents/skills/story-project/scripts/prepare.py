"""Assemble a screenplay draft, optionally citing a novel, or a storyboard against a checked-out episode.

Offline. No CLI execution, session access, inference, or project writes.
"""
import argparse
import copy
from decimal import Decimal, InvalidOperation
from datetime import datetime, timezone
import json
from pathlib import Path
import sys

import episode_timing


class InvalidField(ValueError):
    def __init__(self, message, path):
        super().__init__(message)
        self.path = path


def require(ok, message):
    if not ok:
        raise ValueError(message)


def decode(raw):
    def unique(pairs):
        obj = dict(pairs)
        require(len(obj) == len(pairs), "JSON 有重复字段")
        return obj

    def number(token):
        try:
            exact, x = Decimal(token), float(token)
        except (InvalidOperation, OverflowError):
            raise ValueError("JSON 数字无法无损转换") from None
        require(exact.is_finite() and Decimal(str(x)) == exact, "JSON 数字无法无损转换")
        return x

    return json.loads(raw, object_pairs_hook=unique, parse_float=number, parse_constant=number)


def read(path):
    return decode(path.read_text(encoding="utf-8-sig"))


def text(obj, key):
    value = obj.get(key)
    require(isinstance(value, str) and value.strip(), f"缺少文本 {key}")
    return value


def key_of(obj, seen):
    key = text(obj, "key")
    require(key not in seen, f"重复 key {key}")
    seen.add(key)
    return key


def selection(spec, count):
    if not spec:
        return set(range(count))
    selected = set()
    for section in spec.split(","):
        parts = section.split("-")
        lo, hi = int(parts[0]), int(parts[-1])
        require(len(parts) <= 2 and 1 <= lo <= hi <= count, f"取材范围越界 {section}")
        selected.update(range(lo - 1, hi))
    return selected


# Each supported checkout has one possible new product. The creating Skill
# has no part in choosing the schema or establishing the input version.
PRODUCTS = {
    "novel/1": ("screenplay/1", "episodes", {"title", "synopsis"}),
    "screenplay/1": ("storyboard/2", "scenes", set()),
}


def extract(checkout, chapters=None, paragraphs=None, expected=None):
    data = checkout["data"]
    basis, root = data["basis"], data["object"]
    require(checkout.get("ok") is True and basis.get("snapshot") and root["id"] == basis["target"],
            "请提供原始 checkout 回执")
    p = data["product"]
    require(p["format"] in PRODUCTS, "请检出小说或已采用的单集剧本")
    if expected is not None:
        require(expected == PRODUCTS[p["format"]][0], f"{expected} 的检出输入不匹配")
    if p["format"] == "novel/1":
        require(root["kind"] == "novel", "请 checkout 小说根 ID")
        require(not (chapters and paragraphs), "按章或按全书段序选择一种选区")
        if paragraphs:
            count = sum(len(c["paragraphs"]) for c in p["chapters"])
            keep = selection(paragraphs, count)
            clipped, offset = [], 0
            for chapter in p["chapters"]:
                rows = chapter["paragraphs"]
                subset = [row for i, row in enumerate(rows, offset) if i in keep]
                if subset:
                    clipped.append(dict(chapter, paragraphs=subset))
                offset += len(rows)
            return dict(p, chapters=clipped)
        selected = selection(chapters, len(p["chapters"]))
        return dict(p, chapters=[c for i, c in enumerate(p["chapters"]) if i in selected])
    require(not chapters and not paragraphs and len(p["episodes"]) == 1
            and root["kind"] == "episode", "请 checkout 单集 ID")
    return p


def selected_keys(checkout, chapters, paragraphs):
    selected = extract(checkout, chapters, paragraphs, expected="screenplay/1")
    return [p["key"] for c in selected["chapters"] for p in c["paragraphs"]]


def paragraph_ranges(numbers):
    spans = []
    for n in sorted(set(numbers)):
        if spans and spans[-1][1] + 1 == n:
            spans[-1][1] = n
        else:
            spans.append([n, n])
    return ",".join(str(lo) if lo == hi else f"{lo}-{hi}" for lo, hi in spans)


def episode_nodes(episode, n):
    yield f"ep{n}", episode
    for j, scene in enumerate(episode["scenes"], 1):
        name = f"ep{n}_s{j}"
        yield name, scene
        for k, block in enumerate(scene["blocks"], 1):
            yield f"{name}_b{k}", block


def assign_keys(episodes, first=1):
    """Assign missing keys only. Explicit anchors always take precedence."""
    nodes = []
    for n, episode in enumerate(episodes, first):
        validate_episode(episode)
        nodes.extend(episode_nodes(episode, n))
    used, generated = set(), {}
    for _, node in nodes:
        if "key" in node:
            key_of(node, used)
    for name, node in nodes:
        if "key" in node:
            continue
        key, suffix = name, 1
        while key in used:
            suffix += 1
            key = f"{name}_{suffix}"
        node["key"] = generated[name] = key
        used.add(key)
    return generated


def screenplay(raw, plan, report, timing, full):
    paras = {p["key"] for c in raw["chapters"] for p in c["paragraphs"]} if raw is not None else set()
    used, keys, links = set(), set(), []
    added, stats, outside = [], [], {}
    text(plan, "title")
    generated = assign_keys(plan["episodes"])
    if generated:
        report["generatedKeys"] = generated
    for ep in plan["episodes"]:
        key_of(ep, keys)
        before, missing, count = len(links), len(added), 0
        for scene in ep["scenes"]:
            key_of(scene, keys)
            for block in scene["blocks"]:
                count += 1
                key = key_of(block, keys)
                origins = block.pop("from", [])
                require(raw is not None or not origins, f"{key} 未选择原文素材，请省略 from 或先选章段核实引用")
                if not origins:
                    added.append(key)
                for source in dict.fromkeys(origins):
                    if source not in paras:
                        outside.setdefault(source, []).append(key)
                        continue
                    links.append(dict(owner=key, kind="adapted_from", target=source))
                    used.add(source)
        row = episode_timing.stats(ep, **timing)
        row.update(blocks=count, linkedBlocks=count - (len(added) - missing), sourceLinks=len(links) - before)
        stats.append(row)
    if outside:
        positions = {p["key"]: i for i, p in enumerate(
            (p for c in full["chapters"] for p in c["paragraphs"]), 1)}
        missing = [k for k in outside if k not in positions]
        more = [k for k in outside if k in positions]
        errors = []
        if missing:
            errors.append("段落不存在，核对原检出短名 " + "、".join(
                f"{k}（{','.join(outside[k])}）" for k in missing))
        if more:
            errors.append("取材超出选区 " + "、".join(
                f"{k}（{','.join(outside[k])}）" for k in more))
            errors.append("确认授权后只补读 --paragraphs " + paragraph_ranges(positions[k] for k in more)
                          + "，核对后合并原范围重取 context。勿直接扩到全书")
        raise ValueError("。".join(errors))
    total = sum(r["blocks"] for r in stats)
    report.update(episodes=len(plan["episodes"]), sourceParagraphs=len(paras),
                  blocks=total, linkedBlocks=total - len(added), sourceLinks=len(links), episodeStats=stats,
                  linkedParagraphs=len(used), unlinkedBlocks=added)
    if timing.get("short_drama"):
        by_number = dict(enumerate(stats, 1))
        report["paceWindows"] = [episode_timing.pace_window(by_number, 1, len(stats))]
    return dict(product=dict(plan, format="screenplay/1"), links=links)


def storyboard(raw, plan, report, timing):
    episode, = raw["episodes"]
    scene_keys = {s["key"] for s in episode["scenes"]}
    blocks = {b["key"]: b for s in episode["scenes"] for b in s["blocks"]}
    keys, issues = set(), []

    def check(ok, path, message):
        if not ok:
            raise InvalidField(message, path)

    def fields(row, allowed, path):
        check(isinstance(row, dict), path, "应为对象")
        for name in row:
            check(name in allowed, path + "/" + name, f"分镜不支持 {name}")

    def words(row, required, optional, path):
        for name in required | (optional & row.keys()):
            value = row.get(name)
            check(isinstance(value, str) and value.strip(), path + "/" + name, f"{name} 需为非空文本")
        if "key" in row:
            check(row["key"] not in keys, path + "/key", f"重复 key {row['key']}")
            keys.add(row["key"])

    check(isinstance(plan.get("extra", {}), dict), "/extra", "extra 应为对象")
    elapsed = 0
    text_fields = {"key", "start", "action", "end", "size", "angle", "move", "sound", "notes"}
    for i, scene in enumerate(plan["scenes"]):
        base = f"/scenes/{i}"
        fields(scene, {"key", "scene", "shots", "scriptScenes"}, base)
        words(scene, {"scene"}, {"key"}, base)
        check(isinstance(scene.get("shots"), list), base+"/shots", "shots 应为数组")
        targets = scene.get("scriptScenes", [])
        check(isinstance(targets, list), base+"/scriptScenes", "scriptScenes 应为数组")
        for j, target in enumerate(targets):
            check(isinstance(target, str) and target in scene_keys, f"{base}/scriptScenes/{j}", "无效场次")
            check(target not in targets[:j], f"{base}/scriptScenes/{j}", "重复场次")
        if not scene["shots"]:
            issues.append(dict(issue="emptyScene", path=base))
        for j, shot in enumerate(scene["shots"]):
            path = f"{base}/shots/{j}"
            fields(shot, text_fields | {"duration", "audio", "extra", "links"}, path)
            words(shot, set(), text_fields, path)
            check(isinstance(shot.get("extra", {}), dict), path+"/extra", "extra 应为对象")
            if not any(k in shot for k in ("start", "action", "end")):
                issues.append(dict(issue="missingPicture", path=path))
            if "duration" in shot:
                try:
                    elapsed += episode_timing.milliseconds(shot["duration"])
                    if elapsed > episode_timing.MAX_MS:
                        raise ValueError("整稿超出可精确表示的毫秒数")
                except ValueError as exc:
                    raise InvalidField(str(exc), path+"/duration") from exc
            audio = shot.get("audio", [])
            check(isinstance(audio, list), path+"/audio", "audio 应为数组")
            for k, cue in enumerate(audio):
                pos = f"{path}/audio/{k}"
                fields(cue, {"speaker", "text", "note"}, pos)
                words(cue, {"text"}, {"speaker", "note"}, pos)
                if "speaker" not in cue:
                    issues.append(dict(issue="unknownSpeaker", path=pos, text=cue["text"]))
            links = shot.get("links", [])
            check(isinstance(links, list), path+"/links", "links 应为数组")
            decisions = {}
            for k, link in enumerate(links):
                pos = f"{path}/links/{k}"
                fields(link, {"kind", "target", "cue"}, pos)
                kind, target = link.get("kind"), link.get("target")
                check(kind in ("added","unlinked","source","scene","audio"), pos+"/kind", "关联类型无效")
                if kind in ("added","unlinked"):
                    check("target" not in link, pos+"/target", "此决定不指定目标")
                else:
                    check(isinstance(target,str) and target in (scene_keys if kind=="scene" else blocks),
                          pos+"/target", "关联目标不在本集")
                if kind == "audio":
                    check(blocks[target]["kind"] in ("dialogue","narration"), pos+"/target", "请关联对白或旁白")
                if "cue" in link or kind == "audio":
                    cue = link.get("cue")
                    check(kind not in ("source","scene") and type(cue) is int and 0 <= cue < len(audio),
                          pos+"/cue", "需填写本镜声音序号，从 0 开始")
                check(link not in links[:k], pos, "重复关联")
                cue = link.get("cue")
                decision = kind if kind in ("added", "unlinked") else "confirmed"
                check(decisions.get(cue, decision) == decision, pos+"/kind", "同一项的关联决定冲突")
                check(decisions.get(None, "confirmed") == "confirmed" and
                      not (cue is None and decision != "confirmed" and decisions),
                      pos+"/kind", "整镜新增或解除不能与其他关联混用")
                decisions[cue] = decision
    shots = episode_timing.board_shots(plan)
    report.update(episode_timing.stats(episode, shots, **timing), issues=issues)
    return dict(product=dict(plan, format="storyboard/2"))


def prepare(checkout, draft, chapters=None, paragraphs=None, expected=None, timing=None):
    if checkout is None:
        require(expected == "screenplay/1" and chapters is None and paragraphs is None,
                "不提供检出文件时只接受剧本，不指定章节或段落")
        raw = None
        output, body, optional = PRODUCTS["novel/1"]
    else:
        raw = extract(checkout, chapters, paragraphs, expected)
        output, body, optional = PRODUCTS[raw["format"]]
    require(isinstance(draft, dict), "每次只接收一份创作草稿")
    if output == "storyboard/2" and "scene" in draft:
        single = {k: v for k, v in draft.items() if k in ("key","scene","shots","scriptScenes")}
        require("scenes" not in draft, "scene 与 scenes 只选一种")
        draft = dict({k: v for k, v in draft.items() if k not in single}, scenes=[single])
    unknown = set(draft) - {"format", "extra", "records", body} - optional
    require(not unknown, f"本次只接受 {output}，请移除字段 {sorted(unknown)}")
    require(draft.get("format", output) == output, f"本次只接受 {output}")
    require(isinstance(draft.get(body), list) and draft[body], f"请交付 {output} 的 {body}")
    plan = copy.deepcopy(draft)
    records = plan.pop("records", [])
    require(isinstance(records, list), "records 应为数组")
    report = {}
    for record in records:
        text(record, "path")
        text(record, "text")
    if output == "screenplay/1":
        chapters_in_scope = raw["chapters"] if raw is not None else []
        allowed = {c["key"] for c in chapters_in_scope}
        allowed.update(p["key"] for c in chapters_in_scope for p in c["paragraphs"])
        for record in records:
            refs = record.get("sources", [])
            require(isinstance(refs, list) and set(refs) <= allowed, "笔记引用了选区外的章节或段落")
        full = checkout["data"]["product"] if checkout is not None else None
        result = screenplay(raw, plan, report, timing or {}, full)
    else:
        result = storyboard(raw, plan, report, timing or {})
    if output == "storyboard/2" or result["links"] or any(r.get("sources") for r in records):
        result["sourceBasis"] = checkout["data"]["basis"]
        # Chapter-level record references need the entire original checkout.
        # A selected paragraph list authorizes links only within that list.
        if output == "screenplay/1" and (chapters or paragraphs):
            keys = selected_keys(checkout, chapters, paragraphs)
            sources = {k for r in records for k in r.get("sources", [])}
            if sources <= set(keys):
                result["sourceKeys"] = keys
            else:
                report["wholeBookForRecords"] = True
    if records:
        result["records"] = records
    report["recordCount"] = len(records)
    return result, report


def validate_episode(episode):
    """Apply the same block rules to standalone episodes and complete screenplay drafts."""
    def attributes(obj, *optional):
        require(isinstance(obj.get("extra", {}), dict), "extra 必须是对象")
        for field in optional:
            if field in obj:
                text(obj, field)

    require(isinstance(episode, dict) and set(episode) <= {"key", "title", "summary", "scenes", "extra"},
            "只接受单个 episode 对象")
    require(isinstance(episode.get("scenes"), list) and episode["scenes"], "单集草稿缺少场次")
    attributes(episode, "key", "title", "summary")
    # Individual episodes may be stored as JSON notes before the CLI sees the whole product.
    for scene in episode["scenes"]:
        require(isinstance(scene, dict) and set(scene) <= {"key", "location", "time", "setting", "cast", "blocks", "extra"},
                "请只提供剧本场次")
        attributes(scene, "key", "location", "time", "setting")
        cast = scene.get("cast", [])
        require(isinstance(cast, list) and all(isinstance(v, str) and v.strip() for v in cast),
                "场次 cast 需要演员名数组")
        require(isinstance(scene.get("blocks"), list) and scene["blocks"], "场次缺少内容块")
        for block in scene["blocks"]:
            require(isinstance(block, dict) and set(block) <= {"key", "kind", "text", "speaker", "delivery",
                                                             "tone", "extra", "from"}, "请只提供剧本内容块")
            require(text(block, "kind") in {"dialogue", "sound", "narration", "subtitle", "action", "transition"}, "未知剧本内容块类型")
            text(block, "text")
            attributes(block, "key", "speaker", "delivery", "tone")
            origins = block.get("from", [])
            require(isinstance(origins, list) and all(isinstance(k, str) and k.strip() for k in origins),
                    "from 需要段落短名数组")


def draft_request(checkout, episode, number, request_id, chapters, paragraphs, timing=None):
    """Prepare one new internal draft. Never infer an overwrite or a new basis."""
    require(type(number) is int and number > 0 and request_id and request_id.strip(), "请提供正集号和 --request-id")
    episode = copy.deepcopy(episode)
    generated = assign_keys([episode], number)
    title = checkout["data"]["product"]["title"] if checkout is not None else episode.get("title", f"第{number}集")
    _, report = prepare(checkout, {"title": title, "episodes": [episode]},
                        chapters, paragraphs, "screenplay/1", timing)
    path = f"workspace/drafts/剧本/{number:02}.json"
    edit = dict(target=path, base=0)
    request = dict(mode="edit", requestId=request_id, edits=[edit])
    if not report["sourceLinks"]:
        payload = {"episode": episode}
    else:
        source = checkout["data"]
        root = source["object"]
        request["basis"] = source["basis"]
        request["sourceKeys"] = selected_keys(checkout, chapters, paragraphs)
        edit["refs"] = [dict(kind="about", target=root["id"], version=root["version"])]
        selection = {"chapters": chapters} if chapters else {"paragraphs": paragraphs} if paragraphs else {"all": True}
        payload = {"basis": source["basis"], "selection": selection, "episode": episode}
    edit["set"] = dict(text=json.dumps(payload, ensure_ascii=False, separators=(",", ":")))
    if generated:
        report["generatedKeys"] = generated
    report["target"] = path
    return request, report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("files", nargs="+", type=Path, metavar="文件",
                        help="[检出文件] 草稿文件 新输出路径（已存在则停止，请勿提交旧文件）。仅取摘录时只传检出文件")
    parser.add_argument("--format", choices=[p[0] for p in PRODUCTS.values()],
                        help="期望交回的产物格式，省略时按检出输入推断")
    choice = parser.add_mutually_exclusive_group()
    choice.add_argument("--chapters", help="按章序号选区，例如 1-3,6")
    choice.add_argument("--paragraphs", help="按全书段序选区，例如 2-45,50")
    parser.add_argument("--excerpt", action="store_true", help="仅输出提供给创作方的选区正文")
    parser.add_argument("--draft-request", type=int, metavar="集号", help="用单集 episode 生成新建内部草稿的请求")
    parser.add_argument("--request-id", help="本次草稿保存的唯一请求号")
    episode_timing.options(parser, board=True)
    args = parser.parse_args()
    try:
        if args.excerpt:
            require(len(args.files) == 1, "选区模式只需提供 checkout 和选区信息")
        else:
            require(len(args.files) in (2, 3), "请提供 [检出文件] 草稿文件 新输出路径")
        if len(args.files) == 2:
            require(args.format in (None, "screenplay/1"), "分镜必须提供单集检出")
            args.format = "screenplay/1"
            checkout = None
        else:
            checkout = read(args.files[0])
            require(checkout is not None, "请提供原始 checkout 回执")
        timing = episode_timing.settings(args)
        require(args.draft_request is not None or args.request_id is None, "--request-id 只用于逐集草稿")
        if args.excerpt:
            require(args.draft_request is None
                    and not any(timing.values()), "选区模式只需提供 checkout 和选区信息")
            print(json.dumps(extract(checkout, args.chapters, args.paragraphs, args.format), ensure_ascii=False, separators=(",", ":")))
            return
        draft, output = args.files[-2:]
        if args.draft_request is not None:
            require(args.format in (None, "screenplay/1"), "逐集草稿只接受剧本")
            result, report = draft_request(checkout, read(draft), args.draft_request, args.request_id,
                                           args.chapters, args.paragraphs, timing)
        else:
            result, report = prepare(checkout, read(draft), args.chapters, args.paragraphs, args.format, timing)
        with output.open("x", encoding="utf-8") as out:
            json.dump(result, out, ensure_ascii=False, indent=2)
            out.write("\n")
        print(json.dumps(report, ensure_ascii=False, separators=(",", ":")))
    except (KeyError, ValueError, TypeError, AttributeError, OSError) as exc:
        code = "PREPARE_IO" if isinstance(exc, OSError) else "INVALID_REQUEST"
        error = dict(code=code, message=f"准备失败　{exc}")
        if isinstance(exc, FileExistsError):
            try:
                stamp = output.lstat().st_mtime_ns
                error["existingMtimeNs"] = stamp
                when = datetime.fromtimestamp(stamp // 1_000_000_000, timezone.utc)
                modified = f"（修改时间 {when.isoformat()}）"
            except (OSError, OverflowError, ValueError):
                modified = "（无法读取修改时间）"
            error["path"] = str(output)
            error["message"] = f"准备失败　输出已存在 {output}{modified}。本次未生成文件，勿提交旧稿，请换新路径重试。"
        if isinstance(exc, InvalidField):
            error["path"] = exc.path
        print(json.dumps(dict(ok=False, error=error), ensure_ascii=False), file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
