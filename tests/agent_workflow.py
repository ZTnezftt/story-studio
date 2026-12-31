"""60-episode end-to-end acceptance and matched CLI text samples. Only temp projects."""
import argparse
from collections import defaultdict
import json
from pathlib import Path
import subprocess
import shutil
import tempfile

from agent_scale import episode, LINES, prepare
from agent_io import compact
from docdb_common import ENV, Project, STUDIO, dump, read
from reference import episode as workflow

FLOW = [STUDIO,"--skill","episode"]


def run(p, *args, error=None):
    env = dict(ENV, STUDIO_SESSION=p.key) if p.key else ENV
    result = subprocess.run([*FLOW, p.path, *map(str, args)],
                            env=env, capture_output=True, timeout=240)
    out, err = result.stdout.decode(), result.stderr.decode()
    if p.key:
        assert p.key not in out + err
    if error:
        assert result.returncode and not out and error in err and "Traceback" not in err, (args, err[:300])
        return err
    assert not result.returncode and not err and out.endswith("\n"), (args, err[:500])
    return out[:-1]


def note(p, path, text, rid, base=0):
    edit = dict(target=path, base=base, set=dict(text=text))
    if base:
        edit["baseHash"] = p.call("read", target=path)["hash"]
    args = dict(mode="edit", requestId=rid, edits=[edit])
    p.call("preview", **args)
    p.call("submit", **args)
    assert p.call("read", target=path)["object"]["fields"]["text"] == text


def setup(p, tmp):
    note(p, "workspace/创作配置.json", compact({"集数": 60}), "config")
    chapters = [dict(key=f"c{i+1}", title=f"第{i+1}章", paragraphs=[
        dict(key=f"p{k}", text=LINES[k % 5]) for k in range(i*635//11+1, (i+1)*635//11+1)
    ]) for i in range(11)]
    novel = dict(format="novel/1", title="测试样本", chapters=chapters)
    root = p.call("import", product=novel, requestId="novel")
    book = p.request("checkout", target=root["id"])
    assert book["data"]["product"] == novel
    dump(tmp/"book.json", book)
    plan = "# 分集规划\n" + "\n".join(f"第{i:02}集 核对第{i}组。" for i in range(1, 61))
    note(p, "workspace/分集规划.md", plan, "plan")
    return book, root


def measure(tmp, p):
    samples = defaultdict(list)
    book, root = setup(p, tmp)
    episodes = []
    start = 1
    for n in range(1, 61):
        ep = episode(n)
        count = sum(len(s["blocks"]) for s in ep["scenes"])
        region = f"{start}-{start+count-1}"
        source = prepare.extract(book, paragraphs=region)
        ctx = p.request("episode-context", number=n, planLines=[n+1, n+1])
        samples["context.before"] += [compact(ctx), compact(source)]
        card, proof, local = tmp/f"ctx{n}", tmp/f"proof{n}", tmp/f"ep{n}"
        opts = ["--paragraphs", region, "--plan-lines", n+1, n+1]
        seen = ["--seen", tmp/f"proof{n-1}"] if n > 1 else []
        current = run(p, "context", tmp/"book.json", n, *opts, *seen, "--out", card)
        reopened = run(p, "context", tmp/"book.json", n, *opts, "--out", tmp/f"cold{n}")
        assert read(card) == read(tmp/f"cold{n}")  # display choices never alter the guards
        assert '配置 {"集数":60}' in reopened and ("上集 " in reopened) == (n > 1)
        if n > 1:
            assert "商店门口 夜 内景 角色甲、角色乙" in reopened
            for block in episodes[-1]["scenes"][-1]["blocks"][-2:]:
                assert block["text"] in reopened
        assert ("配置 " in current) == (n == 1) and "上集 " not in current
        assert f"规划 第{n:02}集 核对第{n}组。" in current and current.count("核对第") == 1
        lines = current.splitlines()
        assert [l for l in lines if l.startswith("p")] == [
            f"p{k} {LINES[k % 5]}" for k in range(start, start+count)]
        assert all(c["key"] in current and c["title"] in current for c in source["chapters"])
        assert "editHead" not in current and "snapshot" not in current
        samples["context.after"].append(current)
        samples["context.cold"].append(reopened)
        start += count

        # Same content, paths, request ID, save number and selection for both outputs.
        rid = f"draft-{n}"
        req, report = prepare.draft_request(book, ep, n, rid, None, region)
        workflow.bind_inputs(req, read(card))
        # The note is an opaque string to the request digest. Match Go's stable
        # key order, preserving the independently generated values and guards.
        fields = req["edits"][0]["set"]
        fields["text"] = json.dumps(json.loads(fields["text"]), ensure_ascii=False, sort_keys=True, separators=(",",":"))
        assert len(req["requires"]) == (3 if n > 1 else 2)
        preview = p.request("preview", view="compact", **req)
        dump(local, ep)
        review = run(p, "save", card, local, "--request-id", rid, "--out", proof)
        keyed = run(p, "read", "--number", n, "--keys")
        saved = p.request("submit", view="compact", **req)  # exact idempotent replay
        assert saved["commit"] == n+3 and saved["commit"] == read(proof)["commit"]
        args = dict(at=saved["commit"], target=report["target"])
        short = p.request("read", view="compact", **args)
        assert short["data"]["episode"] == ep
        data = p.call("read", **args)
        obj = data["object"]
        assert data["hash"] == read(proof)["hash"] and obj["commit"] == n+3 and obj["version"] == 1
        assert obj["fields"] == req["edits"][0]["set"]
        payload = json.loads(obj["fields"]["text"])
        dependencies = {"workspace/创作配置.json": 1}
        if n > 1:
            dependencies[workflow.draft_path(n-1)] = 1
        assert payload == dict(basis=book["data"]["basis"], selection=dict(paragraphs=region), episode=ep,
                               planning=dict(config="workspace/创作配置.json",plan="workspace/分集规划.md", version=1, inputs=dependencies,
                                             sourceIds={key:root["keys"][key] for key in req["sourceKeys"]}))
        assert obj["refs"] == [dict(kind="about", target=root["id"], version=1, at=2)]
        assert review.splitlines()[1] == ep["title"] and "snapshot" not in review
        assert "+△" not in review and "规划 v1" in review
        seq = review.splitlines()[2:]
        for scene in ep["scenes"]:
            heading = seq.pop(0)
            assert all(item in heading for item in [scene["location"], scene["time"], scene["setting"], *scene["cast"]])
            for block in scene["blocks"]:
                row = seq.pop(0)
                assert row.endswith(block["text"]) and block["key"] not in row
                assert all(block.get(k, "") in row for k in ("speaker", "delivery", "tone"))
                links = "←" + ",".join(block["from"]) if block.get("from") else ""
                assert "["+block["key"]+links+"]" in keyed
        assert not seq and ("低声" in review and "录音" in review)
        assert all(not f.stat().st_mode & 0o077 for f in (card, proof))
        samples["drafts.before"].extend(map(compact, (preview, saved, short)))
        samples["drafts.after"].append(review)
        samples["drafts.keys"].append(keyed)
        episodes.append(ep)
        if n % 10 == 0:
            print(f"{n}/60 逐集选区、提交、回读及版本核对通过", flush=True)

    package = tmp/"script.json"
    record = "workspace/汇总.md"
    message = run(p, "assemble", tmp/"book.json", "--count", 60, "--title", "测试样本",
                  "--record", record, "--out", package)
    assert "尚未提交" in message and p.request("brief")["commit"] == 63
    expected, _ = prepare.prepare(book, dict(title="测试样本", episodes=episodes))
    bundle = read(package)
    provenance, = bundle.pop("records")
    assert bundle.pop("sourceKeys")==[f"p{i}" for i in range(1,start)]
    assert expected == bundle and len(provenance["uses"]) == 62
    assert [item["hash"] for item in provenance["uses"][:60]] == [read(tmp/f"proof{n}")["hash"] for n in range(1, 61)]
    args = dict(mode="create", productFile=str(package), basisFile=str(tmp/"book.json"), requestId="full")
    saved = p.request("submit", **args)
    assert saved["commit"] == 64 and p.call("receipt", requestId="full")["record"] == saved
    ids = saved["data"]["keys"]
    assert len(ids) == 759 and len(bundle["links"]) == 300
    assert p.call("checkout", target=saved["data"]["id"])["product"] == expected["product"]
    assert p.call("checkout", target=root["id"])["product"] == book["data"]["product"]
    pins = p.call("read", target=record)["object"]["refs"]
    assert [link["target"] for link in pins if link["kind"] == "uses"] == [u["target"] for u in provenance["uses"]]
    assert "低声" in run(p, "read", "--target", ids["e1"], "--keys")
    assert "第60集" in run(p, "read", "--number", 60)
    return samples, ids, root, episodes


def verify(p, ids, root, episodes):
    # Independently verify the persisted mapping, including unlinked additions.
    with subprocess.Popen([STUDIO, p.path], env=ENV, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as cli:
        def call(op, **fields):
            cli.stdin.write((compact(dict(op=op, **fields)) + "\n").encode())
            cli.stdin.flush()
            result = json.loads(cli.stdout.readline())
            assert result["ok"], result.get("error")
            return result["data"]

        counts = [0, 0, 0]
        for ep in episodes:
            got, = call("checkout", target=ids[ep["key"]])["product"]["episodes"]
            assert got["title"] == ep["title"] and len(got["scenes"]) == len(ep["scenes"])
            for scene in ep["scenes"]:
                counts[0] += 1
                for block in scene["blocks"]:
                    counts[1] += 1
                    links = call("read", target=ids[block["key"]])["object"].get("refs", [])
                    assert links == [dict(kind="adapted_from", target=root["keys"][k], version=1, at=2)
                                     for k in block.get("from", [])]
                    counts[2] += len(links)
        assert counts == [78, 621, 300], counts
        check = call("check")
        assert check["verified"] and check["saves"] == 64 and check["objects"] == 1470, check
        assert not call("handoff")["pendingCount"]
        cli.stdin.close()
        assert cli.wait(timeout=60) == 0
    print("整稿 60 集、78 场、621 块、300 条取材、60 份草稿版本、64 次保存与 1470 个对象核验通过")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--samples", type=Path, help="new file with synthetic benchmark texts only")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="studio-workflow-") as folder:
        tmp = Path(folder)
        # Every project operation, from first import to final assembly, must
        # work with only the installed studio binary and Git on PATH.
        tools = tmp/"tools"
        tools.mkdir()
        (tools/"git").symlink_to(shutil.which("git"))
        ENV["PATH"] = str(tools)
        p = Project(tmp/"project")
        p.call("init", title="测试样本")
        with p.lock("agent/bench"):
            samples, ids, root, episodes = measure(tmp, p)
        verify(p, ids, root, episodes)
    for group in ("context", "drafts"):
        a = sum(map(len, samples[group+".before"]))
        b = sum(map(len, samples[group+".after"]))
        print(group, a, "→", b, f"({1-b/a:.1%} fewer characters)")
        assert b < a
    if args.samples:
        with args.samples.open("x", encoding="utf8") as out:
            json.dump(samples, out, ensure_ascii=False)
