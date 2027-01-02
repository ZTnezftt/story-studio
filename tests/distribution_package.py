"""Validate the actual archive with no source tree in the working directory."""
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import sys
import tempfile
from urllib.parse import unquote
import zipfile

from docdb_common import ROOT, ENV, cmd
from work_location import exercise


def check_delivery(studio, package, cwd):
    project = cwd / "演示" / "project"
    assert cmd(studio, project, "demo")["ok"]
    review = cwd / "选稿.json"
    cmd(studio, project, "export", '{"preview":true,"episodeIndex":true}', "--json-out", review)
    req = dict(selectionFile=str(review))
    alias = cwd / "安装别名"
    alias.symlink_to(package, target_is_directory=True)
    module = cwd / "模块别名"
    module.symlink_to(package / "modules", target_is_directory=True)
    for directory, fields in [(package, req), (package / "modules", req),
                              (cwd, dict(req, output=str(alias / "错误.zip"))),
                              (module, dict(req, output="../错误.zip"))]:
        result = subprocess.run([studio, project, "export", json.dumps(fields)], cwd=directory,
                                env=dict(ENV, PWD=str(directory)), capture_output=True, timeout=30)
        assert result.returncode and json.loads(result.stdout)["error"]["code"] == "OUTPUT_ERROR", result
    assert not list(package.rglob("deliveries")) and not list(package.rglob("*.zip"))
    first = cmd(studio, project, "export", json.dumps(req))["data"]["output"]
    assert Path(first) == Path("deliveries/StoryStudio.zip") and zipfile.is_zipfile(cwd / first)
    outside = cwd / "交付.zip"
    result = subprocess.run([studio, project, "export", json.dumps(dict(req, output=str(outside)))],
                            cwd=package, env=ENV, check=True, capture_output=True, timeout=30)
    assert json.loads(result.stdout)["ok"] and zipfile.is_zipfile(outside)


def check_adapter(studio, package, cwd):
    source = shutil.copytree(package / "examples/creative/ferry", cwd / "ferry")
    (source / "SOURCE.md").rename(source / "SKILL.md")
    extensions = cwd / "扩展"
    extensions.mkdir()
    for role in ("screenplay", "storyboard"):
        dest = cwd / ("ferry-" + role)
        cmd(studio, "--skill", "adapt", source, dest, "--role", role, "--description", "渡口",
            "--keep", "6", "--keep", "9-10", "--include", "references/style.md")
        installed = shutil.copytree(dest, extensions / dest.name)
        choice = cmd(studio, "--skill", "choose", role, "--skills", extensions, "--use", dest.name)
        assert Path(choice["path"]) == installed / "SKILL.md"
        for folder in (dest, installed):
            text = (folder / "SKILL.md").read_text(encoding="utf8")
            links = {(folder / unquote(href)).resolve(strict=True) for href in re.findall(r'\]\(([^)]+)\)', text)}
            manager = package / "modules/story-project"
            assert links == {manager / "GUIDE.md", manager / "references" / (role + ".md"),
                             folder / "references/style.md"}


def test_package(tmp):
    builder = ROOT / "distribution/build.py"
    validate = runpy.run_path(str(builder))["validate"]
    for target in ("windows-amd64", "windows-arm64"):
        # Unsupported targets must fail before running Git or Go.
        result = subprocess.run([sys.executable, "-B", builder, "--version", "0.0.0-test",
                                 "--target", target, "--out", tmp / "unsupported"],
                                env=dict(ENV, PATH=""), capture_output=True, text=True, timeout=30)
        assert result.returncode == 2 and target in result.stderr and "Traceback" not in result.stderr
    assert not (tmp / "unsupported").exists()
    for other, body in [("modules/x/SKILL.md", b""), ("broken.md", b"[x](../absent)")]:
        try:
            validate({Path("SKILL.md"): b"", Path(other): body})
        except ValueError:
            pass
        else:
            raise AssertionError(other)
    subprocess.run([sys.executable, "-B", builder, "--version", "0.0.0-test", "--out", tmp],
                   env=ENV, check=True)
    archive, = tmp.glob("*.zip")
    assert archive.with_suffix(".zip.sha256").read_text().split()[0] == hashlib.sha256(archive.read_bytes()).hexdigest()
    location = tmp / "独立 安装"
    with zipfile.ZipFile(archive) as z:
        for item in z.infolist():
            path = Path(z.extract(item, location))
            path.chmod((item.external_attr >> 16) & 0o777)
    package = location / "story-studio"
    assert list(location.rglob("SKILL.md")) == [package/"SKILL.md"]
    assert (package/"agents/openai.yaml").is_file()
    assert (package/"VERSION").read_text().strip() == "0.0.0-test"
    refs = package / "modules/story-project/references"
    cli = (refs / "cli.md").read_text(encoding="utf8")
    media = (package / "design/headless/media-assets.md").read_text(encoding="utf8")
    for name in ("media-list", "media-upload", "media-select", "media-read", "media-check"):
        assert f'"$S/bin/studio" "$P" {name} ' in media
    for lib in ("github.com/hajimehoshi/go-mp3", "golang.org/x/image"):
        license_file = Path("vendor") / lib / "LICENSE"
        assert (package / "LICENSES" / license_file).read_bytes() == (ROOT / license_file).read_bytes()
    assert "安装包和作品库外的工作目录" in cli and '"$S/bin/studio"' in cli
    assert '"$S/workflows/default/WORKFLOW.md"' in (refs / "workflows.md").read_text(encoding="utf8")
    assert 'ln -s' not in (refs / "adapter.md").read_text(encoding="utf8")
    episodes = (refs / "episodes.md").read_text(encoding="utf8")
    assert all(term in episodes for term in ('--note-sections', 'denseScene', 'reusedSources', 'missingCastScenes'))
    assert '"$S/bin/studio" "$P" search' in episodes
    for name in ("default", "ending-first", "free-first"):
        wf = Path("workflows") / name / "WORKFLOW.md"
        assert (package/wf).read_bytes() == (ROOT/".agents/skills/story-workflow"/wf).read_bytes()
    studio = package / "bin/studio"
    assert os.access(studio, os.X_OK)
    assert len(cmd(studio, "help", "media", "--format", "json")["commands"]) == 5
    cwd = tmp / "作品"
    cwd.mkdir()
    before = Path.cwd()
    try:
        os.chdir(cwd)
        for role in ("screenplay", "storyboard"):
            selection = cmd(studio, "--skill", "choose", role)
            guide = Path(selection["path"])
            assert guide == package/"modules"/selection["name"]/"GUIDE.md" and guide.is_file()
            assert cmd(studio, "--skill", "choose", role, "--list")["builtin"] == selection["name"]
        exercise(cwd, studio)
        check_delivery(studio, package, cwd)
        check_adapter(studio, package, cwd)
    finally:
        os.chdir(before)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as d:
        test_package(Path(d).resolve())
