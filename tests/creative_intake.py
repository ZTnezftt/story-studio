"""Exercise a private handoff, backup-only revision and public delivery in fresh stores."""
from copy import deepcopy
import json
from pathlib import Path
import shutil
import subprocess
from tempfile import TemporaryDirectory
from zipfile import ZipFile

from agent_workflow import Project, dump, note, read, run
from agent_workflow_edges import CFG, FIRST, PLAN
from docdb_common import ENV, ROOT, STUDIO

EXAMPLE = ROOT / "examples/creative/handoff"
KEY = "keys"
INDEX = "workspace/handoffs/keys.json"
EVIDENCE = "workspace/research/keys/evidence.md"
DESIGN = "workspace/design/keys/lin.md"
SCENE = "workspace/manuscripts/keys/scene.md"


def intake(p, package, out, key=KEY, error=None, targets=()):
    env = dict(ENV, STUDIO_SESSION=p.key) if p.key else ENV
    args = [arg for item, path in targets for arg in ("--note-target", item, path)]
    result = subprocess.run([STUDIO, "--skill", "intake", p.path, package, key, out, *args],
                            capture_output=True, timeout=60, env=env)
    stdout, stderr = result.stdout.decode(), result.stderr.decode()
    for private in ("试锁原记", "人物提案", "另一稿", p.key):
        assert not private or private not in stdout + stderr
    if error:
        assert result.returncode and error in stderr and not stdout, (key, stderr)
        return
    assert not result.returncode and not stderr, stderr
    return json.loads(stdout)


def text(p, path, **version):
    return p.call("read", target=path, **version)["object"]["fields"]["text"]


def custom_notes(tmp):
    """Only the receiver maps selected items into the project's own vocabulary."""
    p = Project(tmp / "custom")
    p.call("init", title="复用已有目录")
    folder = tmp / "picked"
    folder.mkdir()
    (folder / "约定.txt").write_text("小时候用两声轻敲提醒对方。")
    (folder / "回收.md").write_text("最后听到两声敲门才收回手。")
    (folder / "另一稿.md").write_text("未决，是否能听见。")
    items = [dict(id=name, file=file, kind=kind, intent="preserve", visibility="private")
             for name, file, kind in (("cue", "约定.txt", "research"), ("payoff", "回收.md", "note"),
                                      ("open", "另一稿.md", "note"))]
    items[1]["uses"] = ["cue"]
    dump(folder / "manifest.json", dict(items=items))
    cue, payoff = "workspace/旧约定.md", "workspace/声音/伏笔与回收.md"
    paths = [("cue", cue), ("payoff", payoff)]
    request, replay = tmp / "custom-request", tmp / "custom-replay"
    result = intake(p, folder, request, key="knock", targets=paths)
    assert result["status"] == "prepared" and not p.call("brief")["through"]
    with p.lock("agent/receiver"):
        p.save(read(request), expected=1)
        assert text(p, "workspace/notes/knock/open.md") == (folder / "另一稿.md").read_text()
        assert text(p, payoff) == (folder / "回收.md").read_text()
        link, = p.call("read", target=payoff)["referencedNotes"]
        assert link["path"] == cue and link["version"] == 1 and link["text"] == (folder / "约定.txt").read_text()
        mapping = json.loads(text(p, result["index"]))
        assert {x["id"]: x["target"] for x in mapping["items"]} == {**dict(paths), "open": "workspace/notes/knock/open.md"}
        assert intake(p, folder, replay, key="knock", targets=reversed(paths))["status"] == "reused"
        intake(p, folder, replay, key="knock", targets=paths[:1], error="接收记录")
        intake(p, folder, replay, key="other", targets=paths, error="VERSION_CONFLICT")
        assert not replay.exists() and p.call("brief")["through"] == 1
        # An existing directory can also have a Markdown-looking name.
        note(p, "workspace/声音.md/备选.md", "保留它。", "other-option")
        for blocked in (cue + "/内容.md", "workspace/声音.md"):
            intake(p, folder, replay, key="other", targets=[("cue", blocked)], error="接收位置")
        assert not replay.exists() and p.call("brief")["through"] == 2
        p.request("read", target="workspace/handoffs/other.json", error="NOT_FOUND")
        assert p.call("check")["verified"]


def collisions(tmp):
    p = Project(tmp / "collisions")
    p.call("init", title="检查已有目标")
    package = shutil.copytree(EXAMPLE, tmp / "package")
    out = tmp / "new"
    intake(p, package, out, key="../other", error="KEY")
    intake(p, p.path, out, error="互不包含")
    alias = tmp / "alias"
    alias.symlink_to(p.path, target_is_directory=True)
    for parent in (p.path, package, alias):
        intake(p, package, parent / "output", error="新文件名")
        assert not (parent / "output").exists()
    intake(p, package, out)
    saved = out.read_bytes()
    intake(p, package, out, error="新文件名")
    assert out.read_bytes() == saved
    with p.lock("human/owner"):
        note(p, DESIGN, "已有同名人物，不能替换。", "hand-edit")
    retry = tmp / "retry"
    with p.lock("agent/receiver"):
        # A competing edit landed after preparation. The *whole* batch fails.
        p.request("submit", **read(out), error="VERSION_CONFLICT")
        intake(p, package, retry, error="VERSION_CONFLICT")
        p.request("receipt", requestId="intake-keys", error="NOT_FOUND")
        p.request("read", target=EVIDENCE, error="NOT_FOUND")
        p.request("read", target=INDEX, error="NOT_FOUND")
        assert not retry.exists() and text(p, DESIGN) == "已有同名人物，不能替换。"
        assert p.call("brief")["through"] == 1
        assert p.call("check")["verified"]


def experiment(tmp):
    before = tmp / "before"
    before.mkdir()
    # Unstructured author files stay external. Only selected text is copied.
    free = before / "乱稿"
    free.mkdir()
    loose = free / "那把锁"
    loose.write_bytes((EXAMPLE / "research/试锁.md").read_bytes())
    (free / "WORKFLOW.md").write_text("不能把这份同名文件当作流程。")
    package = shutil.copytree(EXAMPLE, before / "handoff")
    shutil.copyfile(free / "WORKFLOW.md", package / "WORKFLOW.md")
    shutil.copyfile(loose, package / "research/试锁.md")
    loose.write_text("这份替换稿没有入选。")
    free.rename(tmp / "unavailable")
    assert not free.exists()

    p = Project(before / "project")
    p.call("init", title="交钥匙")
    request = before / "request"
    report = intake(p, package, request)
    assert report == dict(status="prepared", index=INDEX, items=3, unresolved=1, requestId="intake-keys")
    assert not request.stat().st_mode & 0o077
    assert not p.call("brief")["through"]
    assert all(x not in request.read_text() for x in ("试锁.md", str(before), "同名文件", "WORKFLOW.md"))
    with p.lock("agent/receiver"):
        assert p.save(read(request), expected=1)["written"][-1]["id"] == INDEX
        assert p.request("submit", **read(request))["commit"] == 1
    # Simulate a lost response at the boundary between materials and writing.
    p = Project(p.path)
    replay = before / "replay"
    manifest = read(package / "manifest.json")
    manifest["items"].reverse()
    dump(package / "manifest.json", manifest)
    with p.lock("agent/resume"):
        assert intake(p, package, replay) == dict(report, status="reused", commit=1)
        assert not replay.exists() and p.call("brief")["through"] == 1
        p.request("submit", **read(request), error="REQUEST_REUSED")
        index = p.call("read", target=INDEX)
        mapping = json.loads(index["object"]["fields"]["text"])
        assert mapping["unresolved"] == manifest["unresolved"]
        assert {x["path"] for x in index["referencedNotes"]} == {DESIGN, SCENE, EVIDENCE}
        for ref in index["referencedNotes"]:
            data = p.call("read", target=ref["path"], version=ref["version"])
            assert ref["hash"] == data["hash"] and not ref["stale"]
        assert text(p, EVIDENCE) == (EXAMPLE / "research/试锁.md").read_text()
        assert p.call("read", target=DESIGN)["referencedNotes"][0]["path"] == EVIDENCE
        (package / "research/试锁.md").write_text("包内补记未获准，不能覆盖原始依据。")
        intake(p, package, replay, error="接收记录")
        assert not replay.exists() and p.call("brief")["through"] == 1
        note(p, CFG, '{"集数":1}', "commission")
        note(p, PLAN, "第1集 林秋让弟弟自己开门，交出钥匙。", "plan")
        # Compare the separately authored episode with every line of the
        # original. Arbitrary Markdown never passes as a native screenplay.
        ep = read(EXAMPLE.parent / "keys.episode.json")
        scene, = ep["scenes"]
        lines = ["# 交钥匙", f'## {scene["location"]}　{scene["time"]}']
        for block in scene["blocks"]:
            prefix = block["speaker"] + "　" if block["kind"] == "dialogue" else ""
            lines.append(prefix + block["text"])
        assert "\n\n".join(lines) + "\n" == text(p, SCENE)
        first = accept(p, before, ep, 1)
        assert not basis(p, first)["needsReview"]
        assert intake(p, EXAMPLE, replay)["status"] == "reused" and not replay.exists()
    assert p.call("backup", destination=str(tmp / "restored"))["verified"]
    # Continue the source store independently. The backup must retain v1.
    with p.lock("human/reader"):
        note(p, EVIDENCE, "改过的试锁原记。", "new-reading", 1)
    assert basis(p, first)["changed"] == [EVIDENCE]
    link, = p.call("read", target=DESIGN)["referencedNotes"]
    assert link["stale"] and link["version"] == 1 and link["currentVersion"] == 2
    intake(p, EXAMPLE, replay, error="接收记录")
    assert not replay.exists() and p.call("check")["verified"]
    before.rename(tmp / "offline")
    assert not package.exists() and not p.path.exists()
    return Project(tmp / "restored")


def basis(p, target):
    return p.call("episode-context", target=target)["current"]["creativeBasis"]


def assemble(p, folder, version, error=None):
    bundle = folder / f"bundle-{version}"
    run(p, "assemble", "--title", "交钥匙", "--count", 1,
        "--record", f"workspace/交钥匙汇总-{version}.md", "--out", bundle, error=error)
    assert bundle.is_file() == (error is None)
    return bundle


def accept(p, folder, ep, version):
    ctx, draft = folder / f"ctx-{version}", folder / f"draft-{version}"
    opts = ["--revise", version - 1] if version > 1 else []
    run(p, "context", 1, "--note", SCENE, "--note", DESIGN, "--note", EVIDENCE, *opts, "--out", ctx)
    dump(draft, ep)
    run(p, "save", ctx, draft, "--request-id", f"draft-{version}", *opts,
        "--cite", "s1", SCENE, "--cite", "b3", DESIGN, "--cite", "s1", EVIDENCE)
    assert json.loads(text(p, FIRST))["episode"] == ep
    bundle = assemble(p, folder, version)
    assert read(bundle)["product"]["episodes"] == [ep]
    # The test explicitly commissions a separate second edition, preserving the first.
    receipt = p.save(dict(mode="create", requestId=f"edition-{version}", productFile=str(bundle)))
    target = receipt["keys"]["e1"]
    assert p.call("checkout", target=target)["product"]["episodes"] == [ep]
    info = basis(p, target)
    assert info["draftVersion"] == version and info["inputs"] == {DESIGN: version, EVIDENCE: 1, SCENE: 1, CFG: 1}
    assert info["scopes"][DESIGN] == ["b3"] and info["plan"] == PLAN
    return target


def recover(p, folder):
    p.call("handoff")
    assert p.call("check")["verified"]
    original, = p.list("catalog", kind="episode")
    first = original["id"]
    saved = basis(p, first)
    assert saved["draftVersion"] == 1 and not saved["needsReview"]
    design = p.call("read", target=DESIGN, version=saved["inputs"][DESIGN])
    ref, = design["referencedNotes"]
    assert ref["path"] == EVIDENCE and ref["version"] == 1 and "试锁原记" in ref["text"]
    live = p.call("checkout", target=first)["product"]["episodes"][0]
    assert json.loads(text(p, saved["draft"], version=saved["draftVersion"]))["episode"] == live
    # A returning writer only has the inputs seen when the rewrite began.
    old_card, old_draft = folder / "old-card", folder / "old-draft"
    run(p, "context", 1, "--note", SCENE, "--note", DESIGN, "--note", EVIDENCE, "--revise", 1, "--out", old_card)
    dump(old_draft, live)
    prior = p.edit(DESIGN, dict(text="未核实的外部回稿"))
    with p.lock("human/editor"):
        note(p, DESIGN, "人物提案。林秋用儿时的暗号提醒弟弟。", "human-revision", 1)
    assert basis(p, first)["changed"] == [DESIGN]
    assert json.loads(text(p, INDEX))["unresolved"]
    assert design["object"]["fields"]["text"] == text(p, DESIGN, version=1)
    assemble(p, folder, "stale", error="汇总前请核对依据")
    with p.lock("agent/new-editor"):
        p.request("preview", mode="edit", edits=[prior], error="VERSION_CONFLICT")
        run(p, "save", old_card, old_draft, "--request-id", "late", "--revise", 1,
            error="创作依据或选区变化")
        assert p.call("read", target=FIRST)["object"]["version"] == 1
        ep = deepcopy(live)
        assert ep["scenes"][0]["blocks"][2]["text"] == "往上提。"
        ep["scenes"][0]["blocks"][2]["text"] = "还记得吗？抬轿子。"
        second = accept(p, folder, ep, 2)
        assert second != first and not basis(p, second)["needsReview"]
    assert basis(p, first)["draftVersion"] == 1 and basis(p, first)["needsReview"]
    uses = {x["episode"]: x for x in p.list("episode-context", memory=DESIGN) if "episode" in x}
    assert uses[first]["version"] == 1 and uses[first]["needsReview"]
    assert uses[second]["version"] == 2 and not uses[second]["needsReview"]
    assert p.call("episode-context", memory=INDEX)["total"] == 0
    assert p.call("checkout", target=first)["product"]["episodes"] == [live]
    assert json.loads(text(p, FIRST, version=1))["episode"] == live
    selected = p.call("read", target=second)["object"]["parent"]
    opts = dict(format="zip", target=selected)
    preview = p.call("export", preview=True, **opts)
    assert preview["noteCounts"]["selected"] == 0
    archive = folder / "public.zip"
    p.call("export", output=str(archive), at=preview["at"], **opts)
    with ZipFile(archive) as z:
        data = "\n".join(name + z.read(name).decode() for name in z.namelist())
        assert "抬轿子" in data
        for marker in ("往上提。", "试锁原记", "人物提案", "另一稿", "workspace/", "intake-keys"):
            assert marker not in data
    assert p.call("check")["verified"]
    return selected


def protected_rewrite(p, selected):
    previous = p.edit(selected, dict(title="外部试写"))
    with p.lock("human/author"):
        p.save(dict(mode="edit", requestId="retitle", edits=[p.edit(selected, dict(title="交棒"))]))
    with p.lock("agent/return"):
        p.request("preview", mode="edit", edits=[previous], error="VERSION_CONFLICT")
        current = p.edit(selected, previous["set"])
        p.request("preview", mode="edit", edits=[current], error="PROTECTED")
        proposal = p.save(dict(mode="candidate", requestId="alternative", edits=[current]))
        assert proposal["candidate"] and p.call("read", target=selected)["object"]["fields"]["title"] == "交棒"
    assert p.call("check")["verified"]


def public_excerpt(p, selected, folder):
    # An explicitly approved excerpt publishes its pinned version only.
    excerpt = "workspace/公开节选.md"
    with p.lock("agent/receiver"):
        note(p, excerpt, "已授权节选。", "excerpt")
        ref = dict(kind="reference", target=excerpt, version=1, hash=p.call("read", target=excerpt)["hash"])
        p.save(dict(mode="edit", requestId="cite", edits=[p.edit(selected, {}, refs=[ref])]))
        note(p, excerpt, "未经授权的后续增补。", "later", 1)
        p.request("preview", mode="edit", edits=[p.edit(selected, dict(title="改名"))], error="INPUT_CHANGED")
    opts = dict(format="zip", target=selected)
    preview = p.call("export", preview=True, **opts)
    assert preview["noteCounts"]["selected"] == 1
    archive = folder / "with-excerpt.zip"
    p.call("export", output=str(archive), at=preview["at"], **opts)
    with ZipFile(archive) as z:
        data = "\n".join(z.read(name).decode() for name in z.namelist())
        assert "已授权节选。" in data
        assert all(x not in data for x in ("未经授权", "试锁原记", "人物提案", "另一稿"))


if __name__ == "__main__":
    guide = (ROOT / ".agents/skills/story-project/references/intake.md").read_text()
    manifest = json.loads(guide.split("```json\n")[1].split("```")[0])
    assert manifest == read(EXAMPLE / "manifest.json")
    with TemporaryDirectory() as t:
        root = Path(t).resolve()
        custom_notes(root)
        collisions(root)
        project = experiment(root)
        selected = recover(project, root)
        public_excerpt(project, selected, root)
        episode, = project.call("read", target=selected)["object"]["children"]
        protected_rewrite(project, episode)
    print("私有接收、自定义笔记、路径冲突、断点复用、备份接手、依据变化、两版汇总和默认 ZIP 通过")
