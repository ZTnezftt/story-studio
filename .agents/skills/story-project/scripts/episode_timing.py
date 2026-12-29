"""Read-only estimates. They describe the supplied script or the actual board cues."""
import math
from statistics import median


def options(parser):
    parser.add_argument("--target-ms", type=int, help="单集目标毫秒数，仅供复核")
    parser.add_argument("--chars-per-second", type=float, help="本项目每秒试读字数，仅供估算")


def settings(args):
    target, rate = args.target_ms, args.chars_per_second
    if target is not None and target <= 0:
        raise ValueError("--target-ms 请填写正整数毫秒数")
    if rate is not None and not (rate > 0 and math.isfinite(rate) and math.isfinite(1000 / rate)):
        raise ValueError("--chars-per-second 请填写可用于估读的正数")
    return dict(target_ms=target, rate=rate)


def estimate(episode, shots=None, target_ms=None, rate=None):
    """Spans use code point offsets. Remove punctuation only after slicing."""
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
                warnings.append(f"{key} 估读 {row['readMs']} 毫秒超过镜长 {ms} 毫秒，请试读")
            timeline.append(row)
            elapsed += ms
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
    return result


def summary(stats):
    parts = [f"对白 {stats['dialogueChars']} 字", f"旁白 {stats['narrationChars']} 字"]
    for key, label in (("targetMs", "目标"), ("durationMs", "分镜"), ("readMs", "估读")):
        if key in stats:
            parts.append(f"{label} {stats[key]} 毫秒")
    return "，".join(parts + stats["warnings"])
