"""Small, disposable regression for CLI receipts, alternate cuts and pinned asset checks."""
import json
import subprocess
from copy import deepcopy
from pathlib import Path
from tempfile import TemporaryDirectory

from agent_batch import populate
from docdb_common import ENV, STUDIO, Project, dump, read


def run(p, *args, fail=False, output='agent'):
    env = dict(ENV, STUDIO_FORMAT=output)
    if p.key:
        env['STUDIO_SESSION'] = p.key
    result = subprocess.run([STUDIO, p.path, *args], env=env, capture_output=True, text=True, timeout=60)
    assert bool(result.returncode) == fail, (args, result.stdout[:300], result.stderr[:300])
    return result.stdout + result.stderr


def receipts(p, root, board):
    brief = run(p, 'brief')
    assert brief.startswith('<') and 'through' in brief
    assert json.loads(run(p, 'brief', '--format', 'json'))['ok']
    assert json.loads(run(p, 'brief', '{"view":"full"}'))['ok']
    assert json.loads(run(p, 'brief', '--compact'))['ok']
    assert json.loads(run(p, 'brief', output='json'))['ok']
    assert 'STUDIO_FORMAT' in run(p, 'brief', output='oops', fail=True)
    assert json.loads(run(p, 'brief', '--format', 'json', output='oops'))['ok']
    assert '<' in run(p, 'asset', 'boards')
    help_text = run(p, 'brief', '--help')
    assert help_text.startswith('<') and 'brief' in help_text
    assert '正文' in run(p, 'export', json.dumps(dict(target=board, format='md', output='unused.md')), fail=True)
    assert run(p, 'export', json.dumps(dict(target=board, format='md')), '--raw').startswith('#')
    board_tag = p.call('get', id=board)['ifMatch']
    shots = p.list('catalog', parent=board)
    def change(o):
        return dict(op='update', id=o['id'], ifMatch=p.call('get', id=o['id'])['ifMatch'],
                    set=dict(durationMs=2500))
    ops = [change(o) for o in shots]
    wrong = dict(ops[0], set=dict(order=2, durationMs=2200))
    assert 'swap' in run(p, 'save', json.dumps(dict(preview=True, ops=[wrong])), fail=True)
    edit = p.edit(shots[0]['id'], dict(order=2))
    assert 'swap' in run(p, 'preview', json.dumps(dict(mode='edit', edits=[edit])), fail=True)
    req = dict(requestId='duration', ops=ops)
    assert '预览未保存' in run(p, 'save', json.dumps(dict(req, preview=True)))
    plan = p.call('save', preview=True, **req)['summary']
    assert plan['boardCount'] == plan['episodeNumber'] == 1
    assert plan['shotsChanged'] == plan['durationChanged'] == 2
    assert plan['pictureChanged'] == plan['referencesChanged'] == plan['shotsMoved'] == 0
    assert plan['orderChanged'] is False
    with p.lock('agent/editor'):
        side = root/'write.json'
        text = run(p, 'save', json.dumps(req), '--json-out', side)
        assert '<save commit=' in text and '已保存' in text and '顺序未变' in text and '改时长 2 镜' in text, text
        saved = read(side)
        assert saved['data']['summary'] == dict(plan, requestId='duration')
        assert json.loads(run(p, 'save', json.dumps(req), '--format', 'json')) == saved
        assert json.loads(run(p, 'save', json.dumps(req), '--compact')) == saved
        swap = dict(requestId='swap', ops=[dict(op='update', id=board, ifMatch=board_tag, swap=['m1','m2'])])
        order = p.call('save', **swap)['summary']
        assert order['orderChanged'] and order['shotsMoved'] == 2 and order['durationChanged'] == 0
        again = p.edit(shots[0]['id'], dict(durationMs=2500))
        unchanged = p.call('submit', mode='edit', requestId='unchanged', edits=[again])
        assert unchanged['summary']['status'] == 'metadataOnly' and unchanged['summary']['shotsChanged'] == 0
        assert p.request('save', **req) == saved == p.call('receipt', requestId='duration')['record']
        assert p.call('change-summary', requestIds=['duration'])['items'][0]['status'] == 'superseded'
        note = dict(requestId='note', mode='edit', edits=[dict(target='workspace/done.md', base=0,
                                                               set=dict(text='仅为内部记录'))])
        assert '仅内部笔记' in run(p, 'submit', json.dumps(note))
        assert p.call('submit', **note)['summary']['status'] == 'notesOnly'
        cand = p.edit(shots[1]['id'], dict(action='候选画面'))
        suggestion = p.call('submit', mode='candidate', requestId='candidate', edits=[cand])
        assert suggestion['summary']['status'] == 'candidate' and not suggestion['summary']['objectCount']
        assert p.call('adopt', candidate=suggestion['candidate'], confirm=True,
                      requestId='use')['summary']['pictureChanged'] == 1


def review(p, root):
    with p.lock('agent/manager'):
        initial = p.call('review')
        assert initial['after'] == 0 and initial['through'] == p.call('brief')['through']
        assert initial['expand'] == ['project-diff','impact']
        args = dict(reviewToken=initial['token'], limit=1)
        text = run(p, 'project-diff', json.dumps(args), '--json-out', root/'page.json')
        page = read(root/'page.json')['data']
        assert 'pageFiles' in text and 'pageObjects' in text and 'cursor' in text, text[:200]
        assert page['hasMore'] and page['fileCount'] == initial['fileCount']
        assert len(page['files']) == len(page['objects']) == 1
        more = p.call('project-diff', cursor=page['next'], **args)
        assert more['files'][0]['path'] != page['files'][0]['path']
        assert len(p.list('impact', workspace='both', limit=1)) == initial['changedReferences']
        p.snapshot('已检查小样', expected_stale=initial['changedReferences'])
        assert p.call('review')['fileCount'] == 0
        p.save(dict(mode='edit', requestId='next-round', edits=[p.edit('workspace/done.md', dict(text='再核'))]))
        later = p.call('review')
        assert later['after'] == initial['through'] and later['through'] == initial['through']+1
        assert later['fileCount'] > 0 and '仅汇总' in run(p, 'review')
        p.request('project-diff', error='VERSION_CONFLICT', **args)


def assets(p, root, groups, picks, script):
    def preview(name, board):
        file = root/name
        req = dict(format='zip', preview=True, episodeIndex=True, boardByEpisode={script['keys']['e2']:board})
        assert '<' in run(p, 'export', json.dumps(req), '--json-out', file)
        return file

    def selected(file, *args):
        return p.asset(*args, '--selection-file', file)

    # The first save contains the script alone. No registered shots and no
    # missing shot numbers cannot establish coverage for either episode.
    empty = root/'unboarded.json'
    run(p, 'export', '{"format":"zip","preview":true,"episodeIndex":true,"at":1}', '--json-out', empty)
    no_boards = selected(empty, 'audit')['data']
    assert no_boards['status'] == 'incomplete' and no_boards['missingBoards'] == [1,2]
    assert no_boards['missingShotCount'] == 0 and no_boards['shotCount'] == 0
    run(p, 'export', json.dumps(dict(selectionFile=str(empty), output=str(root/'script-only.zip'))))
    assert (root/'script-only.zip').is_file()
    initial = p.call('brief')
    def card(key, kind, name):
        return dict(key=key, kind=kind, name=name, visual='特点：清晰', evidence=[script['keys']['a1']])
    batch = dict(project=initial['project'], at=initial['through'], requestId='two-boards',
                 assignments=groups[:2], elements=[card('room','location','门厅'),card('key','prop','钥匙')])
    path = root/'batch.json'
    dump(path, dict(batch, assignments=groups, requestId='all-cuts'))
    broken = p.asset('plan', '@'+str(path))
    links = [link for edit in broken['edits'] for link in edit.get('refs', []) if link['kind']=='visible']
    assert len(links) == 3
    links[1]['version'] = 999
    with p.lock('agent/artist'):
        for op in ('preview', 'submit'):
            p.request(op, error='INVALID_REFERENCE', **broken)
        assert p.call('brief')['through'] == initial['through']
        assert p.asset('audit', '--summary')['data']['missingShotCount'] == 6
    dump(path, batch)
    req = json.loads(run(p, 'asset', 'plan', '@'+str(path), '--format', 'json'))
    with p.lock('agent/artist'):
        p.save(req)
    first = preview('first.json', groups[1]['board'])
    second = preview('second.json', groups[2]['board'])
    a = selected(first, 'audit')['data']
    b = selected(second, 'audit')['data']
    assert a['boardCount'] == b['boardCount'] == 2 and a['shotCount'] == b['shotCount'] == 4
    assert a['status'] == 'registered' and not a['missingShotCount'], a
    assert b['status'] == 'incomplete' and b['missingShotCount'] == 2 and b['excludedBoardCount'] == 1, b
    assert b['coverage'][1]['board'] == groups[2]['board'] and b['coverage'][1]['missing'] == [1,2]
    assert read(second)['data']['boardByEpisode'] == picks
    assert 'coverage' not in selected(second, 'audit', '--summary')['data']
    assert selected(second, 'uses', 'key', '--count')['data']['count'] == 1
    assert selected(first, 'uses', 'room', '--role', 'setting', '--count')['data']['count'] == 4
    assert 'setting' in selected(second, 'uses', 'room', '--role', 'visible')['data']['hint']
    assert 'missing' in run(p, 'asset', 'audit', '--selection-file', second)
    corrupt = read(first)
    corrupt['data']['episodeIndex'][1]['board'] = groups[2]['board']
    dump(root/'altered.json', corrupt)
    for action in [('audit',), ('uses','room')]:
        assert 'episodeIndex' in run(p, 'asset', *action, '--selection-file', root/'altered.json', fail=True)
    corrupt = read(first)
    corrupt['data']['selection']['editHead'] = corrupt['data']['editHead'] = 'f'*64
    dump(root/'fork.json', corrupt)
    assert 'INPUT_CHANGED' in run(p, 'asset', 'audit', '--selection-file', root/'fork.json', fail=True)
    at = p.call('brief')['through']
    dump(path, dict(project=initial['project'], at=at, requestId='third', assignments=groups[2:]))
    good = p.asset('plan', '@'+str(path))
    bad = deepcopy(good)
    next(r for r in bad['edits'][1]['refs'] if r['kind']=='setting')['version'] = 999
    with p.lock('agent/artist'):
        for op in ('preview', 'submit'):
            p.request(op, error='INVALID_REFERENCE', **bad)
        assert p.call('brief')['through'] == at
        assert selected(second, 'audit')['data'] == b
        saved = p.save(good)
        assert p.call('submit', **good) == saved and p.call('brief')['through'] == at+1
    latest = preview('complete.json', groups[2]['board'])
    assert selected(latest, 'audit')['data']['status'] == 'registered'
    assert selected(second, 'audit')['data'] == b
    assert selected(second, 'audit')['currentThrough'] > read(second)['data']['at']
    assert p.asset('uses', 'room', '--role', 'setting', '--count')['data']['count'] == 6
    assert selected(latest, 'uses', 'room', '--role', 'setting', '--count')['data']['count'] == 4
    assert selected(second, 'uses', 'room', '--role', 'setting', '--count')['data']['count'] == 2
    with p.lock('agent/editor'):
        shot = p.list('catalog', parent=groups[2]['board'])[0]
        p.save(dict(mode='edit', requestId='stale', edits=[p.edit(shot['id'], dict(durationMs=2100))]))
    stale = selected(preview('stale.json', groups[2]['board']), 'audit')['data']
    assert stale['status'] == 'registered' and stale['coverage'][1]['review'] == [], stale
    assert stale['referenceOnlyShotCount']==1 and stale['totalReviewShotCount']==0
    timing, = stale['referenceOnlyShots']
    assert timing['durationOnly'] and timing['impacts']==['timing'] and timing['no']==1
    assert selected(latest, 'audit')['data']['status'] == 'registered'


def scene_warnings(root):
    """The source block is known, but its parent is not a confirmed scene choice."""
    p = Project(root/'scene-association')
    p.call('init', title='取衣')
    with p.lock('agent/director'):
        scene = dict(key='shop', location='洗衣店', time='冬日下午', setting='内景',
                     blocks=[dict(key='b', kind='action', text='母亲递出票据。')])
        script = dict(format='screenplay/1', title='取衣', episodes=[dict(key='ep', scenes=[scene])])
        ep = p.save(dict(mode='create', requestId='script', product=script))['keys']['ep']
        basis = p.call('checkout', target=ep)['basis']
        shot = dict(action='母亲递出票据。', duration=2, links=[dict(kind='source', target='b')])
        draft = dict(scene='洗衣店 · 冬日下午 · 内', shots=[shot])
        req = dict(mode='create', requestId='cut', basis=basis,
                   product=dict(format='storyboard/2', scenes=[draft]))
        exact = deepcopy(req)
        exact['product']['scenes'][0]['scene'] += '景'
        assert 'sceneWarnings' not in p.call('preview', **exact)['summary']
        before = p.call('brief')['through']
        for op in ('preview', 'submit'):
            path = root/(op+'-scene.json')
            text = run(p, op, json.dumps(req), '--json-out', path)
            assert '1 场未关联剧本场次' in text and 'unmatchedScene' in text and 'shop' in text, text
            record = read(path)
            summary = record['data']['summary']
            assert summary['sceneWarningCount'] == 1 and summary['reviewCount'] == 0
            assert summary['sceneWarnings'] == [dict(issue='unmatchedScene', sceneNumber=1,
                    scene=draft['scene'], candidateCount=1, sceneCandidates=['shop'])]
            assert p.call('brief')['through'] == before + (op == 'submit')
        board = record['data']['id']
        row, = record['data']['scenes']
        assert 'scriptScenes' not in row
        edit = p.edit(board, dict(scenes=[dict(row, scriptScenes=['shop'])]))
        saved = p.save(dict(mode='edit', requestId='resolve', edits=[edit]))
        assert 'sceneWarnings' not in saved['summary'] and 'sceneWarningCount' not in saved['summary']
        assert p.request('submit', **req) == record == p.call('receipt', requestId='cut')['record']
        actual, = p.call('shot-context', target=board)['items']
        assert actual['shots'][0]['scriptScenes'] == ['shop']
    assert p.call('check')['verified']


def verify(root):
    scene_warnings(root)
    p = Project(root/'project')
    with subprocess.Popen([STUDIO,p.path], env=dict(ENV, STUDIO_FORMAT='agent'), text=True,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as stream:
        groups, picks, script = populate(stream, episode_count=2, shot_count=2)
        stream.stdin.close()
        assert stream.wait(timeout=30) == 0
    receipts(p, root, groups[0]['board'])
    review(p, root)
    assets(p, root, groups, picks, script)
    p.call('check')


if __name__ == '__main__':
    with TemporaryDirectory() as folder:
        verify(Path(folder))
    print('Agent/JSON receipts, replay, atomic batch, pinned selection and historical review OK')
