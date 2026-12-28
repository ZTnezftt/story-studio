"""Interrupt an actual approval at each transaction boundary in a temporary project.

Go's build overlay exposes the private test hook only to this invocation.
No changes to the embedded DocDB files or to the installed binary.
"""
import json
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]

FAULT = r"""package docdb

import "errors"

func (d *DB) TestInterrupt(stage string) {
	d.fault = func(name string) error {
		if name == stage {
			return errors.New("test interruption")
		}
		return nil
	}
}
"""

TEST = r"""package studio

import "testing"

func TestFormalFaultReplay(t *testing.T) {
	for _, stage := range []string{"before-intent", "after-intent", "after-file-1", "after-file-2", "after-save"} {
		t.Run(stage, func(t *testing.T) {
			s := project(t)
			seedAssets(t, s)
			r := approvalRequest(t, s, characterID, false)
			r["session"] = claim(t, s, "human/test")
			s.db.TestInterrupt(stage)
			switch stage {
			case "before-intent":
				rawFail(t, s, "STORAGE_ERROR", r)
			case "after-save":
				rawOK(t, s, r)
			default:
				rawFail(t, s, "RECOVERY_REQUIRED", r)
				rawFail(t, s, "RECOVERY_REQUIRED", M{"op": "formal-versions", "target": characterID})
				rawOK(t, s, M{"op": "recover", "session": r["session"], "confirm": true})
			}
			s.Close()
			rawOK(t, s, r)
			rawOK(t, s, r)
			check := rawOK(t, s, M{"op": "check"})
			if integer(check, "formalVersions") != 1 || integer(check, "saves") != 2 || read(t, s, characterID).Version != 1 {
				t.Fatal(check)
			}
		})
	}
}
"""


def run():
    with tempfile.TemporaryDirectory() as folder:
        tmp = Path(folder)
        overlay = tmp / 'overlay.json'
        files = {}
        for name, source in [
            ('third_party/docdb/formal_fault.go', FAULT),
            ('internal/studio/formal_fault_test.go', TEST),
        ]:
            path = tmp / Path(name).name
            path.write_text(source, encoding='utf-8')
            files[str(ROOT / name)] = str(path)
        overlay.write_text(json.dumps({'Replace': files}), encoding='utf-8')
        subprocess.run([
            'go', 'test', '-overlay', str(overlay), '-count=1', './internal/studio',
            '-run', '^TestFormalFaultReplay$', '-v',
        ], cwd=ROOT, check=True)


if __name__ == '__main__':
    run()
