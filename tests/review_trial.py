#!/usr/bin/env python3
"""Stage and measure an opt-in, local trial. Read-only unless --edit-copy is requested. No model API required."""
import argparse
from collections import Counter
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import threading
import time


def trial_clock_ns():
    # On macOS Python 3.9, monotonic_ns() starts over in each interpreter.
    # Use the common system clock to compare separate Studio invocations.
    if hasattr(time, 'CLOCK_MONOTONIC') and hasattr(time, 'clock_gettime_ns'):
        return time.clock_gettime_ns(time.CLOCK_MONOTONIC)
    return time.monotonic_ns()


def fingerprint(root):
    """Compare both relative paths and bytes. Never follow a project symlink."""
    if root.is_symlink() or not root.is_dir():
        raise ValueError("Expected a project directory")
    digest, count = hashlib.sha256(), 0
    for path in sorted(root.rglob('*')):
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise ValueError("Trial requires regular project files and directories")
        if path.is_file():
            digest.update(path.relative_to(root).as_posix().encode() + b'\0')
            content = hashlib.sha256()
            with path.open('rb') as stream:
                for chunk in iter(lambda: stream.read(1024 * 1024), b''):
                    content.update(chunk)
            digest.update(content.digest())
            count += 1
    return dict(files=count, sha256=digest.hexdigest())


def show(data):
    print(json.dumps(data, ensure_ascii=False, indent=2))


def prepare(project, dest, edit_copy=False):
    root = Path(__file__).resolve().parents[1]
    if project.is_symlink():
        raise ValueError("Do not stage a symlink")
    src = project.resolve(strict=True)
    dest = dest.resolve()
    if dest.is_relative_to(src) or dest.is_relative_to(root):
        raise ValueError("Choose a new private trial directory outside the repository and project")
    if (src/'.git').is_file() or (src/'.git/objects/info/alternates').exists():
        raise ValueError("Use a standalone project without an external Git store")
    before = fingerprint(src)
    if not (src/'docdb.json').is_file() or not (src/'studio/meta/project.json').is_file():
        raise ValueError("Expected an existing Studio DocDB project")
    dest.mkdir(mode=0o700)
    review = dest/'review'
    (review/'scratch').mkdir(parents=True)
    engine = dest/'engine/bin/studio'
    engine.parent.mkdir(parents=True)
    shutil.copy2(root/'bin/studio', engine)

    def help_json(*path):
        return json.loads(subprocess.check_output([engine, 'help', *path, '--format', 'json']))

    permissions = {c['name']:c['permission'] for g in help_json()['groups']
                   for c in help_json(g['name'])['commands']}
    allowed = sorted(name for name,permission in permissions.items() if permission == 'read'
                     or edit_copy and (permission == 'write' or name in ('lock','unlock','renew','sync','recover')))
    asset_actions = [c['name'] for c in help_json('asset')['commands']]
    # Include the actual source, manuals and selected Skill files, never
    # untracked reports, worktree metadata, ignored projects or prior runs.
    paths = subprocess.check_output(['git', 'ls-files', '-z'], cwd=root).split(b'\0')
    for name in filter(None, paths):
        rel = Path(os.fsdecode(name))
        if rel.parts[0] in ('projects', 'bin', '.agent-runs', 'deliveries') or rel.name.endswith(('-review-findings.md', '.log')):
            continue
        p = root/rel
        if not p.is_file() or p.resolve() != p:
            raise ValueError("Expected tracked regular files")
        (review/rel).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(p, review/rel)
    source = fingerprint(review)
    copy = review/'projects'/src.name
    shutil.copytree(src, copy, symlinks=True)
    if fingerprint(copy) != before or fingerprint(src) != before:
        raise RuntimeError("Source or copy changed while preparing, discard this trial")
    wrapper = review/'bin/studio'
    wrapper.parent.mkdir()
    shutil.copyfile(__file__, wrapper)
    wrapper.chmod(0o700)
    state = dict(project=src.name, initial=before, allowed=allowed, editCopy=edit_copy,
                 permissions=permissions, assetActions=asset_actions,
                 binary=hashlib.sha256(engine.read_bytes()).hexdigest(),
                 head=subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=root, text=True).strip(),
                 source=source)
    (dest/'trial.json').write_text(json.dumps(state), encoding='utf8')
    show(dict(review=str(review), initial=before, binary=state['binary']))


def observe(args):
    """A convenience guard and meter, not a security sandbox or a transcript."""
    base = Path(__file__).resolve().parents[2]
    meta = json.loads((base/'trial.json').read_bytes())
    project = base/'review/projects'/meta['project']
    pid = os.getpid()
    log = os.open(base/'events.jsonl', os.O_CREAT | os.O_APPEND | os.O_WRONLY | os.O_NOFOLLOW, 0o600)
    phase = os.environ.get('TRIAL_PHASE')
    if phase not in ('start','continuous','resume','revision','query','handoff','failure'):
        phase = 'unspecified'
    probe = os.environ.get('TRIAL_PROBE') == '1'

    def record(event, **values):
        data = dict(event=event, pid=pid, ns=trial_clock_ns(), phase=phase, probe=probe, **values)
        os.write(log, json.dumps(data).encode()+b'\n')

    def op_name(op):
        return op if isinstance(op, str) and op in meta['allowed'] else 'denied'

    stream = False
    help_flags = ('help', '--help', '-h')
    if not args or args[0] in help_flags:
        op = 'help'
    elif Path(args[0]).resolve() != project:
        op = 'denied'
    elif len(args) == 1 or args[1] in ('--format', '--json-out'):
        op, stream = 'stream', True
    elif args[1] in help_flags or (len(args) > 2 and args[2] in ('--help', '-h') and '--' not in args):
        op = 'help'
    else:
        op = op_name(args[1])
    if op == 'asset':
        idx = 4 if args[2:3] == ['--edition'] else 2
        if len(args)>idx and args[idx] in meta['assetActions']:
            op += ' '+args[idx]
    record('start', op=op)
    if op == 'denied':
        record('end', code=2, size=0)
        sys.exit("Only permitted operations on the staged project are available")
    env = {k: v for k, v in os.environ.items() if not k.startswith(('STUDIO_', 'DOCDB_', 'GIT_'))}
    if meta.get('editCopy') and 'STUDIO_SESSION' in os.environ:
        env['STUDIO_SESSION'] = os.environ['STUDIO_SESSION']
    proc = subprocess.Popen([base/'engine/bin/studio', *args], env=env,
                            stdin=subprocess.PIPE if stream else None, stdout=subprocess.PIPE, bufsize=0)

    def send(line):
        try:
            req = json.loads(line)
            name = op_name(req.get('op')) if isinstance(req, dict) else 'denied'
        except (ValueError, UnicodeError):
            name = 'denied'
        record('request', op=name)
        # Keep the one-response-per-line contract, even for a refused op.
        raw = memoryview(line + b'\n' if name != 'denied' else b'{"op":"denied"}\n')
        while raw:
            raw = raw[os.write(proc.stdin.fileno(), raw):]

    def pump():
        # Forward requests as they arrive. Many clients wait for the reply
        # before issuing another line on this same process.
        try:
            buf = b''
            while True:
                chunk = os.read(0, 65536)
                if not chunk:
                    if buf:
                        send(buf)
                    break
                *lines, buf = (buf + chunk).split(b'\n')
                for line in lines:
                    send(line)
        except BrokenPipeError:
            pass
        finally:
            proc.stdin.close()

    if stream:
        threading.Thread(target=pump, daemon=True).start()
    count = 0
    # Parse only the NDJSON status bit. Never log an error, body, argument,
    # path, session, user-supplied operation or request ID.
    responses = failures = malformed = 0
    pending = bytearray()
    try:
        while True:
            raw = memoryview(os.read(proc.stdout.fileno(), 65536))
            if not raw:
                break
            if stream:
                pending.extend(raw)
                start = 0
                while (end := pending.find(b'\n', start)) >= 0:
                    try:
                        success = json.loads(pending[start:end])['ok']
                        if type(success) is not bool:
                            raise ValueError()
                        responses += 1
                        failures += int(not success)
                    except (ValueError, KeyError, TypeError, RecursionError):
                        malformed += 1
                    start = end+1
                del pending[:start]
            while raw:
                n = os.write(1, raw)
                count += n
                raw = raw[n:]
    except BrokenPipeError:
        proc.terminate()
    finally:
        code = proc.wait()
        record('end', code=code, size=count, responses=responses, failures=failures, malformed=malformed+bool(pending))
        os.close(log)
    return code


def summary(dest, project=None):
    state = json.loads((dest/'trial.json').read_bytes())
    review = dest/'review'
    after = fingerprint(review/'projects'/state['project'])
    trace = dest/'events.jsonl'
    events = [json.loads(line) for line in trace.read_bytes().splitlines()] if trace.exists() else []
    starts = [e for e in events if e['event'] == 'start']
    ends = [e for e in events if e['event'] == 'end']
    reads = Counter(e['op'] for e in [*starts, *(x for x in events if x['event'] == 'request')])
    help_count, streams, denied = (reads.pop(k, 0) for k in ('help', 'stream', 'denied'))
    probes = Counter(e['op'] for e in events if e.get('probe') and e['event'] in ('start','request')
                     and e['op'] not in ('stream','denied','help'))
    phases = {}
    for e in events:
        bucket = phases.setdefault(e.get('phase','unspecified'), Counter())
        if e['event']=='end':
            bucket['processes'] += 1
            bucket['stdoutBytes'] += e['size']
            bucket['failedProcesses'] += int(e['code']!=0)
            bucket['failedStreamRequests'] += e.get('failures',0)
        elif e['op'] not in ('stream','denied','help'):
            bucket['commands'] += 1
            bucket['probes'] += int(e.get('probe',False))
    scripts = [p for p in (review/'scratch').rglob('*.py') if p.is_file() and not p.is_symlink()]
    actual_binary = hashlib.sha256((dest/'engine/bin/studio').read_bytes()).hexdigest()
    result = dict(binary=state['binary'], head=state['head'], source=state['source'], initial=state['initial'],
                  binaryUnchanged=actual_binary == state['binary'],
                  copyUnchanged=after == state['initial'], starts=len(starts), finished=len(ends),
                  failedProcesses=sum(e['code'] != 0 for e in ends), streams=streams, helps=help_count,
                  denied=denied, reads=sum(n for k,n in reads.items() if state['permissions'][k.split()[0]]=='read'),
                  commands=sum(reads.values()), probes=dict(probes), phases=phases, editCopy=state['editCopy'],
                  operations=dict(sorted(reads.items())), failedProbeProcesses=sum(e['code']!=0 and e.get('probe',False) for e in ends),
                  streamResponses=sum(e.get('responses',0) for e in ends),
                  streamRequests=sum(e['event']=='request' for e in events),
                  malformedStreamResponses=sum(e.get('malformed',0) for e in ends),
                  failedStreamRequests=sum(e.get('failures',0) for e in ends),
                  stdoutBytes=sum(e['size'] for e in ends), pythonFiles=len(scripts),
                  pythonLines=sum(len(p.read_bytes().splitlines()) for p in scripts))
    if starts and ends:
        result['firstToLastSeconds'] = round((max(e['ns'] for e in ends)-min(e['ns'] for e in starts))/1e9, 3)
    if project is not None:
        result['sourceUnchanged'] = fingerprint(project) == state['initial']
    show(result)
    if not ((state['editCopy'] or result['copyUnchanged']) and result['binaryUnchanged'] and
            not result['malformedStreamResponses'] and result['streamRequests']==result['streamResponses'] and
            result.get('sourceUnchanged', True) and len(starts) == len(ends)):
        raise SystemExit(1)


if __name__ == '__main__':
    if Path(__file__).name == 'studio':
        sys.exit(observe(sys.argv[1:]))
    parser = argparse.ArgumentParser(description=__doc__)
    actions = parser.add_subparsers(dest='action', required=True)
    prep = actions.add_parser('prepare')
    prep.add_argument('project', type=Path)
    prep.add_argument('dest', type=Path)
    prep.add_argument('--edit-copy', action='store_true', help='Allow creation and revision only in the private copy')
    report = actions.add_parser('summary')
    report.add_argument('dest', type=Path)
    report.add_argument('--project', type=Path)
    args = parser.parse_args()
    if args.action == 'prepare':
        prepare(args.project, args.dest, args.edit_copy)
    else:
        summary(args.dest, args.project)
