"""CLI work discovery uses only the requested work, never the caller's cwd."""
import json
import subprocess
import tempfile
from pathlib import Path
from docdb_common import ENV, STUDIO, cmd


def exercise(base, studio=STUDIO):
    source = base / "中文 书.初稿.txt"
    source.write_text("序幕\n门开了。\n", encoding="utf8")
    args = [studio, "--skill", "resolve", "--source", source]
    root = source.with_suffix("")
    project = root / "project"

    def reject(*extra):
        p = subprocess.run(args + list(extra), capture_output=True, env=ENV, timeout=30)
        assert p.returncode, p.stdout

    first = cmd(*args)
    assert first["status"] == "new" and Path(first["project"]) == project
    assert first["title"] == root.name and not root.exists()
    other = base / "另存"
    assert cmd(*args, "--root", other)["root"] == str(other) and not other.exists()
    root.symlink_to(base, target_is_directory=True)
    reject()
    root.unlink()
    root.mkdir()
    unrelated = root / "其他文件"
    unrelated.write_text("keep")
    reject()
    assert unrelated.read_text() == "keep" and not project.exists()
    unrelated.unlink()
    (root / "free").mkdir()
    assert cmd(*args)["status"] == "free" and not project.exists()
    project.mkdir()
    legacy = project / "project.sqlite"
    legacy.touch()
    reject()
    assert not (project / "docdb.json").exists()
    legacy.unlink()
    assert cmd(studio, project, "init", '{"title":"改过名"}')["ok"]
    assert cmd(*args)["status"] == "unverified"
    reject("--root", project / "nested")
    for i, expected in enumerate(["resume", "ambiguous"]):
        req = dict(novelFile=str(source), title="小说", requestId=f"source-{i}")
        assert cmd(studio, project, "import", json.dumps(req), "--with-lock", "agent/editor")["ok"]
        assert cmd(*args)["status"] == expected
        source.write_text("另一本书", encoding="utf8")
        if not i:
            assert cmd(*args)["status"] == "changed"
    assert cmd(studio, project, "check")["data"]["saves"] == 2
    source.write_bytes(b"\xff")
    reject()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        exercise(Path(tmp))
