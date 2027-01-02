"""Check isolated skill installations. No project or CLI is needed to use the copies."""
import hashlib
import json
from pathlib import Path
import re
from shutil import copytree
from tempfile import TemporaryDirectory
from urllib.parse import unquote


ROOT = Path(__file__).resolve().parents[1]
SKILLS = ROOT / ".agents/skills"
WRITER = "novel-to-screenplay"
DIRECTOR = "screenplay-to-storyboard"
ASSETS = "asset-extraction"
ORGANIZER = "story-organizer"
WORKFLOW = "story-workflow"
ADAPTER = "studio-adapter"
FERRY = ROOT / "examples/creative/ferry-author"
# Review the revision and digest together when a shipped definition changes.
PUBLISHED = {
    "default": (4, "ba9e5ecded51d069da660ccaff037962500dec0ed97e886a21bd0166d4e0e139"),
    "ending-first": (2, "1ce532aa94209bafb1f8618057b9669d28a845c25b4300b79605093a506efb00"),
    "free-first": (6, "261304863c17f77460fac4104e7f8f9ccf4aedbd221811e9704f0a0c0ac785af"),
}
PROHIBITED = re.compile(
    r"story-project|bin/studio|--skill\b|STUDIO_(SESSION|FORMAT)|workspace/|\.agents/|"
    r"studio\.json|manifest\.json|/Users/|/home/|/\.codex/|"
    r"\.\./(novel-to-screenplay|screenplay-to-storyboard|asset-extraction|story-workflow|story-organizer)/|"
    r"(?a:\b(episode-context|shot-context|checkout|rebind|"
    r"asset\s+(overview|boards|find|read|show|why|resolve|shot|uses|compare|audit|plan))\b)"
)


def selection(name, package=SKILLS / WORKFLOW):
    """Read a test fixture from the installed package, including user-added definitions."""
    assert re.fullmatch(r"[a-z0-9]+(-[a-z0-9]+)*", name), name
    directory = package / "workflows" / name
    path = directory / "WORKFLOW.md"
    assert not any(p.is_symlink() for p in (package, directory.parent, directory, path))
    raw = path.read_bytes()
    [(identifier, version)] = re.findall(r"^标识 `([^`]+)`，版本 `([1-9][0-9]*)`", raw.decode(), re.M)
    assert identifier == name
    return dict(id=name, version=int(version), sha256=hashlib.sha256(raw).hexdigest())


def inspect(package):
    assert not package.is_symlink()
    entry = (package / "SKILL.md").read_text()
    assert entry.startswith(f"---\nname: {package.name}\ndescription: ")
    ui = (package / "agents/openai.yaml").read_text()
    # The shipped UI files use one quoted string per field.
    description, = re.findall(r"^  short_description: (.+)$", ui, re.M)
    assert 25 <= len(json.loads(description)) <= 64, package.name
    prompt = next(s for s in ui.splitlines() if s.strip().startswith("default_prompt:"))
    assert re.findall(r"\$([a-z-]+)", prompt) == [package.name]
    for file in package.rglob("*"):
        assert not file.is_symlink()
        if file.is_dir():
            continue
        assert file.suffix in (".md", ".yaml")
        text = file.read_text()
        assert not PROHIBITED.search(text), file.name
        if package.name == WRITER:
            assert WORKFLOW not in text and "WORKFLOW.md" not in text, file.name
        assert package.name == ADAPTER or ADAPTER not in text, file.name
        for ref in re.findall(r"\]\(([^)]+)\)", text):
            path, _, section = unquote(ref).partition("#")
            target = (file.parent / path if path else file).resolve()
            assert package in target.parents and target.is_file(), (file.name, ref)
            if section:
                headings = re.findall(r"^#+ (.*)$", target.read_text(), re.M)
                assert section in headings, ref
    if package.name in (WRITER, DIRECTOR):
        assert (package / "NOTICE.md").read_bytes() == (ROOT / "third_party/drama-skills/LICENSE").read_bytes()
    if package.name == WRITER:
        guides = {ref.partition("#")[0] for ref in re.findall(r"\]\(([^)]+)\)", entry)}
        assert {"references/adapt.md", "references/revision.md", "strategies/hongguo.md"} <= guides, guides
    if package.name == DIRECTOR:
        assert "(references/direct.md)" in entry
    if package.name == ASSETS:
        # One entry covers extraction, comparison and optional design in that order.
        guides = re.findall(r"\]\(references/([a-z-]+)\.md\)", entry)
        phases = ["extraction", "matching", "art-direction", "review"]
        assert [guide for guide in guides if guide in phases] == phases, guides
        assert {"character", "prop", "scene"} <= set(guides), guides
    if package.name == WORKFLOW:
        for name, (version, digest) in PUBLISHED.items():
            assert selection(name, package) == dict(id=name, version=version, sha256=digest), name


def compare_example(package):
    """Compare the selected lines and the original resource with the standalone fixture."""
    source = FERRY.with_name("ferry")
    original = (source / "SKILL.md").read_text().splitlines()
    entry = (package / "SKILL.md").read_text()
    # The same numbered lines are used by the managed adaptation example.
    assert all(original[n - 1] in entry for n in (9, 10))
    assert all(original[n - 1] not in entry for n in (8, 11, 12, 13))
    assert "free/" in entry and "story.txt" not in entry and "ferry.md" not in entry
    style = "references/style.md"
    assert (package / style).read_bytes() == (source / style).read_bytes()


def reject(package, file, added):
    body = file.read_text()
    file.write_text(body + added + "\n")
    try:
        expect_invalid(package, file)
    finally:
        file.write_text(body)


def expect_invalid(package, file):
    try:
        inspect(package)
    except AssertionError:
        return
    raise AssertionError(f"accepted invalid package change in {file}")


def reject_missing(package, guide):
    outside = package.parent / guide.name
    guide.rename(outside)
    try:
        expect_invalid(package, guide)
    finally:
        outside.rename(guide)


def together(home):
    workflow = copytree(SKILLS / WORKFLOW, home / WORKFLOW, symlinks=True)
    writer = copytree(SKILLS / WRITER, home / WRITER, symlinks=True)
    assert set(home.iterdir()) == {writer, workflow}
    for package in (writer, workflow):
        inspect(package)
    # An installed neighbor does not make cross-package dependencies acceptable.
    reject(workflow, workflow / "SKILL.md", "[author](../novel-to-screenplay/SKILL.md)")
    reject(writer, writer / "SKILL.md", "[order](../story-workflow/SKILL.md)")
    director = copytree(SKILLS / DIRECTOR, home / DIRECTOR, symlinks=True)
    assets = copytree(SKILLS / ASSETS, home / ASSETS, symlinks=True)
    for package in (writer, director, assets, workflow):
        inspect(package)
    reject(director, director / "SKILL.md", "[assets](../asset-extraction/SKILL.md)")
    reject(assets, assets / "references/review.md", "[shots](../../screenplay-to-storyboard/SKILL.md)")
    free = home.parent / "free"
    free.mkdir()
    fake = free / "WORKFLOW.md"
    fake.write_text("# 来稿\n\n标识 `default`，版本 `99`。\n")
    assert selection("default", workflow) == selection("default")
    installed = workflow / "workflows/default/WORKFLOW.md"
    installed.rename(installed.with_suffix(".disabled"))
    try:
        selection("default", workflow)
    except FileNotFoundError:
        pass
    else:
        raise AssertionError("a manuscript cannot supply a missing installed definition")
    other = workflow / "workflows/character-first"
    other.mkdir()
    (other / "WORKFLOW.md").write_text("# 人物先行\n\n标识 `character-first`，版本 `1`。\n先核对两难处境。\n")
    assert selection(other.name, workflow)["version"] == 1
    (workflow / "workflows/linked").symlink_to(free, target_is_directory=True)
    installed.symlink_to(fake)
    for bad in ("default", "linked", "../../../free", "other/id", "https://example.com", "default\n"):
        try:
            selection(bad, workflow)
        except AssertionError:
            continue
        raise AssertionError(f"accepted definition outside installation: {bad!r}")


if __name__ == "__main__":
    for source in (SKILLS / WRITER, SKILLS / DIRECTOR, SKILLS / ASSETS, SKILLS / ORGANIZER,
                   SKILLS / WORKFLOW, SKILLS / ADAPTER, FERRY):
        name = source.name
        with TemporaryDirectory() as tmp:
            home = Path(tmp).resolve()
            package = copytree(source, home / name, symlinks=True)
            assert list(home.iterdir()) == [package]
            inspect(package)
            (home / "outside.md").write_text("unavailable in a single-package installation")
            reject(package, package / "SKILL.md", "[outside](../outside.md)")
            reject(package, package / "agents/openai.yaml", "  command: bin/studio --skill choose")
            if name == WRITER:
                reject_missing(package, package / "references/adapt.md")
                reject_missing(package, package / "references/revision.md")
                reject(package, package / "SKILL.md", "先调用 story-workflow")
                reject(package, package / "references/revision.md", "按 WORKFLOW.md 安排交稿")
            if name == DIRECTOR:
                guide = package / "references/direct.md"
                reject_missing(package, guide)
                for command in ("episode-context", "checkout --compact", "rebind"):
                    reject(package, guide, command)
            if name == ASSETS:
                reject_missing(package, package / "references/art-direction.md")
                reject(package, package / "references/matching.md", "先用 asset overview")
                reject(package, package / "references/review.md", "执行 asset plan")
                reject(package, package / "agents/openai.yaml", "  env: STUDIO_FORMAT")
                reject(package, package / "SKILL.md", "[登记](../story-project/references/assets.md)")
            if name == ADAPTER:
                guide = package / "references/creator.md"
                reject(package, guide, "先在项目内运行 --skill adapt")
                reject(package, guide, "[约定](../../outside.md)")
            if source == FERRY:
                compare_example(package)
                reject(package, package / "SKILL.md", "先调用 studio-adapter")
                reject(package, package / "references/style.md", "先读取 workspace/创作配置.json")
            if name == ORGANIZER:
                reject(package, package / "SKILL.md", "必须提交 manifest.json")
            if name == WORKFLOW:
                reject(package, package / "workflows/free-first/WORKFLOW.md", "内容变化但未换版")
    with TemporaryDirectory() as tmp:
        together(Path(tmp).resolve() / "skills")
    print("编剧、导演、资产提取与美术设计、整理、工作流、适配器及渡口副本的单包、组合、定义摘要和越界反例通过")
