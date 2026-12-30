"""Read-only estimates. They describe the supplied script or the actual board cues."""
import math
from statistics import median


def options(parser):
    parser.add_argument("--short-drama", action="store_true", help="按短剧节奏复核，默认60秒、每秒4字，仅给提示")
    parser.add_argument("--target-ms", type=int, help="单集目标毫秒数，仅供复核")
    parser.add_argument("--chars-per-second", type=float, help="本项目每秒试读字数，仅供估算")


def settings(args):
    target, rate = args.target_ms, args.chars_per_second
    if target is not None and target <= 0:
        raise ValueError("--target-ms 请填写正整数毫秒数")
    if rate is not None and not (rate > 0 and math.isfinite(rate) and math.isfinite(1000 / rate)):
        raise ValueError("--chars-per-second 请填写可用于估读的正数")
    return dict(target_ms=target, rate=rate, short_drama=args.short_drama)


def pace_window(rows, first, last):
    """Summarize the requested interval only. Never average over a missing episode."""
    missing = [n for n in range(first, last+1) if n not in rows]
    window = dict(first=first, last=last, missing=missing, warnings=[])
    if missing:
        window["warnings"].append("缺稿或无法核实第" + "、".join(map(str, missing)) + "集，未计算均值")
        return window
    sizes = [rows[n]["spokenChars"] for n in range(first, last+1)]
    floor = rows[first]["pace"]["windowFloor"]
    window.update(spokenChars=sizes, meanChars=round(sum(sizes)/len(sizes), 1), windowFloor=floor)
    if sum(sizes) < len(sizes)*floor:
        window["warnings"].append("本段低于参考线，核对事件是否提前用尽，先调整后续冲突与行动")
    return window


def window_summary(window):
    result = f"第{window['first']}至{window['last']}集"
    if "meanChars" in window:
        result += f" 均值{window['meanChars']}字，参考线{window['windowFloor']}字"
    return " ".join([result, *window["warnings"], "对照成稿记录移集、合并与欠交代的事件"])


def check_pace(stats, shots):
    # Calibrate the reference range to the declared time and reading speed.
    # Only the opted-in one-minute dialogue form supplies these defaults.
    try:
        budget = stats["targetMs"] * stats["charsPerSecond"] / 1000
    except OverflowError as exc:
        raise ValueError("时长与语速过大，无法估读") from exc
    if not math.isfinite(budget):
        raise ValueError("时长与语速过大，无法估读")
    def scale(chars):
        return math.ceil(budget * (chars / 240))
    pace = dict(targetRange=[scale(200), scale(240)], episodeFloor=scale(180), windowFloor=scale(190))
    stats["pace"] = pace
    warnings = stats["warnings"]
    if shots is None:
        if stats["spokenChars"] < pace["episodeFloor"]:
            warnings.append(f"本集低于{pace['episodeFloor']}字参考线，复核人物选择、行动与留白，勿机械补对白")
        return

    # A short pause is distinct from simultaneous action or a designed silent shot.
    read = stats["readMs"]
    gap = stats["durationMs"] - read
    pace["readGapMs"] = gap
    if read and abs(gap) * 100 > read * 15:
        warnings.append("总镜长与估读相差超过15%，核对单独动作、并行表演和停顿，勿均摊补时")
    if not read:
        warnings.append("没有可计数的原稿对白或旁白，请逐镜核对无声表演和其他声音")
    pauses = [row["key"] for row in stats["timeline"] if row["spokenChars"]
              and row["endMs"]-row["startMs"]-row["readMs"] > 800]
    pace["pauseShots"] = pauses
    if pauses:
        warnings.append(f"{len(pauses)}镜比有声试读多出的时间超过0.8秒，请复核动作和反应")
    signatures = {}
    one_to_one = []
    for shot in shots:
        extra = shot.get("extra", {})
        picture = tuple(shot.get(k) or extra.get(k) or "" for k in ("start", "action", "end"))
        if not any(picture):
            picture = (shot.get("visual", ""),)
        if any(picture):
            signatures.setdefault(picture, []).append(shot["key"])
        sources = set(shot.get("sources", []))
        sources.update(c["use"] for channel in ("audio", "subtitles")
                       for c in shot.get(channel, []) if "use" in c)
        if len(sources)==1:
            one_to_one.extend(sources)
    pace["repeatedPictures"] = [keys for keys in signatures.values() if len(keys)>1]
    pace["oneBlockPerShot"] = len(shots)>1 and len(set(one_to_one))==len(shots)
    if pace["repeatedPictures"]:
        warnings.append("有相同画面描述，检查重复构图是否有意，逐镜复核开场、转折和揭晓")
    if pace["oneBlockPerShot"]:
        warnings.append("每镜各对应一个不同内容块，复核连续短句能否合镜以及关键反应是否需要切开")


def estimate(episode, shots=None, target_ms=None, rate=None, short_drama=False):
    """Spans use code point offsets. Remove punctuation only after slicing."""
    if short_drama:
        target_ms = 60000 if target_ms is None else target_ms
        rate = 4 if rate is None else rate
    blocks = {b["key"]: b for scene in episode["scenes"] for b in scene["blocks"]}
    warnings = []
    result = dict(key=episode["key"], warnings=warnings)

    def count(row, cues):
        dialogue, narration = 0, 0
        for cue in cues:
            if "use" not in cue:
                continue  # Extra sounds have no specified speaker or kind.
            block = blocks[cue["use"]]
            if block["kind"] not in ("dialogue", "narration"):
                continue
            text = block["text"]
            start, end = cue.get("span", (0, len(text)))
            chars = sum(c.isalnum() for c in text[start:end])
            if block["kind"] == "dialogue":
                dialogue += chars
            else:
                narration += chars
        row.update(dialogueChars=dialogue, narrationChars=narration)

    def total(row):
        n = row["dialogueChars"] + row["narrationChars"]
        row["spokenChars"] = n
        if rate is not None:
            read_ms = n * 1000 / rate
            if not math.isfinite(read_ms):
                raise ValueError("--chars-per-second 太小，无法估读")
            row["readMs"] = math.ceil(read_ms)

    if target_ms is not None:
        result["targetMs"] = target_ms
    if rate is not None:
        result["charsPerSecond"] = rate
    if shots is None:
        count(result, (dict(use=key) for key in blocks))
    else:
        elapsed, timeline, long_shots, speeds = 0, [], [], []
        for shot in shots:
            key, ms = shot["key"], shot["durationMs"]
            row = dict(key=key, startMs=elapsed, endMs=elapsed + ms)
            count(row, shot.get("audio", []))
            total(row)
            speed = row["spokenChars"] * 1000 / ms
            speeds.append(speed)
            row["requiredCharsPerSecond"] = round(speed, 2)
            if (target_ms is not None and ms > target_ms) or ms >= 3600000:
                long_shots.append(key)
                warnings.append(f"{key} 单镜 {ms} 毫秒，请核对长镜意图和时间单位")
            if row.get("readMs", 0) > ms:
                excess = row["readMs"] - ms
                result.setdefault("overrunShots", []).append(dict(key=key, excessMs=excess))
                warnings.append(f"{key} 估读 {row['readMs']} 毫秒超过镜长 {ms} 毫秒，超出 {excess} 毫秒，请试读")
            timeline.append(row)
            elapsed += ms
        if result.get("overrunShots"):
            budget = min(elapsed, target_ms) if target_ms else elapsed
            if sum(v["spokenChars"] for v in timeline)*1000 > budget*rate:
                warnings.append("整集估读超过可用时间，先复核语速与台词量，单靠跨镜无法解决。")
            else:
                warnings.append("将长句按语意用相邻 span 连读到反应镜，或调整镜长，再核对字幕和试读。")
        voiced = [v for v in speeds if v > 0]
        if rate is None and len(voiced) >= 3:
            typical = median(voiced)
            for row, speed in zip(timeline, speeds):
                if speed > 3 * typical:
                    warnings.append(f"{row['key']} 需每秒 {speed:.2f} 字，超过本集有声对白或旁白镜头中位数的三倍，请试读")
        result.update(durationMs=elapsed, timeline=timeline, longShots=long_shots,
                      dialogueChars=sum(r["dialogueChars"] for r in timeline),
                      narrationChars=sum(r["narrationChars"] for r in timeline))
        if target_ms is not None:
            result["differenceMs"] = elapsed - target_ms
            if elapsed > target_ms:
                warnings.append(f"分镜比单集目标多 {elapsed - target_ms} 毫秒，请核对节奏")
    total(result)
    for label, budget in (("单集目标", target_ms), ("分镜总时长", result.get("durationMs"))):
        if budget and result.get("readMs", 0) >= budget:
            warnings.append(f"估读已占满{label}，请试读并复核动作和停顿")
            break
    if short_drama:
        check_pace(result, shots)
    return result


def summary(stats):
    parts = [f"对白 {stats['dialogueChars']} 字", f"旁白 {stats['narrationChars']} 字"]
    for key, label in (("targetMs", "目标"), ("durationMs", "分镜"), ("readMs", "估读")):
        if key in stats:
            parts.append(f"{label} {stats[key]} 毫秒")
    if "pace" in stats:
        low, high = stats["pace"]["targetRange"]
        parts.append(f"对白与旁白参考{low}–{high}字")
    return "，".join(parts + stats["warnings"])
