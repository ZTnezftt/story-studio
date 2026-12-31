"""Eight saved-view queries. Run once for answers or compare two binaries on one synthetic cut."""
import argparse
import json
from pathlib import Path
from random import Random
from statistics import median
import subprocess
from tempfile import TemporaryDirectory
from time import perf_counter

from consistency import asset_plan, board, create, edit, script, shot
from docdb_common import ENV, STUDIO, Project


def line(i):
    return f'第{i}回，你回来啦。'


def numbers(i):
    return list(range(1, 17 if i == 1 else 16))


def populate(p, root):
    work = script(8)
    for i, episode in enumerate(work['episodes'], 1):
        scene = episode['scenes'][0]
        scene['blocks'][0]['text'] = '乙接过钥匙。'
        scene['blocks'][1]['text'] = line(i)
    work = create(p, work)
    boards = []
    assignments = []
    for i in range(1, 9):
        shots, roles = [], {}
        for n in numbers(i):
            cue = [dict(speaker='甲', text=line(i))] if n == 2 else []
            shots.append(shot(n, action='乙举起伞和钥匙。' if n % 3 else '空客厅', audio=cue,
                              links=[dict(kind='source', target=f'a{i}')]))
            role = dict(setting=['room'], visible=['person', 'key'])
            if n % 3:
                role['visible'].extend(['umbrella', 'speaker'])
            if cue:
                role['voice'] = ['speaker']
            roles[f'm{n}'] = role
        cut = board(p, work, i, shots)
        boards.append(cut['id'])
        assignments.append(dict(board=cut['id'], shots=roles))
    elements = [dict(key=k, kind=kind, name=name, visual='定向回归', evidence=[work['keys']['a1']])
                for k, kind, name in [('room', 'location', '客厅'), ('person', 'character', '乙'),
                                      ('speaker', 'character', '甲'), ('key', 'prop', '钥匙'),
                                      ('umbrella', 'prop', '伞')]]
    p.save(asset_plan(p, root, 'all', elements=elements, assignments=assignments))
    plan = p.call('finalize', target=work['id'])['plan']
    p.call('finalize', requestId='approve', confirm=True, reason='对照正式稿', **plan['confirmInput'])
    edit(p, work['keys']['b1'], dict(text='新对白。'), 'revise')
    assert p.call('brief')['through'] == 12
    return work, boards


def check(binary, p, work, boards):
    raw = []
    def read(*args, lines=None):
        result = subprocess.check_output([binary, p.path, *args], env=ENV, input=lines, timeout=120)
        raw.append(result)
        if lines is None:
            return json.loads(result)['data']
        return [json.loads(row)['data'] for row in result.splitlines()]

    filters = [('person', 'visible'), ('person', 'voice'), ('key', 'visible'),
               ('umbrella', 'visible'), ('room', 'setting')]
    queries = json.dumps([dict(name=name, role=role) for name, role in filters])
    uses = read('asset', 'uses', '--batch', queries, '--exact')
    cards = read('asset', 'overview', '--summary')
    clues = read('asset', 'compare', '--all', '--text', '--summary')
    reqs = [
        dict(op='search', kind='shot', q='乙', limit=500,
             **(dict(groupBy='board') if binary == STUDIO else dict(summaryOnly=True))),
        dict(op='search', q=line(2)),
        dict(op='catalog', kind='storyboard', fields=['id', 'data']),
        dict(op='formal-versions', target=work['id']),
        dict(op='shot-context', target=work['id'], speechSummary=True),
        dict(op='shot-context', target=boards[0], selection='affected'),
    ]
    lines = ''.join(json.dumps(dict(r, at=12), ensure_ascii=False) + '\n' for r in reqs).encode()
    hits, quote, catalog, formal, totals, change = read(lines=lines)
    expected = {bid: numbers(i) for i, bid in enumerate(boards, 1)}
    named = {bid: [n for n in ids if n % 3] for bid, ids in expected.items()}
    # 1–4. Mentions, visibility, voice, props and sets are independent.
    assert [u['count'] for u in uses] == [121, 0, 121, 81, 121]
    for u, want, pair in zip(uses, [expected, {}, expected, named, expected], filters):
        assert (u['key'], u['role']) == pair
        assert {g['board']: g['shots'] for g in u['groups']} == want
    if binary == STUDIO:
        places = [(h['board'], n) for h in hits['items'] for n in h['shots']]
    else:
        places = [(h['root'], h['location']['shotNumber']) for h in hits['items']]
    assert places == [(b, n) for b, group in named.items() for n in group]
    assert {h['kind'] for h in quote['items']} == {'block', 'shot'}
    assert all(h['location']['episodeNumber'] == 2 for h in quote['items'])
    for h in quote['items']:
        # Before the field-based search, an audio excerpt contained raw JSON.
        excerpt = h.pop('excerpt')
        assert line(2) in excerpt
        if binary == STUDIO:
            assert '"speaker":' not in excerpt
        if h['kind'] == 'shot':
            assert h['location']['shotNumber'] == 2
            if binary == STUDIO:
                assert h['location'].pop('sceneKey') == 'room'
    assert cards['counts']['location'] == 1
    assert {s['scene'] for b in catalog['items'] for s in b['data']['scenes']} == {'客厅'}
    # 5–6. An approved script, a later rewrite and textual clues.
    assert formal['hasDraft'] and formal['latestFormalVersion'] == 1
    assert clues['checkedShots'] == 121 and clues['skippedShots'] == clues['findingCount'] == 0
    assert clues['textCounts'] == dict(actionNameOutsideCast=121, visibleNoName=161), clues
    # 7–8. Actual cues by cut and a pending suggestion on shot 2.
    assert len(totals['items']) == 8
    for i, group in enumerate(totals['items'], 1):
        count = sum(ch.isalnum() for ch in line(i))
        assert group['board'] == boards[i-1]
        assert group['speakers'] == [dict(speaker='甲', cues=1, spokenChars=count)]
        assert group['timing']['durationMs'] == 2000 * len(numbers(i))
        assert group['timing']['shots'] == len(numbers(i))
    assert change['pageCounts']['pendingSuggestions'] == 1
    assert len(raw) == 4
    return (uses, cards, clues, places, quote, catalog, formal, totals, change), b''.join(raw)


def verify(p, work, boards):
    assert p.call('brief')['through'] == 12 and p.call('check')['verified']
    assert p.asset('compare', 'person', '--text', '--summary')['data']['counts']['mention'] == 81
    agg = p.call('aggregate', collection='shots', groupBy=['parent'],
                 metrics={'chars': {'sum': 'spokenChars'}, 'ms': {'sum': 'durationMs'}})
    assert {r['group']['parent']: r['metrics'] for r in agg['items']} == {
        b: dict(chars=sum(ch.isalnum() for ch in line(i)), ms=2000*len(numbers(i)))
        for i, b in enumerate(boards, 1)}
    with p.lock('agent/manager'):
        edit(p, work['keys']['b1'], dict(text=line(1)), 'revert')
    state = p.call('formal-versions', target=work['id'])
    assert not state['hasDraft'] and not state['draft']['contentChanged']
    changes = p.call('shot-context', target=boards[0], selection='affected')
    assert changes['pageCounts']['pendingSuggestions'] == 1
    assert p.call('brief')['through'] == 13 and p.call('check')['verified']


def measure(root, baseline=None, rounds=1, tokens=False):
    p = Project(root / 'synthetic')
    p.call('init', title='八项只读对照')
    with p.lock('agent/manager'):
        work, boards = populate(p, root)
    variants = {'current': STUDIO}
    if baseline:
        variants['baseline'] = baseline
    samples = {k: [] for k in variants}
    output, reference = {}, None
    rng = Random(22)
    for i in range(0 if baseline or rounds > 1 else 1, rounds + 1):
        for name in rng.sample(list(variants), len(variants)):
            start = perf_counter()
            answers, stdout = check(variants[name], p, work, boards)
            elapsed = (perf_counter() - start) * 1000
            if i:
                samples[name].append(round(elapsed, 2))
            if reference is None:
                reference = answers
            assert answers == reference, (name, i)
            output[name] = stdout
    verify(p, work, boards)
    data = {k: dict(medianMs=median(v), samplesMs=v, bytes=len(output[k]), processes=4)
            for k, v in samples.items()}
    if tokens:
        js = "const t=require('tiktoken').get_encoding('o200k_base');" \
             "console.log(t.encode(require('node:fs').readFileSync(0,'utf8')).length);t.free();"
        for name, raw in output.items():
            data[name]['o200k_base'] = int(subprocess.check_output(['node', '-e', js], input=raw, env=ENV))
    return data


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--baseline', type=Path, help='已有批量反查与发声汇总的旧版 studio 路径')
    parser.add_argument('--rounds', type=int, default=1)
    parser.add_argument('--tokens', action='store_true', help='使用可选的 Node tiktoken 计算实际输出 token')
    args = parser.parse_args()
    if args.rounds < 1:
        parser.error('--rounds 必须为正数')
    with TemporaryDirectory(prefix='studio-cost-') as directory:
        print(json.dumps(measure(Path(directory), **vars(args)), indent=2))
