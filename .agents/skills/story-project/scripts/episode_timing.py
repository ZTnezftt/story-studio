"""Count spoken text and add director-entered durations. Never time speech from text."""
from decimal import Decimal

MAX_MS = 9007199254740991


def options(parser):
    parser.add_argument("--short-drama", action="store_true", help="汇总所读范围的发声字数，分镜列出画面同文")
    parser.add_argument("--target-ms", type=int, help="单集目标毫秒数，save 随内部草稿保存并在修订时沿用，read 只作本次对照")


def settings(args):
    trial = getattr(args, "trial_ms", None)
    for key, value in (("--target-ms", args.target_ms), ("--trial-ms", trial)):
        if value is not None and value <= 0:
            raise ValueError(key + " 请填写正整数毫秒数")
        if value is not None and value > MAX_MS:
            raise ValueError(key + " 超出可精确表示的毫秒数")
    return dict(target_ms=args.target_ms, short_drama=args.short_drama, trial_ms=trial)


def pace_window(rows, first, last):
    """Summarize the requested interval only. Never average over a missing episode."""
    missing = [n for n in range(first, last+1) if n not in rows]
    window = dict(first=first, last=last, missing=missing, warnings=[])
    if missing:
        window["warnings"].append("缺稿或无法核实第" + "、".join(map(str, missing)) + "集，未计算均值")
        return window
    sizes = [rows[n]["spokenChars"] for n in range(first, last+1)]
    window.update(spokenChars=sizes, meanChars=round(sum(sizes)/len(sizes), 1))
    return window


def window_summary(window):
    result = f"第{window['first']}至{window['last']}集"
    if "meanChars" in window:
        result += f" 均值{window['meanChars']}字"
    return " ".join([result, *window["warnings"], "对照成稿记录移集、合并与欠交代的事件"])


def check_pictures(stats, shots):
    signatures = {}
    for index, shot in enumerate(shots):
        picture = tuple(shot.get(k, "") for k in ("start", "action", "end"))
        if any(picture):
            signatures.setdefault(picture, []).append(stats["timeline"][index]["key"])
    repeated = [keys for keys in signatures.values() if len(keys) > 1]
    stats["matchingPictureText"] = repeated


def board_shots(product):
    return [shot for scene in product["scenes"] for shot in scene["shots"]]


def milliseconds(duration):
    if type(duration) not in (int, float) or not 0 < duration <= 9007199254741:
        raise ValueError("duration 填正数秒，未知时省略")
    value = Decimal(str(duration)) * 1000
    if value != int(value) or value > MAX_MS:
        raise ValueError("duration 需能精确表示为整数毫秒")
    return int(value)


def stats(episode, shots=None, target_ms=None, short_drama=False, trial_ms=None):
    """Report the script or cut as supplied. A missing duration breaks the timeline."""
    warnings = []
    result = dict(key=episode["key"], warnings=warnings)
    if target_ms is not None:
        result["targetMs"] = target_ms

    def count(cue):
        return sum(c.isalnum() for c in cue["text"])

    if shots is None:
        lines = [block for scene in episode["scenes"] for block in scene["blocks"]
                 if block["kind"] in ("dialogue", "narration")]
        dialogue = sum(count(b) for b in lines if b["kind"] == "dialogue")
        narration = sum(count(b) for b in lines if b["kind"] == "narration")
        result.update(dialogueChars=dialogue, narrationChars=narration, spokenChars=dialogue+narration)
        if trial_ms is not None:
            result["trialMs"] = trial_ms
        if target_ms is not None:
            result["spokenBlocks"] = [dict(key=b["key"], kind=b["kind"], spokenChars=count(b)) for b in lines]
            if trial_ms is not None:
                result["trialDifferenceMs"] = trial_ms - target_ms
                if trial_ms > target_ms:
                    result["reviewHint"] = "试读超出目标，先复核剧本容量和表演节奏，获准修订后重读再采用"
                elif trial_ms < target_ms:
                    result["reviewHint"] = "试读短于目标，核对无声动作、停顿和并行表演，不能据此判定成片偏短"
        return result

    elapsed, timeline, long_shots, missing = 0, [], [], []
    for number, shot in enumerate(shots, 1):
        key = shot.get("key", f"#{number:02}")
        row = dict(key=key, number=number)
        # Audio cues have no dialogue/narration kind. A speaker's name
        # cannot establish whether this is narration.
        row["spokenChars"] = sum(count(cue) for cue in shot.get("audio", []))
        timeline.append(row)
        if "duration" not in shot:
            missing.append(number)
            continue
        ms = milliseconds(shot["duration"])
        if ms > MAX_MS - elapsed:
            raise ValueError("整稿超出可精确表示的毫秒数")
        row["durationMs"] = ms
        if not missing:
            row.update(startMs=elapsed, endMs=elapsed+ms)
        if target_ms is not None and ms > target_ms:
            long_shots.append(key)
            warnings.append(f"{key} 单镜 {ms} 毫秒，超过单集目标，请核对时间单位")
        elapsed += ms
    result.update(estimatedShots=len(shots)-len(missing), shots=len(shots), missingDurations=len(missing),
                  knownDurationMs=elapsed, timeline=timeline, longShots=long_shots,
                  voicedShots=sum(bool(shot.get("audio")) for shot in shots))
    result["spokenChars"] = sum(row["spokenChars"] for row in timeline)
    if missing:
        result["untimedShots"] = missing
        warnings.append(f"已填镜长 {len(shots)-len(missing)}/{len(shots)} 镜，已知 {elapsed} 毫秒，后续起止待定")
    elif shots:
        result["durationMs"] = elapsed
        if target_ms is not None:
            result["differenceMs"] = elapsed - target_ms
            if elapsed != target_ms:
                direction = "超出" if elapsed > target_ms else "短于"
                result["reviewHint"] = f"分镜计划{direction}目标，核对镜长分配。若剧本容量冲突，先按授权修订并采用，再换版受影响的分镜"

    if short_drama:
        check_pictures(result, shots)
    return result


def summary(stats):
    if "voicedShots" in stats:
        parts = [f"发声 {stats['spokenChars']} 字", f"含台词 {stats['voicedShots']} 镜"]
    else:
        parts = [f"对白 {stats['dialogueChars']} 字", f"旁白 {stats['narrationChars']} 字"]
    for key, label in (("targetMs", "目标"), ("trialMs", "整集试读"), ("durationMs", "分镜")):
        if key in stats:
            parts.append(f"{label} {stats[key]} 毫秒")
    for key in ("trialDifferenceMs", "differenceMs"):
        if key in stats:
            delta = stats[key]
            parts.append(f"与目标相差 {delta:+d} 毫秒")
    if "spokenBlocks" in stats and "trialMs" not in stats:
        parts.append("尚无试读时长，按表演节奏连读并核对停顿、动作和留白")
    if "reviewHint" in stats:
        parts.append(stats["reviewHint"])
    return "，".join(parts + stats["warnings"])
