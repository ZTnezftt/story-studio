"""Inspect copied, standalone packages with no neighboring skills or project."""
import json
from pathlib import Path
import re
from shutil import copytree
from tempfile import TemporaryDirectory
from urllib.parse import unquote


ROOT = Path(__file__).resolve().parents[1]
SKILLS = ROOT / ".agents/skills"
WRITER = "novel-to-screenplay"
ORGANIZER = "story-organizer"
PROHIBITED = re.compile(r"story-project|studio-adapter|bin/studio|--skill\b|STUDIO_SESSION|workspace/|\.agents/|studio\.json")


def inspect(package):
    assert not package.is_symlink()
    entry = (package / "SKILL.md").read_text()
    assert entry.startswith(f"---\nname: {package.name}\ndescription: ")
    ui = (package / "agents/openai.yaml").read_text()
    prompt = next(s for s in ui.splitlines() if s.strip().startswith("default_prompt:"))
    assert re.findall(r"\$([a-z-]+)", prompt) == [package.name]
    for file in package.rglob("*"):
        assert not file.is_symlink()
        if file.is_dir():
            continue
        assert file.suffix in (".md", ".yaml")
        text = file.read_text()
        assert not PROHIBITED.search(text), file.name
        for ref in re.findall(r"\]\(([^)]+)\)", text):
            path, _, section = unquote(ref).partition("#")
            target = (file.parent / path if path else file).resolve()
            assert package in target.parents and target.is_file(), (file.name, ref)
            if section:
                headings = re.findall(r"^#+ (.*)$", target.read_text(), re.M)
                assert section in headings, ref
    if package.name == WRITER:
        assert "strategies/hongguo.md" in entry
        assert (package / "NOTICE.md").read_bytes() == (ROOT / "third_party/drama-skills/LICENSE").read_bytes()
    else:
        sample = json.loads(entry.split("```json\n")[1].split("```")[0])
        assert sample == json.loads((ROOT / "examples/creative/handoff/manifest.json").read_bytes())


def reject(package, file, added):
    body = file.read_text()
    file.write_text(body + added + "\n")
    try:
        inspect(package)
    except AssertionError:
        pass
    else:
        raise AssertionError(f"accepted outside dependency in {file}")
    finally:
        file.write_text(body)


if __name__ == "__main__":
    for name in (WRITER, ORGANIZER):
        with TemporaryDirectory() as tmp:
            home = Path(tmp).resolve()
            package = copytree(SKILLS / name, home / name, symlinks=True)
            assert list(home.iterdir()) == [package]
            inspect(package)
            (home / "outside.md").write_text("unavailable in a single-package installation")
            reject(package, package / "SKILL.md", "[outside](../outside.md)")
            reject(package, package / "agents/openai.yaml", "  command: bin/studio --skill choose")
    print("两个独立包的入口、提示、包内链接、整理样例和越界反例通过")
