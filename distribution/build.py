"""Assemble one relocatable StoryStudio Skill from the reviewed runtime inputs."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import subprocess
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
SKILLS = Path(".agents/skills")
FLOW = SKILLS / "story-workflow"
MODULES = ("story-project", "novel-to-screenplay", "screenplay-to-storyboard",
           "asset-extraction", "story-organizer", "studio-adapter", "story-workflow")
TARGETS = ("darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64")
LINK = re.compile(r'\[([^\]\n]*)\]\(([^)\n]+)\)')


def tracked():
    files = subprocess.check_output(["git", "ls-files", "-z", "--", ".agents/skills",
                                     "examples/creative", "vendor", "third_party", "design"], cwd=ROOT)
    return {Path(os.fsdecode(f)) for f in files.split(b"\0") if f}


def load(path):
    file = ROOT / path
    if file.resolve() != file or not file.is_file():
        raise ValueError(f"Not a regular package input: {path}")
    return file.read_bytes()


def target(src, href):
    return Path(os.path.normpath(src.parent / href.partition("#")[0]))


def local_links(text):
    for match in LINK.finditer(text):
        if not match[2].startswith(("#", "https:", "http:", "mailto:")):
            yield match


def inputs():
    files = tracked()
    mapping = {}
    for src in files:
        if src.is_relative_to(FLOW):
            rel = src.relative_to(FLOW)
            if rel.name == "SKILL.md":
                mapping[src] = Path("references/workflow.md")
            elif rel.parts[0] in ("workflows", "references"):
                mapping[src] = rel
        elif src.is_relative_to(SKILLS) and src.parts[2] in MODULES and src.suffix == ".md":
            rel = src.relative_to(SKILLS)
            mapping[src] = Path("modules") / (rel.with_name("GUIDE.md") if rel.name == "SKILL.md" else rel)
        elif src.is_relative_to("examples/creative") and src.parts[2] in (
                "handoff", "ferry", "board.draft.json", "script.draft.json", "keys.episode.json"):
            mapping[src] = src.with_name("SOURCE.md") if src.name == "SKILL.md" else src
        elif src.name == "LICENSE" and src.parts[0] in ("third_party", "vendor"):
            mapping[src] = Path("LICENSES") / src
    # Include only design references that runtime modules actually link to.
    for src in list(mapping):
        if src.suffix == ".md":
            for match in local_links(load(src).decode()):
                ref = target(src, match[2])
                if ref in files and ref.is_relative_to("design") and ref.suffix == ".md":
                    mapping[ref] = ref
    return mapping


def render(src, dest, mapping):
    raw = load(src)
    # Registered workflow digests and sample file bytes must survive packaging.
    if src.suffix != ".md" or src.name == "WORKFLOW.md" or src.parts[0] == "examples":
        return raw
    body = raw.decode()
    for match in reversed(list(local_links(body))):
        ref = target(src, match[2])
        if ref in mapping:
            rel = Path(os.path.relpath(mapping[ref], dest.parent)).as_posix()
            _, sep, anchor = match[2].partition("#")
            replacement = f"[{match[1]}]({rel}{sep}{anchor})"
        elif src.parts[0] == "design":
            # Source-only engineering references aren't runtime dependencies.
            replacement = match[1]
        else:
            raise ValueError(f"{src}: missing runtime link {match[2]}")
        body = body[:match.start()] + replacement + body[match.end():]
    if src.name == "SKILL.md":
        body = body.split("---\n", 2)[-1].lstrip()
    if src.name == "adapter.md":
        body = body.replace('SOURCE=examples/creative/ferry\n', '').replace(
            'ln -s "$PWD/.agents/skills/story-project" "$T/story-project"',
            'SOURCE="$T/ferry"\ncp -R "$S/examples/creative/ferry" "$SOURCE"\n'
            'mv "$SOURCE/SOURCE.md" "$SOURCE/SKILL.md"')
        body = body.replace('临时链接只用于试读本仓库的交接约定，不随副本安装。',
                            '交接链接指向当前安装包。迁移安装包后须重新核对并更新链接。')
        body = body.replace('本仓库 `.agents/skills/新名称/`，与 story-project 同级',
                            '用户指定的受信扩展目录下，选择时传 `--skills 扩展目录`')
        body = body.replace('用 `bin/studio --skill choose screenplay`', '用 `bin/studio --skill choose screenplay --skills 扩展目录`')
        body = body.replace('可用 `python3 -B tests/skill_adapter.py` 离线复核两个交接示例和调用限制。', '')
    # Run examples outside the installation, where relative user input and ZIP outputs belong.
    body = body.replace(".agents/skills/story-workflow/workflows/default/WORKFLOW.md",
                        '"$S/workflows/default/WORKFLOW.md"')
    body = body.replace("D=examples/creative/handoff", 'D="$S/examples/creative/handoff"').replace(
        " examples/creative/keys.episode.json ", ' "$S/examples/creative/keys.episode.json" ')
    body = body.replace(".agents/skills", "modules").replace("工具仓库根目录", "仓库根目录").replace(
        "仓库根目录", "安装包和作品库外的工作目录").replace("本仓库", "本安装包")
    body = re.sub(r'(?<![\w/])bin/studio\b', '"$S/bin/studio"', body)
    return body.encode()


def validate(files):
    if [p for p in files if p.name.lower() == "skill.md"] != [Path("SKILL.md")]:
        raise ValueError("Expected exactly one Skill")
    for path, raw in files.items():
        if path.suffix == ".md":
            for match in local_links(raw.decode()):
                if target(path, match[2]) not in files:
                    raise ValueError(f"{path}: missing link {match[2]}")


def build(version, platform, out):
    if not re.fullmatch(r"[0-9][A-Za-z0-9._-]*", version):
        raise ValueError("Invalid package version")
    if platform not in TARGETS:
        raise ValueError(f"Unsupported build target {platform}. Choose from {', '.join(TARGETS)}")
    system, arch = platform.split("-")
    mapping = inputs()
    files = {dst: render(src, dst, mapping) for src, dst in mapping.items()}
    for name in ("SKILL.md", "agents/openai.yaml"):
        files[Path(name)] = load(Path("distribution/story-studio") / (name + ".in" if name == "SKILL.md" else name))
    files[Path("VERSION")] = (version + "\n").encode()
    validate(files)
    binary = Path("bin/studio")
    with tempfile.TemporaryDirectory() as tmp:
        exe = Path(tmp) / binary.name
        subprocess.run(["go", "build", "-mod=vendor", "-trimpath", "-buildvcs=false",
                        "-ldflags=-X story.studio/headless/internal/skill.layout=bundle",
                        "-o", exe, "./cmd/studio"], check=True, cwd=ROOT,
                       env=dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0"))
        files[binary] = exe.read_bytes()
    out.mkdir(parents=True, exist_ok=True)
    archive = out / f"story-studio-{version}-{platform}.zip"
    with zipfile.ZipFile(archive, "w") as z:
        for path in sorted(files):
            info = zipfile.ZipInfo("story-studio/" + path.as_posix())
            info.create_system = 3
            info.external_attr = (0o100755 if path == binary else 0o100644) << 16
            z.writestr(info, files[path], compress_type=zipfile.ZIP_DEFLATED)
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    archive.with_suffix(".zip.sha256").write_text(f"{digest}  {archive.name}\n", encoding="utf8")
    print(archive)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", required=True)
    parser.add_argument("--target", choices=TARGETS)
    parser.add_argument("--out", type=Path, default=ROOT / "dist")
    opts = parser.parse_args()
    if opts.target is None:
        opts.target = "-".join(subprocess.check_output(["go", "env", "GOOS", "GOARCH"], text=True).splitlines())
        if opts.target not in TARGETS:
            parser.error(f"Unsupported build target {opts.target}. Choose from {', '.join(TARGETS)}")
    build(opts.version, opts.target, opts.out)
