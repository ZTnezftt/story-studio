"""CLI delivery regression tests in disposable venues only."""
import json
from pathlib import Path
import subprocess
import tempfile
import zipfile

from docdb_common import ENV, STUDIO, Project, cmd


def output_options(folder, project):
    def run(*args):
        return subprocess.run([STUDIO, project.path, *args], cwd=folder, capture_output=True,
                              env=ENV, timeout=30)

    for opts in ({"preveiw": True}, {"preview": "yes"}, {"preview": None},
                 {"preveiw": True, "output": "named.zip"},
                 {"preview": "yes", "output": "named.zip"}, {"bogus": 1},
                 {"preview": True, "output": "named.zip"}):
        p = run("export", json.dumps(opts))
        assert p.returncode and json.loads(p.stdout)["error"]["code"] == "INVALID_REQUEST", opts
        assert not list(folder.glob("*.zip")), opts

    p = run("export", '{"preview":true}')
    assert p.returncode == 0 and "content" not in json.loads(p.stdout)["data"]
    assert not list(folder.glob("*.zip"))
    for args in ([], ['{"preview":false,"output":"named.zip"}']):
        p = run("export", *args)
        assert p.returncode == 0, p.stdout
        with zipfile.ZipFile(folder / json.loads(p.stdout)["data"]["output"]) as z:
            assert not z.testzip()
    assert len(list(folder.glob("*.zip"))) == 1
    assert (folder / "deliveries/StoryStudio.zip").is_file()
    indexed = run("export", '{"format":"zip","preview":true,"episodeIndex":true}', "--json-out", "review.json")
    assert indexed.returncode == 0, indexed
    rows = json.loads((folder / "review.json").read_bytes())["data"]["episodeIndex"]
    assert rows and rows[0]["shots"] and rows[0]["durationMs"]
    replay = run("export", '{"selectionFile":"review.json"}')
    assert replay.returncode == 0, replay
    saved = json.loads(replay.stdout)["data"]
    assert saved["output"] == "deliveries/StoryStudio-2.zip"
    assert saved["boardByEpisode"][rows[0]["episode"]] == rows[0]["board"]
    for opts in ({"selectionFile":"review.json","at":1},{"selectionFile":"review.json","target":"other"},
                 {"episodeIndex":True}, {"output":str(project.path / "in-project.zip")}):
        p = run("export", json.dumps(opts))
        assert p.returncode and not (project.path / "in-project.zip").exists(), (opts, p.stdout)
    p = subprocess.run([STUDIO, project.path, "export"], cwd=project.path, capture_output=True, env=ENV, timeout=30)
    assert p.returncode and not (project.path / "deliveries").exists()
    path = folder / "named.zip"
    original = path.read_bytes()
    p = run("export", '{"output":"named.zip"}')
    assert p.returncode and json.loads(p.stdout)["error"]["code"] == "OUTPUT_ERROR"
    assert path.read_bytes() == original
    for key, value in (("watch", "true"), ("whatch", True)):
        p = run("serve", json.dumps({"port": 0, key: value}))
        assert p.returncode and not p.stdout and key.encode() in p.stderr


def main():
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        project = Project(root / "project")
        cmd(STUDIO, project.path, "demo")
        output_options(root, project)
        assert project.call("check")["verified"]
        assert not project.call("lock-status")["locked"]
    print("delivery OK")


if __name__ == "__main__":
    main()
