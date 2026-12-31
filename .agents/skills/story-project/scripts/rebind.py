"""Prepare one storyboard revision against two original manager checkouts. Never submit."""
import argparse
from pathlib import Path
import sys

import episode_timing
from episode import digest, encode, load, output_path, studio, write_new
from prepare import require


def verified(call, receipt, kind):
    data = receipt["data"]
    basis = data["basis"]
    require(receipt.get("ok") and data["object"]["kind"] == kind and basis.get("editHead"),
            f"请提供完整的 {kind} 检出回执")
    original = call("checkout", target=basis["target"], at=basis["at"])["data"]
    for key in ("basis", "object", "product", "hash"):
        require(digest(original[key]) == digest(data[key]), f"{kind} 检出内容与原件不一致")
    return data


def request(call, episode, board, shots, request_id, insert=None):
    """Match existing shots by identity. A missing field clears it, a missing shot is never a deletion."""
    script = verified(call, episode, "episode")
    old = verified(call, board, "storyboard")
    require(old["object"]["basis"]["target"] == script["object"]["id"], "分镜不属于该集")
    previous = episode_timing.board_shots(old["product"])
    by_key = {s["key"]: s for s in previous}
    ids = old["object"].get("children", [])
    require(len(previous) == len(by_key) == len(ids), "原分镜顺序与检出不符")
    require(isinstance(shots, list) and all(isinstance(s, dict) and isinstance(s.get("key"), str)
                                             for s in shots), "请提交包含原镜头短名的完整数组")
    order = [s["key"] for s in shots]
    require(len(order) == len(by_key) and set(order) == set(by_key),
            "请保留全部原镜头的 key 各一次，插镜请另传 --insert，不能靠省略删除")
    req = dict(mode="rebind", requestId=request_id, target=old["object"]["id"],
               boardBasis=old["basis"], basis=script["basis"])
    if order != list(by_key):
        targets = dict(zip(by_key, ids))
        req["order"] = [targets[key] for key in order]
    if insert is not None:
        require(isinstance(insert, dict) and insert.get("shots"), "--insert 需要场次和新镜头")
        req["insert"] = insert
    changes = {}
    for after in shots:
        before = by_key[after["key"]]
        patch = {k: after.get(k) for k in sorted(before.keys() | after.keys())
                 if k not in before or k not in after or digest(before[k]) != digest(after[k])}
        # A complete revised row that repeats its cue decisions explicitly
        # opts to keep them. An audio-only patch would clear changed cues.
        if "audio" in patch and "links" in after:
            patch["links"] = after["links"]
        if patch:
            changes[before["key"]] = patch
    if changes:
        keys = list(changes)
        edits = []
        for start in range(0, len(keys), 1000):
            page = keys[start:start+1000]
            located = call("locate", basis=old["basis"], keys=page)["data"]
            rows = located["items"]
            require(located["target"] == req["target"] and located["at"] == old["basis"]["at"]
                    and [r["key"] for r in rows] == page and all(r["root"] == req["target"] for r in rows),
                    "镜头定位与检出不符，请重新核对")
            edits.extend(dict(target=r["target"], base=r["base"], baseHash=r["baseHash"],
                              set=changes[r["key"]]) for r in rows)
        req["edits"] = edits
    return req


def preview_shots(board, shots, req, preview):
    """Use the exact insertion positions validated against the reordered cut."""
    if "insert" not in req:
        return shots
    plan = preview["plan"]
    added = plan.get("proposed", plan)["inserted"]
    original = {s["key"]: s for s in episode_timing.board_shots(board["data"]["product"])}
    items = req["insert"]["shots"]
    require(len(added) == len(items), "请核对新增镜头的预览")
    result = list(shots)
    for item, row in zip(items, added):
        if "copy" in item:
            item = original[item["copy"]["key"]]
        result.insert(row["number"]-1, dict(item, key=row["key"]))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("project", "episode", "board", "shots", "out"):
        parser.add_argument(key, type=Path)
    parser.add_argument("--request-id", required=True)
    parser.add_argument("--insert", type=Path, help="另给 scene、before（可选）及 shots 的插镜文件。先排原镜，再插入")
    parser.add_argument("--candidate", action="store_true", help="只准备换版候选，另行审阅和采用")
    parser.add_argument("--reason", help="记录有意省略、重复或改动的审阅理由")
    episode_timing.options(parser, board=True)
    a = parser.parse_args()
    path = output_path(a.project, a.out)
    timing = episode_timing.settings(a)
    episode, shots = load(a.episode), load(a.shots)
    board = load(a.board)
    insert = load(a.insert) if a.insert else None
    require(not a.insert or insert is not None, "--insert 文件为空")
    with studio(a.project) as call:
        req = request(call, episode, board, shots, a.request_id, insert)
        if a.candidate:
            req["asCandidate"] = True
        if a.reason is not None:
            require(a.reason.strip(), "请填写非空审阅理由")
            req["reason"] = a.reason.strip()
        preview = call("preview", **req)["data"]
    if any(timing.values()):
        shots = preview_shots(board, shots, req, preview)
        preview["timing"] = episode_timing.stats(episode["data"]["product"]["episodes"][0], shots, **timing)
    write_new(path, req)
    print(encode(preview))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, TypeError) as exc:
        sys.exit(f"换版准备失败　{exc}")
