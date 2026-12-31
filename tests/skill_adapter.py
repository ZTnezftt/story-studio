"""Stage a multi-role Skill, then exercise its linked handoff examples on a fresh project."""
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

from docdb_common import ENV, ROOT, STUDIO, Project, cmd, dump, read
from standalone_skills import FERRY

SKILLS = ROOT / ".agents/skills"
ADAPT = [STUDIO, "--skill", "adapt"]
RESERVED = ("story-project", "story-workflow", "story-organizer", "asset-extraction", "studio-adapter",
            "demo-novel-to-screenplay", "demo-screenplay-to-storyboard")


def assemble(tmp):
    source = tmp / "ferry"
    shutil.copytree(ROOT / "examples/creative/ferry", source)
    original = (source / "SKILL.md").read_text(encoding="utf-8")
    ref = source / "references/style.md"
    (source / ".env").write_text("private")
    (source / "unused.py").write_text("raise RuntimeError()")
    (source / "outside").symlink_to(tmp)
    output = tmp / ".agents/skills"
    # Only management contracts are present at runtime. No adapter or bundled writers.
    shutil.copytree(SKILLS / "story-project", output / "story-project")

    def build(dest, *options, fail=False):
        result = subprocess.run([*ADAPT, source, dest, "--description", "渡口", *options],
                                env=ENV, capture_output=True, timeout=10)
        assert (result.returncode != 0) == fail and b"Traceback" not in result.stderr, result.stderr

    examples = {}
    for line, role in enumerate(("screenplay", "storyboard"), 10):
        dest = output / ("ferry-" + role)
        options = ["--role", role, "--keep", "6", "--keep", "9", "--keep", str(line),
                   "--include", "references/style.md"]
        build(dest, *options)
        assert read(dest / "studio.json") == dict(role=role, description="渡口", explicitOnly=False)
        entry = dest / "SKILL.md"
        text = entry.read_text(encoding="utf-8")
        assert original.splitlines()[line - 1] in text
        assert original.splitlines()[8] in text
        assert all(original.splitlines()[i - 1] not in text for i in (8, 10, 11, 12, 13) if i != line)
        assert (dest / "references/style.md").read_bytes() == ref.read_bytes()
        assert not (dest / ".env").exists() and not (dest / "unused.py").exists()
        links = {(dest / link).resolve(strict=True) for link in re.findall(r'\]\(([^)]+)\)', text)}
        contract = output / "story-project/references" / (role + ".md")
        assert contract in links
        examples[role] = json.loads(contract.read_text(encoding="utf-8").split("```json\n")[1].split("```")[0])
        build(dest, *options, fail=True)
        assert entry.read_text(encoding="utf-8") == text

    opts = ["--role", "screenplay", "--keep", "6-7"]
    for role in ("assets", "project"):
        build(output / "invalid", "--role", role, "--keep", "12", fail=True)
    for reserved in (*RESERVED, "novel-to-screenplay", "screenplay-to-storyboard"):
        build(tmp / reserved, *opts, fail=True)
        assert not (tmp / reserved).exists()
    (source / "studio.json").write_text("{}")
    for bad in ["../ferry/unused.py", "outside/ferry/unused.py", ".env", str(ref), "references", "SKILL.md", "studio.json"]:
        build(output / "invalid", *opts, "--include", bad, fail=True)
    for bad in ["1-3", "4-8", "7-8", "9-8", "99", "invalid"]:
        build(output / "invalid", *opts, "--keep", bad, fail=True)
    build(source / "nested", *opts, fail=True)
    assert not (source / "nested").exists() and not (output / "invalid").exists()
    assert (source / "SKILL.md").read_text(encoding="utf-8") == original
    return examples


def invocation_policy(tmp):
    source = tmp / "policy-source"
    shutil.copytree(ROOT / "examples/creative/ferry", source)
    host = Path("agents/openai.yaml")
    (source / host).parent.mkdir()
    restricted = "policy:\n  allow_implicit_invocation: false\n"

    def stage(name, *options, fail=False):
        dest = tmp / name
        result = subprocess.run([*ADAPT, source, dest, "--role", "storyboard",
                                 "--description", "渡口导演", "--keep", "11", *options],
                                env=ENV, capture_output=True, timeout=10)
        if fail:
            assert result.returncode and b"Traceback" not in result.stderr and not dest.exists(), result.stderr
        else:
            assert not result.returncode, result.stderr
        return dest

    original = "interface:\n  display_name: '渡口'\n" + restricted
    (source / host).write_text(original, encoding="utf-8")
    for name, options in (("policy-only", []), ("reviewed", ["--include", host])):
        dest = stage(name, *options)
        assert read(dest / "studio.json")["explicitOnly"]
        assert (dest / host).read_text(encoding="utf-8") == (original if options else restricted)
    assert (source / host).read_text(encoding="utf-8") == original
    (source / host).write_text("policy: {allow_implicit_invocation: true}\n")
    assert not read(stage("automatic") / "studio.json")["explicitOnly"]
    assert (stage("forced", "--explicit-only") / host).read_text() == restricted
    stage("conflict", "--explicit-only", "--include", host, fail=True)
    (source / host).write_text("policy:\n  allow_implicit_invocation: *unknown\n")
    assert read(stage("ambiguous") / "studio.json")["explicitOnly"]
    (source / host).unlink()
    (source / host).symlink_to(source / "SKILL.md")
    stage("symlink-policy", fail=True)
    (source / host).unlink()
    skill = source / "SKILL.md"
    skill.write_text(skill.read_text(encoding="utf-8").replace("name: ferry", "disable-model-invocation: true"),
                     encoding="utf-8")
    assert (stage("frontmatter") / host).read_text() == restricted


def choices(tmp):
    skills = tmp / ".agents/skills"
    choose = [STUDIO, "--skill", "choose"]
    (tmp / "bin").mkdir()
    (tmp / "bin/studio").symlink_to(STUDIO)
    config = "workspace/创作配置.json"

    def pick(*args, role="screenplay", book=None, error=None):
        env = ENV
        if book:
            args = (*args, "--project", book.path)
            if book.key:
                env = dict(ENV, STUDIO_SESSION=book.key)
        result = subprocess.run([*choose, role, "--skills", skills, *args], env=env,
                                capture_output=True, text=True, timeout=30)
        if error:
            assert result.returncode and error in result.stderr and "Traceback" not in result.stderr, result.stderr
            return
        assert not result.returncode, result.stderr
        return json.loads(result.stdout)

    def settings(book):
        return json.loads(book.call("read", target=config)["object"]["fields"]["text"])

    # One versatile writer with its own method selection. Only the outer entry is a candidate.
    first = Project(tmp / "first")
    first.call("init", title="甲")
    other = skills / "ferry-screenplay"
    other.rename(tmp / other.name)
    shutil.copytree(SKILLS / "novel-to-screenplay", skills / "novel-to-screenplay")
    # The independent copy must not join the managed set, even when explicitly named.
    standalone = shutil.copytree(FERRY, skills / FERRY.name)
    assert not (standalone / "studio.json").exists()
    assert pick("--list")["options"] == [] and pick()["reason"] == "builtin"
    pick("--use", standalone.name, error="未安装")
    assert not (standalone / "studio.json").exists()
    # Project management and asset extraction are fixed, even with stray or mislabelled markers.
    for role in ("assets", "project"):
        stray = skills / ("stray-" + role)
        stray.mkdir()
        dump(stray / "studio.json", dict(role=role, description="无效", explicitOnly=False))
        (stray / "SKILL.md").write_text("ignored")
        pick("--use", stray.name, "--save", "unsupported", role=role, book=first, error="invalid choice")
        pick("--use", stray.name, error="职责不符")
    for reserved in RESERVED:
        if not (skills / reserved).exists():
            shutil.copytree(SKILLS / reserved, skills / reserved)
        dump(skills / reserved / "studio.json", dict(role="screenplay", description="内置", explicitOnly=False))
        pick("--use", reserved, error="职责不符")
    assert pick("--list")["options"] == []
    assert pick("--save", "fallback", book=first)["reason"] == "builtin"
    assert first.call("brief")["through"] == 0
    source = tmp / "writer"
    writer = skills / "universal-writer"
    (source / "references").mkdir(parents=True)
    rule = "按委托选用[红果](references/hongguo.md)或[悬疑](references/mystery.md)，可以结合使用。"
    (source / "SKILL.md").write_text(f"---\nname: writer\ndescription: 万能编剧\n---\n{rule}\n", encoding="utf-8")
    options = ["--role", "screenplay", "--description", "万能编剧", "--keep", "5"]
    for file, style in (("references/hongguo.md", "红果"), ("references/mystery.md", "悬疑")):
        (source / file).write_text(style, encoding="utf-8")
        options.extend(["--include", file])
    subprocess.run([*ADAPT, source, writer, *options],
                   env=ENV, capture_output=True, check=True)
    assert rule in (writer / "SKILL.md").read_text(encoding="utf-8")
    for file in (source / "references").iterdir():
        assert (writer / "references" / file.name).read_bytes() == file.read_bytes()
    # Even a marker in a nested resource directory must not register another writer.
    shutil.copyfile(writer / "studio.json", writer / "references/studio.json")
    assert pick()["reason"] == "only" and pick()["name"] == writer.name
    assert pick(role="storyboard")["name"] == "ferry-storyboard"
    pick("--use", "ferry-storyboard", error="职责不符")
    pick("--use", "../ferry", error="未安装")
    pick("--save", "unlocked", book=first, error="SESSION_REQUIRED")
    original = {"用户要求": {"风格": "红果"}, "创作工具": {"导演": "ferry-storyboard"}}
    with first.lock("agent/manager"):
        first.save(dict(mode="edit", requestId="config", edits=[
            dict(target=config, base=0, set=dict(text=json.dumps(original, ensure_ascii=False)))]))
        assert pick("--save", "only", book=first)["commit"] == 2
        original["创作工具"]["编剧"] = writer.name
        assert settings(first) == original

    # A second independent writer requires a choice for new works only.
    second = Project(tmp / "second")
    second.call("init", title="乙")
    (tmp / other.name).rename(other)
    available = pick("--list")
    assert available["status"] == "list" and "name" not in available
    assert available["builtin"] == "novel-to-screenplay"
    pick("--list", "--use", writer.name, error="用法")
    pending = pick("--save", "undecided", book=second)
    assert available["options"] == pending["options"]
    assert pending["status"] == "choose" and [o["name"] for o in pending["options"]] == [other.name, writer.name]
    assert second.call("brief")["through"] == 0
    with second.lock("agent/manager"):
        assert pick("--use", other.name, "--save", "select", book=second)["commit"] == 1
        assert "commit" not in pick("--use", other.name, "--save", "repeat", book=second)
    assert pick("--use", "novel-to-screenplay", book=second)["reason"] == "requested"
    assert pick(book=second)["name"] == other.name and second.call("brief")["through"] == 1
    assert pick(book=first)["reason"] == "project" and pick(book=first)["name"] == writer.name
    (other / "SKILL.md").rename(other / "disabled.md")
    pick(error="缺少有效入口")
    assert pick(book=first)["name"] == writer.name
    (other / "disabled.md").rename(other / "SKILL.md")
    other.rename(tmp / other.name)
    pick(book=second, error="未安装")
    assert settings(second) == {"创作工具": {"编剧": other.name}}
    with second.lock("agent/manager"):
        assert pick("--use", writer.name, "--save", "replace", book=second)["commit"] == 2
    assert pick(book=second)["name"] == writer.name
    pending = first.path / config
    old = pending.read_bytes()
    pending.write_bytes(old + b"\n")
    with first.lock("agent/manager"):
        pick("--use", "novel-to-screenplay", "--save", "changed", book=first, error="手改")
    assert pending.read_bytes() == old + b"\n"
    pending.write_bytes(old)
    # Tightening a copied policy takes precedence over a previously saved choice or stale marker.
    (writer / "agents").mkdir()
    (writer / "agents/openai.yaml").write_text("policy: {allow_implicit_invocation: false}\n")
    assert pick()["status"] == "choose" and pick(book=first)["status"] == "choose"
    writer.rename(tmp / writer.name)
    (source / "agents").mkdir()
    (source / "agents/openai.yaml").write_text("policy:\n  allow_implicit_invocation: false # explicit\n")
    subprocess.run([*ADAPT, source, writer, *options],
                   env=ENV, capture_output=True, check=True)
    assert pick()["status"] == "choose" and pick(book=first)["status"] == "choose"
    assert pick("--use", writer.name, book=first)["name"] == writer.name
    assert first.call("brief")["through"] == 2


def handoff(tmp, examples):
    project = Project(tmp / "project")
    project.call("init", title="渡口")
    with project.lock("agent/manager"):
        source = tmp / "小说.txt"
        source.write_text("门外有人。阿遥问，谁？", encoding="utf-8")
        novel = project.call("import", requestId="book", novelFile=str(source), title="来客", shortKeys=True)

        def submit(target, draft, fmt):
            file = tmp / fmt.split("/")[0]
            src, dst = file.with_suffix(".json"), file.with_suffix(".out")
            checkout = project.request("checkout", target=target)
            dump(file, checkout)
            selected = cmd(STUDIO, "--skill", "prepare", file, "--format", fmt, "--excerpt")
            assert selected == checkout["data"]["product"]
            dump(src, draft)
            cmd(STUDIO, "--skill", "prepare", file, src, dst, "--format", fmt)
            package = read(dst)
            assert package["sourceBasis"] == checkout["data"]["basis"]
            result = project.save(dict(mode="create", requestId=file.name, basisFile=str(file), productFile=str(dst)))
            saved = project.call("checkout", target=result["id"])["product"]
            if fmt == "storyboard/2":
                scene, = saved["scenes"]
                assert scene.pop("key") == result["scenes"][0]["key"]
                assert scene["shots"][0].pop("key") == result["shots"][0]["key"]
            assert saved == package["product"]
            return result

        script = submit(novel["id"], dict(title="来客", episodes=[examples["screenplay"]]), "screenplay/1")
        board = submit(script["keys"]["e1"], examples["storyboard"], "storyboard/2")
        assert script["keys"]["b1"] in {item["id"] for item in project.call("refs", target=novel["keys"]["p1"])["users"]}
        shot, = board["shots"]
        assert shot["id"] not in {item["id"] for item in project.call("refs", target=script["keys"]["b1"])["users"]}
        match, = project.call("shot-context", target=board["id"])["items"][0]["shots"][0]["matches"]
        assert match["status"] == "automatic" and match["targets"] == ["b1"]
        # After two external creative returns, the built-in asset helper still handles the adopted board.
        brief = project.call("brief")
        plan = dict(project=brief["project"], at=brief["through"], board=board["id"], requestId="assets",
                    elements=[dict(key="hall", kind="location", name="门厅", visual="门窗设计：门上有一扇磨砂玻璃。",
                                   evidence=[shot["id"]])], shots={shot["key"]: {"setting": ["hall"]}})
        dump(tmp / "plan.json", plan)
        project.save(project.asset("plan", tmp / "plan.json"))
        assert project.asset("shot", 1, 1)["data"]["linked"]
        assert project.call("check")["verified"]


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="studio-adapter-") as folder:
        tmp = Path(folder).resolve()
        handoff(tmp, assemble(tmp))
        invocation_policy(tmp)
        choices(tmp)
    print("编剧和导演接入、内置资产提取、调用限制、万能编剧与多作品选择回读通过")
