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


def request(call, episode, board, shots, request_id):
    """Diff a full, same-order shot array. Absence of an optional field means deletion."""
    script = verified(call, episode, "episode")
    old = verified(call, board, "storyboard")
    require(old["object"]["basis"]["target"] == script["object"]["id"], "分镜不属于该集")
    previous = episode_timing.board_shots(old["product"])
    keys = [s["key"] for s in previous]
    require(isinstance(shots, list) and [s["key"] for s in shots] == keys,
            "须保留全部镜头的 key 和顺序，增删重排请另行处理")
    changes = {}
    for before, after in zip(previous, shots):
        patch = {k: after.get(k) for k in sorted(before.keys() | after.keys())
                 if k not in before or k not in after or digest(before[k]) != digest(after[k])}
        if patch:
            changes[before["key"]] = patch
    req = dict(mode="rebind", requestId=request_id, target=old["object"]["id"],
               baseAt=old["basis"]["at"], basis=script["basis"])
    if changes:
        rows = call("locate", basis=old["basis"], keys=list(changes))["data"]["items"]
        req["edits"] = [dict(target=r["target"], base=r["base"], baseHash=r["baseHash"],
                             set=changes[r["key"]]) for r in rows]
    return req


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("project", "episode", "board", "shots", "out"):
        parser.add_argument(key, type=Path)
    parser.add_argument("--request-id", required=True)
    parser.add_argument("--candidate", action="store_true", help="只准备换版候选，另行审阅和采用")
    parser.add_argument("--reason", help="记录有意省略、重复或改动的审阅理由")
    episode_timing.options(parser)
    a = parser.parse_args()
    path = output_path(a.project, a.out)
    timing = episode_timing.settings(a)
    episode, shots = load(a.episode), load(a.shots)
    with studio(a.project) as call:
        req = request(call, episode, load(a.board), shots, a.request_id)
        if a.candidate:
            req["asCandidate"] = True
        if a.reason is not None:
            require(a.reason.strip(), "请填写非空审阅理由")
            req["reason"] = a.reason.strip()
        preview = call("preview", **req)["data"]
    if any(timing.values()):
        preview["timing"] = episode_timing.estimate(episode["data"]["product"]["episodes"][0], shots, **timing)
    write_new(path, req)
    print(encode(preview))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, TypeError) as exc:
        sys.exit(f"换版准备失败　{exc}")
