"""CLI work discovery uses only the requested work, never the caller's cwd."""
import json
import subprocess
import tempfile
from pathlib import Path
from docdb_common import ENV, STUDIO, cmd


def exercise(base, studio=STUDIO):
    source = base / "中文 书.初稿.txt"
    source.write_text("\ufeff序幕\n门开了。\n", encoding="utf8")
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
    free = other / "free"
    free.mkdir(parents=True)
    legacy = free / "project.sqlite"
    legacy.touch()
    reject("--root", other)
    legacy.unlink()
    assert cmd(studio, free, "init", '{"title":"已有作品"}')["ok"]
    reject("--root", other)
    assert not (other / "project").exists() and cmd(studio, free, "check")["data"]["saves"] == 0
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
        if not i:
            # Lexical cleanup would resume the wrong book for both arguments.
            real = base / "真实位置"
            (real / "child").mkdir(parents=True)
            link = base / "alias"
            link.symlink_to(real / "child", target_is_directory=True)
            (real / source.name).write_text("不同的小说", encoding="utf8")
            via_link = link / ".." / source.name
            found = cmd(*args[:-1], via_link)
            assert Path(found["source"]).samefile(via_link) and found["status"] == "new"
            relative = subprocess.check_output([*args[:-1], Path("..") / source.name],
                                               cwd=link, env=dict(ENV, PWD=str(link)), timeout=30)
            assert json.loads(relative) == found
            located = cmd(*args, "--root", link / ".." / root.name)
            assert located["status"] == "new" and Path(located["root"]) == real.resolve() / root.name
            assert not (real / root.name).exists()
            nested = base / "nested"
            nested.symlink_to(project / "studio", target_is_directory=True)
            reject("--root", nested / ".." / "invalid")
            source.write_text("序幕\n门开了。\n", encoding="utf8")
            assert cmd(*args)["status"] == "changed"  # Same text without the imported BOM.
            source.write_text("另一本书", encoding="utf8")
            assert cmd(*args)["status"] == "changed"
    assert cmd(studio, project, "check")["data"]["saves"] == 2
    for invalid in (b"\xff", b"\xef\xbb\xbf", b"\xef\xbb\xbf \r\n\t"):
        source.write_bytes(invalid)
        reject("--root", base / "空稿")
        assert not (base / "空稿").exists()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        exercise(Path(tmp))
