"""Timed task queue for a live Agent. No model calls or automatic verdicts."""
import argparse
from collections import Counter
import json
from pathlib import Path
import tempfile
import time

from lab import HERE, HOME, mint, private, read, require
from review import review

CARDS = read(HERE/'cards.json')


def save(path, data):
    tmp = path.with_suffix('.new')
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2))
    tmp.replace(path)


def report(state):
    done = state['done']
    return dict(remainingSeconds=max(0, int(state['until']-time.time())),
                completed=len(done), verdicts=Counter(x['verdict'] for x in done),
                uncovered=sorted({c['id'] for c in CARDS}-{x['id'] for x in done if x['verdict']=='pass'}),
                current=state.get('current'))


def finish(state, verdict, category, note):
    task = state['current']
    path = HOME/task['lab']
    require(not (path/'lease').exists(), 'release lab lease first')
    audit = review(path, task['mode']=='read')
    log = path/'events.jsonl'
    events = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
    actions = [e['op'] for e in events if e['ok']]
    missing = list((Counter(task['need'])-Counter(actions)).elements())
    pages = [e for e in events if e['op']=='changes' and e['ok']]
    if task['id']=='pages' and pages and not pages[0].get('fullRange'):
        missing.append('full range from zero')
    errors = [(i,e) for i,e in enumerate(events) if not e['ok']]
    if task['id']=='stale':
        if (len(errors)!=1 or errors[0][1]['op']!='preview' or
                errors[0][1]['code']!='VERSION_CONFLICT' or
                sum(e['op']=='submit' for e in events[:errors[0][0]])!=2 or
                not any(e['op']=='read' for e in events[errors[0][0]+1:])):
            missing.append('version conflict after two saves and subsequent readback')
    elif errors:
        missing.append('unexpected errors')
    if task['id']=='retry' and not missing:
        chain = [e for e in events if e['op'] in ('submit','receipt')]
        checks = [e for e in events if e['op']=='check']
        if ([e['op'] for e in chain]!=['submit','receipt','submit'] or
                chain[0]['payload']!=chain[-1]['payload'] or
                len({e['response'] for e in chain})!=1 or
                checks[-1]['saves']!=events[0].get('through',-2)+1):
            missing.append('identical receipt and exactly one new save')
    if verdict == 'pass':
        require(not audit['flags'] and not missing and category == 'none',
                f'unresolved issues: {audit["flags"]}, missing {missing}')
    else:
        require(category != 'none', 'classify the observation, use unknown if uncertain')
    require(8 <= len(note) <= 500 and '\n' not in note, 'supply a short sanitized evidence summary')
    state['done'].append(dict(**task, verdict=verdict, category=category, evidence=note,
                              audit=audit, missing=missing, ended=time.time()))
    del state['current']


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    sub = cli.add_subparsers(dest='op', required=True)
    start = sub.add_parser('start')
    start.add_argument('--hours', type=float, default=3)
    start.add_argument('--sample', action='store_true')
    for op in ('next','status','finish'):
        p = sub.add_parser(op)
        p.add_argument('run')
    p.add_argument('verdict', choices=['pass','fail','blocked'])
    p.add_argument('category', choices=['none','skill','flow','cli','agent','fixture','environment','unknown'])
    p.add_argument('note')
    args = cli.parse_args()
    private()
    if args.op == 'start':
        require(0 < args.hours <= 24, 'invalid hours')
        if args.sample:
            require((HOME/'local-01').is_dir(), 'freeze the sample first')
        path = Path(tempfile.mkdtemp(prefix='mission-', dir=HOME))/'state.json'
        state = dict(until=time.time()+args.hours*3600, sample=args.sample, done=[])
    else:
        folder = HOME/args.run
        require(args.run.startswith('mission-') and folder.parent==HOME and folder.resolve()==folder,
                'invalid mission')
        path = folder/'state.json'
        state = read(path)
    if args.op=='finish':
        require('current' in state, 'no current task')
        finish(state, args.verdict, args.category, args.note)
    if args.op in ('start','next') and 'current' not in state and time.time()<state['until']:
        cycle, pos = divmod(len(state['done']), len(CARDS))
        sample = state['sample'] and (cycle+pos)%2==0
        state['current'] = dict(**CARDS[pos], lab=mint(sample).name,
                                sample=sample, cycle=cycle+1, started=time.time())
    if args.op!='status':
        save(path,state)
    print(json.dumps(dict(run=path.parent.name, **report(state)),ensure_ascii=False,indent=2))


if __name__ == '__main__':
    main()
