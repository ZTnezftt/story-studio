"""Read-only estimates. They describe the supplied script or the actual board cues."""
import math
from decimal import Decimal
from statistics import median

MAX_MS = 9007199254740991


def options(parser):
    parser.add_argument("--short-drama", action="store_true", help="按短剧节奏复核，默认60秒、每秒4字，仅给提示")
    parser.add_argument("--target-ms", type=int, help="单集目标毫秒数，仅供复核")
    parser.add_argument("--chars-per-second", type=float, help="本项目每秒试读字数，仅供估算")


def settings(args):
    target, rate = args.target_ms, args.chars_per_second
    if target is not None and target <= 0:
        raise ValueError("--target-ms 请填写正整数毫秒数")
    if target is not None and target > MAX_MS:
        raise ValueError("时长与语速过大，--target-ms 超出可精确表示的毫秒数")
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
    gap = stats["durationMs"] - read if "durationMs" in stats else None
    if gap is not None:
        pace["readGapMs"] = gap
    if gap is not None and read and abs(gap) * 100 > read * 15:
        warnings.append("总镜长与估读相差超过15%，核对单独动作、并行表演和停顿，勿均摊补时")
    if not read:
        warnings.append("分镜没有可计数的对白或旁白，请逐镜核对无声表演和其他声音")
    pauses = [row["key"] for row in stats["timeline"] if row["spokenChars"]
              and row.get("durationMs", 0) - row["readMs"] > 800]
    pace["pauseShots"] = pauses
    if pauses:
        warnings.append(f"{len(pauses)}镜比有声试读多出的时间超过0.8秒，请复核动作和反应")
    signatures = {}
    for index, shot in enumerate(shots):
        picture = tuple(shot.get(k, "") for k in ("start", "action", "end"))
        if any(picture):
            signatures.setdefault(picture, []).append(stats["timeline"][index]["key"])
    pace["repeatedPictures"] = [keys for keys in signatures.values() if len(keys)>1]
    if pace["repeatedPictures"]:
        warnings.append("有相同画面描述，检查重复构图是否有意，逐镜复核开场、转折和揭晓")


def board_shots(product):
    return [shot for scene in product["scenes"] for shot in scene["shots"]]


def milliseconds(duration):
    if type(duration) not in (int, float) or not 0 < duration <= 9007199254741:
        raise ValueError("duration 填正数秒，未知时省略")
    value = Decimal(str(duration)) * 1000
    if value != int(value) or value > MAX_MS:
        raise ValueError("duration 需能精确表示为整数毫秒")
    return int(value)


def estimate(episode, shots=None, target_ms=None, rate=None, short_drama=False):
    """Use the actual words in the requested cut, independent of script matches."""
    if short_drama:
        target_ms = 60000 if target_ms is None else target_ms
        rate = 4 if rate is None else rate
    blocks = {b["key"]: b for scene in episode["scenes"] for b in scene["blocks"]}
    warnings = []
    result = dict(key=episode["key"], warnings=warnings)

    def count(row, cues):
        dialogue = narration = 0
        for cue in cues:
            chars = sum(c.isalnum() for c in cue["text"])
            if (shots is None and cue["kind"] == "narration") or (shots is not None and cue.get("speaker") == "旁白"):
                narration += chars
            else:
                dialogue += chars
        row.update(dialogueChars=dialogue, narrationChars=narration)

    def total(row):
        n = row["dialogueChars"] + row["narrationChars"]
        row["spokenChars"] = n
        if rate is not None:
            read_ms = n * 1000 / rate
            if not math.isfinite(read_ms) or read_ms > MAX_MS:
                raise ValueError("--chars-per-second 太小，无法估读")
            row["readMs"] = math.ceil(read_ms)

    if target_ms is not None:
        result["targetMs"] = target_ms
    if rate is not None:
        result["charsPerSecond"] = rate
    if shots is None:
        count(result, (b for b in blocks.values() if b["kind"] in ("dialogue", "narration")))
    else:
        elapsed, timeline, long_shots, speeds = 0, [], [], []
        missing = []
        for number, shot in enumerate(shots, 1):
            key = shot.get("key", f"#{number:02}")
            row = dict(key=key, number=number)
            count(row, shot.get("audio", []))
            total(row)
            timeline.append(row)
            if "duration" not in shot:
                missing.append(number)
                continue
            ms = milliseconds(shot["duration"])
            row["durationMs"] = ms
            if not missing:
                row.update(startMs=elapsed, endMs=elapsed+ms)
            speed = row["spokenChars"] * 1000 / ms
            speeds.append((key, speed))
            row["requiredCharsPerSecond"] = round(speed, 2)
            if (target_ms is not None and ms > target_ms) or ms >= 3600000:
                long_shots.append(key)
                warnings.append(f"{key} 单镜 {ms} 毫秒，请核对长镜意图和时间单位")
            if row.get("readMs", 0) > ms:
                excess = row["readMs"] - ms
                result.setdefault("overrunShots", []).append(dict(key=key, number=number, excessMs=excess))
            elapsed += ms
        result.update(estimatedShots=len(shots)-len(missing), shots=len(shots), missingDurations=len(missing),
                      knownDurationMs=elapsed, timeline=timeline, longShots=long_shots,
                      dialogueChars=sum(r["dialogueChars"] for r in timeline),
                      narrationChars=sum(r["narrationChars"] for r in timeline))
        if missing:
            result["untimedShots"] = missing
            warnings.append(f"已估 {len(shots)-len(missing)}/{len(shots)} 镜，已知 {elapsed / 1000:g} 秒，后续起止待定")
        elif shots:
            result["durationMs"] = elapsed
            if target_ms is not None:
                result["differenceMs"] = elapsed - target_ms
                if elapsed > target_ms:
                    warnings.append(f"分镜比单集目标多 {elapsed - target_ms} 毫秒，请核对节奏")
        if result.get("overrunShots"):
            count_over = len(result["overrunShots"])
            warnings.append(f"{count_over} 镜估读超过镜长，见 overrunShots，核对连读、反应镜与停顿")
            budgets = [v for v in (target_ms, result.get("durationMs")) if v]
            if budgets and sum(v["spokenChars"] for v in timeline)*1000 > min(budgets)*rate:
                warnings.append("整集估读超过可用时间，先复核语速与台词量，单靠跨镜无法解决。")
        voiced = [v for _, v in speeds if v > 0]
        if rate is None and len(voiced) >= 3:
            typical = median(voiced)
            for key, speed in speeds:
                if speed > 3 * typical:
                    warnings.append(f"{key} 需每秒 {speed:.2f} 字，超过本集有声对白或旁白镜头中位数的三倍，请试读")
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
