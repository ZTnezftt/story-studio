"""Make a linked text storyboard from a single keyed episode for pipeline tests."""
import argparse
import json
from pathlib import Path


def length(block):
    if block["kind"] == "sound":
        return 1500
    chars = len(block["text"])
    return min(10000, max(2000, 500 * (1 + (chars + 1) // 2)))


def convert(product):
    if product.get("format") != "screenplay/1" or len(product["episodes"]) != 1:
        raise ValueError("请检出单集 screenplay/1")
    shots = []
    for scene in product["episodes"][0]["scenes"]:
        previous = None
        for i, block in enumerate(scene["blocks"]):
            kind, key = block["kind"], block["key"]
            channel = {"dialogue": "audio", "narration": "audio", "sound": "audio",
                       "subtitle": "subtitles"}.get(kind)
            # A line or a sound immediately following an action plays over that shot.
            if channel and previous == "action":
                shots[-1][channel] = [{"use": key}]
                shots[-1]["durationMs"] = max(shots[-1]["durationMs"], length(block))
                previous = kind
                continue
            shot = {"key": f"m{len(shots)+1}", "scene": scene["key"], "durationMs": length(block),
                    "angle": "平视", "size": "全景" if i == 0 else "中景", "move": "固定"}
            if channel:
                shot[channel] = [{"use": key}]
                if kind == "dialogue":
                    speaker = block["speaker"]
                    shot["size"] = "近景"
                    shot["visual"] = f"{speaker}开口，镜头停在面部。" if speaker != "人声" else "切向说话人。"
                else:
                    shot["visual"] = f"停在{scene['location']}的空镜。"
            else:
                shot.update(sources=[key], visual=block["text"])
                if any(word in block["text"] for word in ("奔", "追", "冲进", "跑", "钻进")):
                    shot["move"] = "跟拍"
                elif i and any(word in block["text"] for word in ("望", "抬头", "抬眼", "盯", "看清")):
                    shot.update(size="近景", move="缓推")
                elif i and len(block["text"]) <= 16:
                    shot["size"] = "特写"
            shots.append(shot)
            previous = kind
    if not shots:
        raise ValueError("该集没有可用的内容块")
    return {"product": {"format": "storyboard/1", "shots": shots}}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    raw = json.loads(args.input.read_text(encoding="utf-8"))
    data = raw.get("data", raw)
    result = convert(data.get("product", data))
    args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
