"""Validate the actual archive with no source tree in the working directory."""
import hashlib
import os
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import zipfile

from docdb_common import ROOT, ENV, cmd
from work_location import exercise


def test_package(tmp):
    builder = ROOT / "distribution/build.py"
    validate = runpy.run_path(str(builder))["validate"]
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
    for name in ("default", "ending-first", "free-first"):
        wf = Path("workflows") / name / "WORKFLOW.md"
        assert (package/wf).read_bytes() == (ROOT/".agents/skills/story-workflow"/wf).read_bytes()
    studio = package / "bin" / ("studio.exe" if os.name == "nt" else "studio")
    assert os.access(studio, os.X_OK)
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
    finally:
        os.chdir(before)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as d:
        test_package(Path(d).resolve())
