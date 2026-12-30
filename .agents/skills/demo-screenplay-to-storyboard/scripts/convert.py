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
    scenes, number = [], 0
    for scene in product["episodes"][0]["scenes"]:
        shots = []
        title = " · ".join(scene[k] for k in ("location","time","setting"))
        scenes.append(dict(scene=title, shots=shots))
        previous = None
        for i, block in enumerate(scene["blocks"]):
            kind, key = block["kind"], block["key"]
            if previous == "action" and kind in ("dialogue","narration","sound","subtitle"):
                shot = shots[-1]
                shot["duration"] = max(shot["duration"], length(block)/1000)
            else:
                number += 1
                shot = dict(key=f"m{number}", duration=length(block)/1000, angle="平视",
                            size="全景" if i == 0 else "中景", move="固定",
                            links=[dict(kind="scene",target=scene["key"])])
                shots.append(shot)
            if kind in ("dialogue","narration"):
                speaker = block.get("speaker","旁白")
                cue = dict(speaker=speaker, text=block["text"])
                note = "，".join(block[k] for k in ("delivery","tone") if k in block)
                if note:
                    cue["note"] = note
                shot["audio"] = [cue]
                shot["links"].append(dict(kind="audio",target=key,cue=0))
                if previous != "action" and kind=="dialogue" and not block.get("delivery"):
                    shot.update(size="近景",action=f"{speaker}开口，镜头停在面部。")
            else:
                shot["links"].append(dict(kind="source",target=key))
                if kind=="sound":
                    shot["sound"] = block["text"]
                elif kind=="subtitle":
                    shot["action"] = shot.get("action","") + "画面文字“" + block["text"] + "”"
                else:
                    shot["action"]=block["text"]
                    if any(word in block["text"] for word in ("奔", "追", "冲进", "跑", "钻进")):
                        shot["move"] = "跟拍"
                    elif i and any(word in block["text"] for word in ("望", "抬头", "抬眼", "盯", "看清")):
                        shot.update(size="近景", move="缓推")
                    elif i and len(block["text"]) <= 16:
                        shot["size"] = "特写"
            shot.setdefault("action",f"停在{scene['location']}的空镜。")
            previous = kind
    if not number:
        raise ValueError("该集没有可用的内容块")
    return {"product": {"format": "storyboard/2", "scenes": scenes}}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    raw = json.loads(args.input.read_text(encoding="utf-8"))
    data = raw.get("data", raw)
    result = convert(data.get("product", data))
    args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
