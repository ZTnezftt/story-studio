"""Isolated project fixtures and observable Studio operations. Python 3.9+."""
import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import shutil
import sys
import tempfile
import time
import uuid

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from docdb_common import Project, ROOT, STUDIO, cmd, read

HOME = ROOT / '.agent-runs'
BASE = read(HERE / 'sample.json')
READ = 'handoff check brief status changes read checkout history refs impact graph find catalog receipt proposal evidence versions lock-status'.split()
OPS = READ + 'lock renew unlock preview submit'.split()


def require(test, msg):
    if not test:
        raise ValueError(msg)


def private():
    os.umask(0o077)
    HOME.mkdir(mode=0o700, exist_ok=True)
    require(HOME.resolve() == HOME and not HOME.stat().st_mode & 0o077, 'private .agent-runs required')


def fingerprint(root):
    require(root.is_dir() and not root.is_symlink(), 'invalid fixture')
    digest = sha256()
    for path in sorted(root.rglob('*')):
        require(not path.is_symlink(), 'symlink in sample')
        if path.is_dir():
            continue
        require(path.is_file(), 'non-regular sample entry')
        digest.update(os.fsencode(path.relative_to(root)) + b'\0')
        with path.open('rb') as src:
            for chunk in iter(lambda: src.read(131072), b''):
                digest.update(chunk)
        digest.update(b'\0')
    return digest.hexdigest()


def validate(project):
    p = Project(project)
    for op in ('handoff', 'check'):
        result = p.call(op)
        for k, v in BASE[op].items():
            require(result.get(k) == v, 'sample baseline mismatch: '+k)
    require(result['verified'] and not result['diagnostics'], 'verification failed')


def freeze(name):
    private()
    require(Path(name).name == name and name not in ('.', '..'), 'use one project directory name')
    src = ROOT / 'projects' / name
    require(not src.parent.is_symlink(), 'invalid projects directory')
    require((src/'docdb.json').is_file() and (src/'.git').is_dir() and
            not (src/'project.sqlite').exists(), 'expected a current project')
    target = HOME / BASE['id']
    require(not target.exists(), 'frozen sample already exists')
    before = fingerprint(src)
    with tempfile.TemporaryDirectory(dir=HOME) as tmp:
        copy = Path(tmp)/'project'
        shutil.copytree(src, copy, symlinks=True)
        require(before == fingerprint(copy) == fingerprint(src), 'source changed during copy')
        db = copy/'.docdb'
        require(not (db/'pending.json').exists() and not list(db.glob('tx-*')), 'pending transaction')
        for f in db.iterdir():
            if f.name not in ('snapshots', 'epoch'):
                require(f.is_file(), 'unexpected state directory')
                f.unlink()
        validate(copy)
        require(before == fingerprint(src), 'source changed during validation')
        copy.rename(target)
    print(BASE['id'], 'verified and frozen locally')


def mint(sample):
    private()
    path = Path(tempfile.mkdtemp(prefix='lab-', dir=HOME))
    project = path/'project'
    if sample:
        source = HOME / BASE['id']
        before = fingerprint(source)
        shutil.copytree(source, project, symlinks=True)
        require(before == fingerprint(project) == fingerprint(source), 'copy mismatch')
        validate(project)
    else:
        cmd(STUDIO, project, 'demo')
    (path/'fixture').write_text(BASE['id'] if sample else 'demo')
    return path


def step(path, op, args):
    require(op in OPS and isinstance(args, dict) and not {'session','op'} & args.keys(), 'invalid call')
    p = Project(path/'project')
    token = path/'lease'
    if token.exists():
        p.key = token.read_text()
    def ref(target):
        return sha256(str(target).encode()).hexdigest()
    def digest(value):
        return sha256(json.dumps(value, sort_keys=True).encode()).hexdigest()
    started = time.monotonic()
    event = dict(op=op, at=time.time(), ok=False, code='CLIENT_ERROR')
    if op == 'changes':
        event.update(page=digest(args), fullRange=args.get('after') == 0 and
                     args.get('workspace') == 'both' and 1 <= args.get('limit',0) <= 100 and
                     set(args) == {'after','workspace','limit'})
    if op == 'read':
        event['target'] = ref(args.get('target'))
    if op in ('preview','submit'):
        event['targets'] = [ref(x['target']) for x in args.get('edits',[]) if 'target' in x]
        event['payload'] = digest(args)
    try:
        try:
            result = p.request(op, **args)
        except RuntimeError as exc:
            info = exc.args[0]
            if isinstance(info, tuple) and isinstance(info[1], dict):
                event['code'] = info[1].get('code','UNKNOWN')
            if event['code'] == 'SESSION_INVALID':
                token.unlink(missing_ok=True)
            raise
        data = result['data']
        if op == 'changes':
            event['count'] = len(data['items'])
            if data.get('next'):
                event['nextPage'] = digest({k:v for k,v in data['next'].items() if k!='op'})
        if op == 'submit':
            event['response'] = digest(result)
        if op == 'receipt':
            event['response'] = digest(data.get('record'))
        if op == 'lock':
            token.write_text(data.pop('session'))
        elif op == 'unlock':
            token.unlink(missing_ok=True)
        if isinstance(data, dict):
            data.pop('session', None)
            for key in ('through','pendingCount','incomplete','hasMore','recentTruncated','verified','saves'):
                if type(data.get(key)) in (bool, int):
                    event[key] = data[key]
        event.update(ok=True, code='OK', commit=result.get('commit'))
        return result
    finally:
        event['ms'] = round((time.monotonic()-started)*1000)
        with (path/'events.jsonl').open('a') as log:
            print(json.dumps(event), file=log)


def replay():
    path = mint(True)
    try:
        call = lambda op, **kw: step(path, op, kw)['data']
        start = call('handoff')
        require(start['recentTruncated'], 'expected truncated handoff')
        call('lock', actor='agent/test')
        try:
            require(call('handoff')['through'] == start['through'], 'baseline moved')
            rid = uuid.uuid4().hex
            target = 'workspace/'+rid+'.md'
            req = dict(requestId=rid, mode='edit', edits=[dict(target=target, base=0, set=dict(text='test'))])
            call('preview', **req)
            first = step(path, 'submit', req)
            require(step(path, 'submit', req) == first, 'retry changed receipt')
            require(call('read', target=target)['object']['fields']['text']=='test', 'readback failed')
            proof = call('check')
            require(proof['verified'] and proof['saves']==start['through']+1, 'unexpected saves')
        finally:
            call('unlock')
        require(not call('lock-status')['locked'], 'lease leaked')
        from review import review
        require(not review(path)['flags'], 'unexpected protocol violation')
    finally:
        shutil.rmtree(path)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--readonly', action='store_true', help='audit a read-only assignment')
    parser.add_argument('action', choices=['freeze','demo','sample','replay','call','review'])
    parser.add_argument('params', nargs='*')
    a = parser.parse_args()
    private()
    if a.action == 'freeze':
        freeze(*a.params)
    elif a.action in ('demo','sample'):
        print(mint(a.action=='sample').name)
    elif a.action == 'replay':
        replay()
    else:
        name, *rest = a.params
        path = HOME/name
        require(name.startswith('lab-') and path.parent==HOME and path.resolve()==path and
                (path/'fixture').is_file() and (path/'project').resolve()==path/'project', 'invalid lab')
        if a.action == 'review':
            from review import review
            print(json.dumps(review(path, a.readonly), ensure_ascii=False, indent=2))
        else:
            try:
                print(json.dumps(step(path, rest[0], json.loads(rest[1]) if len(rest)>1 else {}), ensure_ascii=False))
            except RuntimeError:
                sys.exit(json.loads((path/'events.jsonl').read_text().splitlines()[-1])['code'])
