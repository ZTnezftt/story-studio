"""Count spoken text and add director-entered durations. Never time speech from text."""
import re
from decimal import Decimal

MAX_MS = 9007199254740991


def options(parser, *, board=False):
    if board:
        parser.add_argument("--shot-trial-ms", nargs=2, metavar=("镜头短名", "毫秒"), action="append",
                            help="本稿单镜连读实测，含停顿、换气和接话。每镜一次，可传多镜，只用于本次核对")
    parser.add_argument("--short-drama", action="store_true", help="汇总所读范围的发声字数，分镜列出画面同文")
    parser.add_argument("--target-ms", type=int, help="单集目标毫秒数，save 随内部草稿保存并在修订时沿用，read 只作本次对照")


def settings(args):
    trial = getattr(args, "trial_ms", None)
    for key, value in (("--target-ms", args.target_ms), ("--trial-ms", trial)):
        if value is not None and value <= 0:
            raise ValueError(key + " 请填写正整数毫秒数")
        if value is not None and value > MAX_MS:
            raise ValueError(key + " 超出可精确表示的毫秒数")
    timing = dict(target_ms=args.target_ms, short_drama=args.short_drama, trial_ms=trial)
    for key, raw in getattr(args, "shot_trial_ms", None) or []:
        trials = timing.setdefault("shot_trials", {})
        if not key.strip() or key in trials:
            raise ValueError(f"--shot-trial-ms 需填写不重复的镜头短名：{key}")
        raw = raw.lstrip("0")
        if not raw.isascii() or not raw.isdecimal() or len(raw) > len(str(MAX_MS)) or int(raw) > MAX_MS:
            raise ValueError(f"--shot-trial-ms {key} 请填写可精确表示的正整数毫秒数")
        trials[key] = int(raw)
    return timing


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


def pause_marks(text):
    """Count punctuation between spoken fragments, never assign seconds to a mark."""
    text = re.sub(r"(?<=\d)(?:[.:：](?=\d)|,(?=\d{3}(?!\d)))", "", text)
    fragments = re.split(r"[，、。！？；：…—,.!?;:]+", text)
    # Quotation marks, whitespace and punctuation clusters do not add beats.
    return max(0, sum(any(c.isalnum() for c in part) for part in fragments) - 1)


def check_trials(result, shots, trials):
    pending = dict(trials or {})
    review = []
    for shot, row in zip(shots, result["timeline"]):
        audio = shot.get("audio", [])
        if not audio:
            continue
        pauses = sum(pause_marks(cue["text"]) for cue in audio)
        if pauses:
            row["pauseMarks"] = pauses
        # Only explicit keys identify trials. Display numbers can move on rebind.
        elapsed = pending.pop(shot.get("key"), None)
        if elapsed is None:
            if pauses >= 2 or len(audio) > 1 or any("…" in c["text"] or "..." in c["text"] for c in audio):
                review.append(row["number"])
            continue
        row["shotTrialMs"] = elapsed
        if "durationMs" in row:
            gap = elapsed - row["durationMs"]
            row["shotTrialDifferenceMs"] = gap
            if gap > 0:
                result["warnings"].append(
                    f"第{row['number']}镜 {row['key']} 含停顿试读 {elapsed} 毫秒，"
                    f"超出镜长 {gap} 毫秒，请复核切点、反应和镜长")
    if pending:
        raise ValueError("--shot-trial-ms 找不到对应的有声镜头短名：" + "、".join(pending))
    if review:
        result["pauseReview"] = review
        sample = "、".join(map(str, review[:6])) + ("等" if len(review) > 6 else "")
        result["pauseHint"] = f"第 {sample} 镜有多处断句、省略或接话，请含停顿连读，可用 --shot-trial-ms 镜头短名 毫秒 核对"


def stats(episode, shots=None, target_ms=None, short_drama=False, trial_ms=None, shot_trials=None):
    """Report the script or cut as supplied. A missing duration breaks the timeline."""
    warnings = []
    result = dict(key=episode["key"], warnings=warnings)
    if target_ms is not None:
        result["targetMs"] = target_ms

    def count(cue):
        return sum(c.isalnum() for c in cue["text"])

    if shots is None:
        if shot_trials:
            raise ValueError("--shot-trial-ms 仅用于分镜，请提供单集检出和分镜稿")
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

    check_trials(result, shots, shot_trials)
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
    if "pauseHint" in stats:
        parts.append(stats["pauseHint"])
    for row in stats.get("timeline", []):
        if "shotTrialMs" in row:
            delta = row.get("shotTrialDifferenceMs")
            if delta is not None and delta > 0:
                continue  # The warning already includes the reading and overrun.
            verdict = "镜长未填" if delta is None else f"与镜长相差 {delta:+d} 毫秒"
            parts.append(f"{row['key']} 含停顿试读 {row['shotTrialMs']} 毫秒，{verdict}")
    if "reviewHint" in stats:
        parts.append(stats["reviewHint"])
    return "，".join(parts + stats["warnings"])
