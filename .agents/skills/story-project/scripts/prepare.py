"""Assemble a screenplay draft, optionally citing a novel, or a storyboard against a checked-out episode.

Offline. No CLI execution, session access, inference, or project writes.
"""
import argparse
import copy
from datetime import datetime, timezone
import json
from pathlib import Path
import sys

import episode_timing


class InvalidCue(ValueError):
    def __init__(self, message, path):
        super().__init__(message)
        self.path = path


def require(ok, message):
    if not ok:
        raise ValueError(message)


def read(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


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
    "screenplay/1": ("storyboard/1", "shots", {"omit"}),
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


def paragraph_ranges(numbers):
    spans = []
    for n in sorted(set(numbers)):
        if spans and spans[-1][1] + 1 == n:
            spans[-1][1] = n
        else:
            spans.append([n, n])
    return ",".join(str(lo) if lo == hi else f"{lo}-{hi}" for lo, hi in spans)


def screenplay(raw, plan, report, timing, full):
    paras = {p["key"] for c in raw["chapters"] for p in c["paragraphs"]} if raw is not None else set()
    used, keys, links = set(), set(), []
    added, stats, outside = [], [], {}
    text(plan, "title")
    for ep in plan["episodes"]:
        validate_episode(ep)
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
        row = episode_timing.estimate(ep, **timing)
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
        report["paceWindows"] = [episode_timing.pace_window(by_number, n, min(n+9, len(stats)))
                                 for n in range(1, len(stats)+1, 10)]
    return dict(product=dict(plan, format="screenplay/1"), links=links)


CHANNELS = dict(dialogue="audio", narration="audio", sound="audio", subtitle="subtitles")


def storyboard(raw, plan, report, timing):
    scenes = raw["episodes"][0]["scenes"]
    scene_keys = {s["key"] for s in scenes}
    blocks = {b["key"]: b for s in scenes for b in s["blocks"]}
    places = {b["key"]: s["key"] for s in scenes for b in s["blocks"]}
    sequence = {key: i for i, key in enumerate(blocks)}
    last_cue = {}
    covered, ranges, cuts = set(), {}, set()
    previous = {}
    warnings = []
    omitted = plan.pop("omit", {})
    require(isinstance(omitted, dict), "omit 应为内容块 key 到理由的映射")
    for key in omitted:
        require(key in blocks, f"omit 指向未知内容 {key}")
        text(omitted, key)
    for shot_index, shot in enumerate(plan["shots"]):
        k = key_of(shot, cuts)
        scene = shot["scene"]
        require(scene in scene_keys, f"{k} 场次不在本集 {scene}")
        ms = shot["durationMs"]
        require(type(ms) is int and ms > 0, f"{k} 需要正整数毫秒数")
        for field in ("start", "action", "end"):
            text(shot, field)
        for field in ("size", "angle", "move"):
            if field in shot:
                text(shot, field)
        require("visual" not in shot, f"{k} 用 start、action、end 编排画面")
        extra = shot.setdefault("extra", {})
        require(isinstance(extra, dict), f"{k} extra 应为对象")
        require(not {"start", "action", "end"}.intersection(extra), f"{k} 重复定义起止动作")
        if "purpose" in shot:
            extra["purpose"] = shot.pop("purpose")
        if "continuity" in shot:
            current = shot.pop("continuity")
            require(isinstance(current, dict), k + ' 的 continuity 需要 in 和 out，例如 {"in":{"门":"开"},"out":{"门":"关"}}')
            for side in ("in", "out"):
                require(isinstance(current.get(side), dict), f"{k} 缺少 continuity.{side}")
            for name, value in current["in"].items():
                if name in previous and previous[name] != value:
                    warnings.append(f"{k} 核查 {name} 从 {previous[name]} 到 {value} 的衔接")
            previous.update(current["out"])
            extra["continuity"] = current
        if not extra:
            del shot["extra"]
        for field in ("sources", "audio", "subtitles"):
            require(isinstance(shot.get(field, []), list), f"{k} 的 {field} 应为数组")
        for source in shot.get("sources", []):
            require(source in blocks, f"{k} 未知画面依据 {source}")
            if places[source] != scene:
                warnings.append(f"{k} 跨场引用画面 {source}")
            require(blocks[source]["kind"] not in CHANNELS, f"{k} 请将 {source} 放到声音或字幕栏")
            covered.add(source)
        for channel in ("audio", "subtitles"):
            for cue_index, cue in enumerate(shot.get(channel, [])):
                require(isinstance(cue, dict), f"{k} 的 {channel} 需要对象")
                if "text" in cue:
                    require(set(cue) <= {"text", "extra"}, f"{k} 自写内容不能混用 use 或 span")
                    text(cue, "text")
                    continue
                source = text(cue, "use")
                if source not in blocks or CHANNELS.get(blocks[source]["kind"]) != channel:
                    raise InvalidCue(f"{k} 的 {channel} 不能引用 {source}",
                                     f"/shots/{shot_index}/{channel}/{cue_index}/use")
                if places[source] != scene:
                    warnings.append(f"{k} 核查跨场声音或字幕 {source}")
                last = last_cue.get(channel)
                if last is not None and sequence[source] < sequence[last]:
                    warnings.append(f"{k} 核查 {channel} 在 {last} 后回到 {source} 的顺序")
                last_cue[channel] = source
                n = len(blocks[source]["text"])
                span = cue.get("span", [0, n])
                if not (isinstance(span, list) and len(span) == 2 and
                        all(type(offset) is int for offset in span) and 0 <= span[0] < span[1] <= n):
                    raise InvalidCue(f"{k} 非法片段 {source}，原文长度 {n} 个 Unicode 码点（含标点），"
                                     f"span 需为整数对 [start,end]，左闭右开，0 <= start < end <= {n}",
                                     f"/shots/{shot_index}/{channel}/{cue_index}/span")
                a, b = span
                ranges.setdefault(source, []).append((a, b))
                covered.add(source)
    for key, intervals in ranges.items():
        end = 0
        for a, b in intervals:
            require(a == end, f"{key} 的声音或字幕在第 {end} 字后缺漏、重复或乱序")
            end = b
        require(end == len(blocks[key]["text"]), f"{key} 最后一个片段没有覆盖结尾")
    require(not set(omitted).intersection(covered), "已使用的内容不能同时标为略过")
    missing = sorted(set(blocks) - covered - set(omitted))
    require(not missing, "尚未落镜或说明略过理由 " + ", ".join(missing))
    report.update(episode_timing.estimate(raw["episodes"][0], plan["shots"], **timing))
    report.update(shots=len(cuts), coveredBlocks=len(covered), omitted=omitted, warnings=warnings + report["warnings"])
    return dict(product=dict(plan, format="storyboard/1"))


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
        if report["omitted"]:
            require(records, "请在 records 中提供一份内部记录，承载本次未拍内容的理由")
            notes = report["omitted"]
            records[0]["text"] += "\n\n## 本版未拍内容\n\n" + "\n".join(
                f"- {k}　{reason}" for k, reason in notes.items())
            records[0]["sources"] = list(dict.fromkeys(records[0].get("sources", []) + list(notes)))
    if output == "storyboard/1" or result["links"] or any(r.get("sources") for r in records):
        result["sourceBasis"] = checkout["data"]["basis"]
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
    text(episode, "title")
    attributes(episode, "summary")
    # Individual episodes may be stored as JSON notes before the CLI sees the whole product.
    for scene in episode["scenes"]:
        require(isinstance(scene, dict) and set(scene) <= {"key", "location", "time", "setting", "cast", "blocks", "extra"},
                "请只提供剧本场次")
        for field in ("location", "time", "setting"):
            text(scene, field)
        attributes(scene)
        require(isinstance(scene.get("cast"), list) and all(isinstance(v, str) and v.strip() for v in scene["cast"]),
                "场次 cast 需要演员名数组")
        require(isinstance(scene.get("blocks"), list) and scene["blocks"], "场次缺少内容块")
        for block in scene["blocks"]:
            require(isinstance(block, dict) and set(block) <= {"key", "kind", "text", "speaker", "delivery",
                                                             "tone", "extra", "from"}, "请只提供剧本内容块")
            require(text(block, "kind") in {*CHANNELS, "action", "transition"}, "未知剧本内容块类型")
            text(block, "text")
            attributes(block, "speaker", "delivery", "tone")
            origins = block.get("from", [])
            require(isinstance(origins, list) and all(isinstance(k, str) and k.strip() for k in origins),
                    "from 需要段落短名数组")
            if block["kind"] == "dialogue":
                text(block, "speaker")


def draft_request(checkout, episode, number, request_id, chapters, paragraphs, timing=None):
    """Prepare one new internal draft. Never infer an overwrite or a new basis."""
    require(type(number) is int and number > 0 and request_id and request_id.strip(), "请提供正集号和 --request-id")
    title = checkout["data"]["product"]["title"] if checkout is not None else episode["title"]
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
        edit["refs"] = [dict(kind="about", target=root["id"], version=root["version"])]
        selection = {"chapters": chapters} if chapters else {"paragraphs": paragraphs} if paragraphs else {"all": True}
        payload = {"basis": source["basis"], "selection": selection, "episode": episode}
    edit["set"] = dict(text=json.dumps(payload, ensure_ascii=False, separators=(",", ":")))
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
    episode_timing.options(parser)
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
        if isinstance(exc, InvalidCue):
            error["path"] = exc.path
        print(json.dumps(dict(ok=False, error=error), ensure_ascii=False), file=sys.stderr)
        raise SystemExit(1)


if __name__ == "__main__":
    main()
