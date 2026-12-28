"""Turn a keyed novel into short, extractive episode sketches for pipeline tests."""
import argparse
import json
import re
from pathlib import Path


def sample(paragraphs):
    # Keep adjacent lines together in a few evenly spaced passages.
    n = len(paragraphs)
    starts = [round(i * max(n - 2, 0) / 4) for i in range(5)]
    blocks = []
    for i in sorted({i + j for i in starts for j in (0, 1) if i + j < n}):
        p = paragraphs[i]
        text = p["text"].strip()
        block = {"from": [p["key"]], "kind": "action", "text": text}
        quote = re.fullmatch(r'(?:([^“”]{1,32})[：:])?“([^“”]+)”', text)
        if quote:
            lead, words = quote.groups()
            tag = re.fullmatch(r'([\u4e00-\u9fff]{1,4}?)(?:低声|大声|笑着|冷冷|忙|又)?(?:说|道|喊|问|笑道|说道|问道|喊道)', lead or "")
            block.update(kind="dialogue", speaker=tag[1] if tag else "人声", text=words)
        elif text.startswith("——"):
            block["kind"] = "subtitle"
        blocks.append(block)
    cast = list(dict.fromkeys(b["speaker"] for b in blocks if b.get("speaker") not in (None, "人声")))
    return [{"location": "原著场景", "time": "时段待定", "setting": "内外景待定",
             "cast": cast, "blocks": blocks}]


def convert(product, opening=None):
    if product.get("format") != "novel/1" or not product.get("chapters"):
        raise ValueError("需要有章节的 novel/1 工作本")
    episodes, links = [], []
    for i, chapter in enumerate(product["chapters"], 1):
        paragraphs = chapter["paragraphs"]
        keys = {p.get("key") for p in paragraphs}
        if not keys or not all(keys) or len(keys) != len(paragraphs):
            raise ValueError("请先从项目检出带段落 key 的工作本")
        if i == 1 and opening is not None:
            if opening["title"] != product["title"] or opening["first"] != paragraphs[0]["text"]:
                raise ValueError("首章编排与输入作品不匹配")
            scenes = opening["scenes"]
        else:
            scenes = sample(paragraphs)
        title = re.sub(r"^第[0-9一二三四五六七八九十百千零〇]+章\s*", "", chapter.get("title", ""))
        episode = {"key": f"e{i}", "title": title or f"片段 {i}", "scenes": []}
        for j, scene in enumerate(scenes, 1):
            out = dict(scene, key=f"s{i}_{j}", blocks=[])
            for k, block in enumerate(scene["blocks"], 1):
                item = dict(block, key=f"b{i}_{j}_{k}")
                sources = item.pop("from")
                if not sources or not set(sources) <= keys:
                    raise ValueError(f"第 {i} 章的来源段落无效 {sources}")
                links.extend({"owner": item["key"], "kind": "adapted_from", "target": p} for p in sources)
                out["blocks"].append(item)
            episode["scenes"].append(out)
        episodes.append(episode)
    return {"product": {"format": "screenplay/1", "title": product["title"], "episodes": episodes},
            "links": links}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--opening", type=Path, help="可选的首章编排文件")
    args = parser.parse_args()
    raw = json.loads(args.input.read_text(encoding="utf-8"))
    data = raw.get("data", raw)
    plan = json.loads(args.opening.read_text(encoding="utf-8")) if args.opening else None
    result = convert(data.get("product", data), plan)
    args.output.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
