"""Interrupt an actual approval at each transaction boundary in a temporary project.

Go's build overlay exposes the private test hook only to this invocation.
No changes to the embedded DocDB files or to the installed binary.
"""
import json
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
STAGES = ('before-intent', 'after-intent', 'after-file-1', 'after-file-2',
          'after-install-sync', 'after-save')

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
	for _, stage := range []string{STAGES} {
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
""".replace('STAGES', ', '.join(map(json.dumps, STAGES)))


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
        # Go honors PWD even when it is a different spelling of cwd
        # (e.g. /var vs /private/var). Overlay paths must match exactly.
        result = subprocess.run([
            'go', 'test', '-overlay', str(overlay), '-count=1', './internal/studio',
            '-run', '^TestFormalFaultReplay$', '-json',
        ], cwd=ROOT, env=dict(os.environ, PWD=str(ROOT)), stdout=subprocess.PIPE, text=True)
        passed = set()
        for line in result.stdout.splitlines():
            event = json.loads(line)
            if 'Output' in event:
                print(event['Output'], end='')
            if event['Action'] == 'pass' and 'Test' in event:
                passed.add(event['Test'])
        result.check_returncode()
        missing = {f'TestFormalFaultReplay/{stage}' for stage in STAGES} - passed
        if missing:
            raise RuntimeError(f'Fault tests did not run or pass: {sorted(missing)}')


if __name__ == '__main__':
    run()
