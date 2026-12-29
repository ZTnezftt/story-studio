"""Rotate acceptance scenarios under a wall-clock budget with isolated child processes."""
import argparse
from collections import Counter
import json
import math
import os
import random
import signal
import subprocess
import sys
import tempfile
import time

from lab import HERE, HOME, ROOT, private
from docdb_common import ENV

CASES = {
    'io': ['agent_io.py'],
    'handover': ['creative.py'],
    'edges': ['agent_workflow_edges.py'],
    'assets': ['asset_extraction.py'],
    'crash': ['docdb_integrity.py'],
    'formal': ['formal_recovery.py'],
    'bulk': ['agent_scale.py', '--batch'],
    'drafts': ['agent_scale.py'],
    'episodes': ['agent_workflow.py'],
    'writers': ['management.py'],
    'sample': ['endurance/lab.py', 'replay'],
}


def execute(case, budget):
    with tempfile.TemporaryDirectory(prefix='round-', dir=HOME) as tmp:
        child = subprocess.Popen([sys.executable, '-B', *CASES[case]], cwd=HERE.parent,
                                 env=dict(ENV, TMPDIR=tmp, PYTHONOPTIMIZE=''),
                                 stdout=subprocess.DEVNULL, stderr=subprocess.PIPE,
                                 start_new_session=True)
        try:
            _, err = child.communicate(timeout=budget)
        except BaseException as exc:
            try:
                os.killpg(child.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            child.communicate()
            if isinstance(exc, subprocess.TimeoutExpired):
                return 'timeout', {}
            raise
        if not child.returncode:
            return 'pass', {}
        # Keep file and line only. Traceback messages may contain project data.
        import re
        frames = re.findall(r'File "[^"]*/([\w.-]+\.py)", line (\d+)', err.decode(errors='replace'))
        return 'fail', dict(exit=child.returncode, frames=frames[-4:])


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument('--hours', type=float, help='repeat until the deadline, default one cycle')
    cli.add_argument('--seed', type=int, default=1)
    cli.add_argument('--timeout', type=int, default=600)
    cli.add_argument('--case', action='append', choices=CASES)
    cli.add_argument('--sample', action='store_true', help='include frozen local sample')
    args = cli.parse_args()
    if args.timeout <= 0 or (args.hours is not None and not 0 < args.hours <= 24):
        cli.error('expected positive timeout and 0 < hours <= 24')
    private()
    cases = args.case or [k for k in CASES if k not in ('sample', 'writers')]
    if args.sample and 'sample' not in cases:
        cases.append('sample')
    if 'sample' in cases and not (HOME/'local-01').is_dir():
        cli.error('freeze a sample first')
    out = HOME / tempfile.mkdtemp(prefix='run-', dir=HOME)
    print(out, flush=True)
    rng = random.Random(args.seed)
    total, passed = Counter(), Counter()
    start = time.monotonic()
    deadline = start + args.hours*3600 if args.hours else math.inf
    run = dict(seed=args.seed, cases=list(cases), hours=args.hours, timeout=args.timeout,
               revision=subprocess.check_output(['git','rev-parse','HEAD'], cwd=ROOT, env=ENV, text=True).strip())
    cycle = 0
    while True:
        cycle += 1
        rng.shuffle(cases)
        for case in cases:
            begin = time.monotonic()
            left = deadline-begin
            if left <= 0:
                break
            result, detail = execute(case, min(left, args.timeout))
            if result == 'timeout' and left < args.timeout:
                result = 'budget'
            event = dict(cycle=cycle, case=case, result=result,
                         seconds=round(time.monotonic()-begin, 3), **detail)
            total[result] += 1
            if result == 'pass':
                passed[case] += 1
            with (out/'events.jsonl').open('a') as log:
                print(json.dumps(event), file=log)
            print(event, flush=True)
            report = dict(run, totals=total, passes=passed, uncovered=sorted(set(cases)-set(passed)))
            (out/'temp').write_text(json.dumps(report, indent=2))
            (out/'temp').replace(out/'summary.json')
        if args.hours is None or time.monotonic() >= deadline:
            break
    return 1 if total['fail'] or total['timeout'] else 2 if set(cases)-set(passed) else 0


if __name__ == '__main__':
    sys.exit(main())
