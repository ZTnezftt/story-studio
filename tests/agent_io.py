"""Black-box Agent CLI checks. All projects and exchanges are temporary."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from docdb_common import ENV, PREPARE, ROOT, STUDIO, dump, read


def compact(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def invoke(project, op, args, *flags, error=None):
    payload = "@" + str(args) if isinstance(args, Path) else compact(args)
    result = subprocess.run([STUDIO, project, op, payload, *flags], env=env,
                            capture_output=True, encoding="utf8", timeout=90)
    if "--raw" in flags and not error:
        assert not result.returncode, result.stderr
        return result.stdout
    reply = json.loads(result.stderr if "--raw" in flags else result.stdout)
    if error:
        assert result.returncode and reply["error"]["code"] == error, (op, reply.get("error"))
    else:
        assert not result.returncode and reply["ok"], (op, reply.get("error"))
    return reply


def small(tmp):
    p = tmp / "project"

    def call(op, args=None, *flags, **kw):
        return invoke(p, op, args or {}, *flags, **kw)

    invalid = call("init", dict(title="CLI test"), "--compact", error="INVALID_REQUEST")
    assert "--compact" in invalid["error"]["message"] and "--help" in invalid["error"]["message"]
    assert not (p / "docdb.json").exists()
    call("init", dict(title="CLI test"))
    env["STUDIO_SESSION"] = call("lock", dict(actor="agent/test"), "--raw")
    try:
        test_renew = subprocess.run([STUDIO,p,'renew','--raw'],capture_output=True,env=env)
        assert test_renew.returncode and b'STUDIO_SESSION' in test_renew.stderr and env['STUDIO_SESSION'].encode() not in test_renew.stderr
        call("renew", dict(ttl=3601),error="INVALID_REQUEST")
        assert call("renew",dict(ttl=3600))["data"]["expiresAt"]
        mixed = subprocess.run([STUDIO,p,'episode-context','{"number":1}','--compact','--format','agent'],capture_output=True,env=env)
        assert mixed.returncode and b'--json-out' in mixed.stderr
        assert call("episode-context",dict(number=1),"--compact")["data"]["draftNumber"]==1
        source = tmp / "novel.txt"
        source.write_bytes("标题\r\n\n正文。\r\n".encode())
        req = dict(novelFile=str(source), title="原文", shortKeys=True, requestId="novel")
        full = tmp / "import.json"
        imported = call("import", req, "--compact", "--full-out", full)
        assert not full.stat().st_mode & 0o077
        novel = read(full)
        assert "keys" not in imported["data"] and imported["data"]["id"] == novel["data"]["id"]
        assert call("import", req) == novel
        assert call("import", dict(req, view="compact")) == imported
        assert call("receipt", dict(requestId="novel"))["data"]["record"] == novel
        assert call("receipt", dict(requestId="novel"), "--compact")["data"]["record"] == imported
        call("import", dict(req, title="改名"), "--compact", error="REQUEST_REUSED")
        call("import", dict(req, requestId="new"), "--compact", "--full-out", full, error="INVALID_REQUEST")
        call("import", dict(req, requestId="new"), "--compact", "--full-out", p/"bad", error="INVALID_REQUEST")
        alias = tmp / "alias"
        alias.symlink_to(p/"studio", target_is_directory=True)
        call("import", dict(req, requestId="new"), "--compact", "--full-out",
             alias/".."/"bad", error="INVALID_REQUEST")
        assert not (p/"bad").exists()
        call("import", dict(req, requestId="new", view="bad"), error="INVALID_REQUEST")
        assert read(full) == novel and call("brief")["commit"] == 1
        for_raw = dict(target=imported["data"]["id"])
        assert call("read",for_raw,"--compact")["data"]["hash"]==call("read",for_raw)["data"]["hash"]
        book = tmp / "book.json"
        body = call("checkout", dict(target=imported["data"]["id"]), "--compact", "--full-out", book)
        assert "basis" not in body["data"] and read(book)["data"]["basis"]["snapshot"]
        assert body["data"]["content"]["chapters"][0]["paragraphs"][1] == ["p2", "正文。"]
        ed = dict(mode="edit", basisFile=str(book), edits=[dict(key="p2", set=dict(text="改过。"))], requestId="change")
        call("preview", ed, "--compact")
        patch = dict(ed, view="compact")
        # Check that the NDJSON presentation never mutates cached receipts.
        rows = [dict(op="submit", **patch), dict(op="submit", **ed),
                dict(op="receipt", requestId="novel", view="compact"),
                dict(op="receipt", requestId="novel"), dict(op="checkout", target="unknown", view="compact"),
                dict(op="read", target=novel["data"]["keys"]["p2"], view="compact")]
        proc = subprocess.run([STUDIO, p], input="".join(compact(row)+"\n" for row in rows),
                              capture_output=True, env=env, text=True, timeout=60)
        out = [json.loads(s) for s in proc.stdout.splitlines()]
        assert proc.returncode == 1 and out[0] == out[1] and out[2]["data"]["record"] == imported
        assert out[3]["data"]["record"] == novel and out[4]["error"]["code"] == "NOT_FOUND"
        assert out[5]["data"]["fields"]["text"] == "改过。"
        call("preview", ed, "--compact", error="INPUT_CHANGED")
        call("read", dict(target="unknown"), "--raw", error="NOT_FOUND")
        call("read", dict(target=imported["data"]["id"]), "--raw", error="INVALID_REQUEST")
        call("checkout", dict(target=imported["data"]["id"]), "--compact", "--full-out", tmp/"newbook.json")
        draft = read(ROOT/"examples/creative/script.draft.json")["episodes"][0]
        for block in draft["scenes"][0]["blocks"]:
            block["from"] = ["p2"]
        draft_file = tmp / "episode.json"
        dump(draft_file, draft)
        req_file = tmp / "draft-request.json"
        pack = [sys.executable, "-B", PREPARE, tmp/"newbook.json", draft_file, req_file,
                "--draft-request", "1", "--request-id", "draft", "--paragraphs"]
        fail = subprocess.run([*pack, "1"], capture_output=True, env=ENV)
        assert fail.returncode and "取材超出选区" in fail.stderr.decode() and not req_file.exists()
        for field, value, reason in (("text", "", "缺少文本"), ("shots", [], "只提供剧本内容块")):
            bad = json.loads(compact(draft))
            bad["scenes"][0]["blocks"][0][field] = value
            dump(draft_file, bad)
            fail = subprocess.run([*pack, "2"], capture_output=True, env=ENV)
            assert fail.returncode and reason in fail.stderr.decode() and not req_file.exists()
        dump(draft_file, draft)
        report = json.loads(subprocess.check_output([*pack, "2"], env=ENV))
        fail = subprocess.run([*pack, "2"], capture_output=True, env=ENV)
        assert fail.returncode and read(req_file)["requestId"] == "draft"
        target = report["target"]
        assert target == "workspace/drafts/剧本/01.json"
        preview = call("preview", req_file, "--compact")["data"]["plan"]["written"][0]
        assert "text" not in preview["after"] and preview["verifiedTextChars"] > 200
        receipt = call("submit", req_file, "--compact")
        got = call("read", dict(target=target, at=receipt["commit"]), "--compact")
        assert got["data"]["episode"] == draft
        text = call("read", dict(target=target), "--raw")
        assert json.loads(text)["basis"] == read(tmp/"newbook.json")["data"]["basis"]
        assert json.loads(text)["selection"] == {"paragraphs": "2"}
        assert call("episode-context", dict(number=1))["data"]["sources"][0]["text"] == "改过。"
        ctx = call("episode-context", dict(number=2))["data"]
        assert ctx["current"]["missing"] and ctx["previous"]["lastBlocks"][-1]["key"] == "b12"
        assert ctx["config"]["missing"] and ctx["plan"]["missing"]
        product = json.loads(compact(draft))
        for scene in product["scenes"]:
            for block in scene["blocks"]:
                block.pop("from", None)
        script = tmp / "screenplay.json"
        dump(script, dict(format="screenplay/1", title="测试", episodes=[product]))
        args = dict(productFile=str(script), requestId="candidate", mode="candidate")
        assert "keys" not in call("preview", args, "--compact")["data"]["plan"]["proposed"]
        candidate = call("submit", args, "--compact")["data"]["candidate"]
        assert call("handoff")["data"]["openCount"] == 1
        assert not call("catalog", dict(kind="episode"))["data"]["items"]
        adopt = dict(candidate=candidate, confirm=True, requestId="accepted")
        short = call("adopt", adopt, "--compact")
        accepted = call("adopt", adopt)
        assert short["data"]["candidate"] == candidate and "keys" not in short["data"]
        ep = accepted["data"]["keys"]["e1"]
        checked = call("checkout", dict(target=ep), "--compact")["data"]["content"]
        assert checked["episodes"][0]["scenes"][0]["blocks"][9][3]["delivery"] == "录音"
        references = call("catalog", dict(parent=short["data"]["id"], fields=["title", "key"]))["data"]
        assert references["items"] == [dict(title=draft["title"], key="e1")]
        catalog_file = tmp / "catalog.json"
        parent = dict(parent=short["data"]["id"])
        row = call("catalog", parent, "--compact", "--full-out", catalog_file)["data"]["items"][0]
        assert row["title"] == draft["title"] and row["position"] == 1 and not {"hash", "refs", "data", "root"} & row.keys()
        assert read(catalog_file) == call("catalog", parent)
        assert {"hash", "refs", "data", "root"} <= read(catalog_file)["data"]["items"][0].keys()
        brief_file = tmp / "brief.json"
        brief = call("brief", {}, "--compact", "--full-out", brief_file)
        assert len(brief["data"]["recent"]) == 3 < len(read(brief_file)["data"]["recent"])
        assert call("handoff")["data"]["openCount"] == 0
        query = dict(workspace="both", after=0, limit=2)
        page = call("changes", query, "--compact")["data"]
        through = page["through"]
        call("submit", dict(mode="edit", requestId="another", edits=[dict(
            target="workspace/new.md", base=0, set=dict(text="later"))]))
        restored = []
        while True:
            for group in page["groups"]:
                rows = group.pop("items")
                restored.extend(dict(group, **row) for row in rows)
            if "next" not in page:
                break
            result = call("changes", page["next"])
            page = result["data"]
            assert result["commit"] > through == page["through"]
        assert restored == call("changes", dict(workspace="both", after=0, through=through, limit=1000))["data"]["items"]
        assert call("check")["data"]["verified"]
        for j in range(6):
            (p/"workspace"/f"extra{j}.md").write_text("未确认")
        for op, field in (("brief", "pendingFiles"), ("status", "files"), ("handoff", "pendingFiles")):
            raw_file = tmp / f"{op}-pending.json"
            data = call(op, dict(limit=1), "--compact", "--full-out", raw_file)["data"]
            assert data["pendingCount"] == 6 and len(data[field]) == 1 and data[field+"Truncated"]
            # handoff is itself a bounded query. Other operations must retain all pending files.
            assert len(read(raw_file)["data"][field]) == (1 if op == "handoff" else 6)
        # Unrelated pending notes do not block this episode, but an external
        # edit to its own file must block all short-key operations immediately.
        episode_file = tmp / "episode-checkout.json"
        call("checkout", dict(target=ep), "--compact", "--full-out", episode_file)
        lookup = dict(basisFile=str(episode_file), keys=["b4"])
        found = call("locate", lookup, "--compact")["data"]["items"][0]
        assert found["target"] == accepted["data"]["keys"]["b4"] and "baseHash" not in found
        edit = dict(mode="edit", basisFile=str(episode_file), requestId="pending-edit",
                    edits=[dict(key="b4", set=dict(text="不能覆盖"))])
        call("preview", edit, "--compact")
        live = call("live", dict(target=found["target"]))["data"]
        path = p / live["path"]
        assert p.resolve() in path.resolve().parents
        external = path.read_bytes() + b"\n"
        path.write_bytes(external)
        call("locate", lookup, "--compact", error="INPUT_CHANGED")
        call("submit", edit, "--compact", error="INPUT_CHANGED")
        assert path.read_bytes() == external
        assert call("episode-context", dict(target=ep))["data"]["current"]["pending"]
        print("CLI 精简视图、完整回执、选段、草稿、候选、错误、重试与跨页恢复通过")
    finally:
        call("unlock")
        env.pop("STUDIO_SESSION")


if __name__ == "__main__":
    env = ENV.copy()
    with tempfile.TemporaryDirectory(prefix="agent-io-") as folder:
        small(Path(folder))
