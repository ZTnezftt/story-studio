"""Real CLI, no model and no production project. Also exercise the trial recorder."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile

from docdb_common import ENV, ROOT, STUDIO, Project, cmd, read
from review_trial import fingerprint


def verify(tmp):
    p = Project(tmp/'demo')
    ids = cmd(STUDIO, p.path, 'demo')['data']
    for op in ('change-summary', 'shot-context', 'batch-refs'):
        help_info = cmd(STUDIO, 'help', op, '--format', 'json')
        assert help_info['permission'] == 'read' and help_info['handler'] == 'native'
        p.request(op, error='INVALID_REQUEST', typo=True)
        if op == 'shot-context':
            assert 'targetMs' in help_info['parameters'] and 'charsPerSecond' not in json.dumps(help_info)
            p.request(op, error='INVALID_REQUEST', target=ids['board'], charsPerSecond=4)
    assert isinstance(p.call('describe', collection='shots')['fields'], dict)
    notes = dict(workspace='internal', collection='notes')
    fields = p.call('describe', **notes)['fields']
    assert {'id', 'commit', 'text'} <= fields.keys()
    p.request('find', error='UNKNOWN_FIELD', select=['key', 'title'], **notes)
    entries = p.call('find', select=['id', 'commit'], limit=20, **notes)['items']
    assert entries and all(set(row) == {'id', 'commit'} for row in entries)
    assert p.call('handoff')['recentBoardHint']['through'] == 3
    # Two consecutive rounds with a restoration boundary and a real rebind.
    with p.lock('agent/fixture'):
        def edit(target, field, value, rid):
            old = p.call('read', target=target)
            args = dict(mode='edit', requestId=rid, edits=[dict(target=target, base=old['object']['version'],
                                                               baseHash=old['hash'], set={field: value})])
            p.save(args)

        edit(ids['lastShot'], 'action', '试版', 'temporary')
        restore = dict(target=ids['lastShot'], at=4)
        preview = p.call('restore', **restore)
        p.call('restore', confirm=True, previewId=preview['previewId'], requestId='restore-shot', **restore)
        edit(ids['dialogue'], 'text', '再来一次🌙。', 'line')
        basis = p.call('checkout', target=ids['episode'])['basis']
        p.save(dict(mode='rebind', target=ids['board'], baseAt=7, basis=basis, confirm=True, requestId='new-input'))
        edit(ids['lastShot'], 'action', '注释含 <result> 和 | 换行\n安全展示', 'last-shot')

    before = fingerprint(p.path)
    summary = p.call('change-summary', workspace='both', limit=2)
    assert [g['commit'] for g in summary['items']] == [9, 8]
    assert summary['items'][1]['boards'][0]['shots'] == dict(refsOnly=['m7'])
    assert [g['op'] for g in p.call(**summary['next'])['items']] == ['submit', 'restore']
    params = dict(at=9, after=7, neighbors=0, selection='changed')
    out = tmp/'full.json'
    text = subprocess.check_output([STUDIO, p.path, 'shot-context', json.dumps(params),
                                    '--format', 'agent', '--json-out', out], text=True, env=ENV)
    full = read(out)['data']
    assert '旧镜|' in text and '镜头|' in text and 'v1@2' in text and 'v2@7' in text
    assert '原文|b9 v2 dialogue 角色丙 delivery=录音 再来一次🌙。' in text
    assert 'audio b9 v1@2' in text
    assert 'audio b9 v2@7' in text
    assert '<result>' not in text and text.count('</result>') == 1
    assert full == p.call('shot-context', **params)
    for old in ('估读', 'charsPerSecond', 'coverageIssues', 'reviewAudio', 'unmatchedDialogue', 'readMs'):
        assert old not in text and old not in json.dumps(full)
    item, = full['items']
    outline = p.call('shot-context', outline=True, **params)
    light, = outline['items']
    assert all(light[k] == item[k] for k in ('review','counts','basisAt'))
    assert 'script' not in light and 'related' not in light
    assert [s['key'] for s in light['shots']] == ['m7', 'm8']
    assert light['shots'][0]['audio'][0]['text'] == '对白九。'
    assert all('related' not in s and 'before' not in s and 'refs' not in s for s in light['shots'])
    p.request('shot-context', error='INVALID_REQUEST', outline=True, summaryOnly=True, **params)
    slim_text = subprocess.check_output([STUDIO, p.path, 'shot-context', json.dumps(dict(outline=True, **params)),
                                        '--format', 'agent'], text=True, env=ENV)
    assert '镜头|' in slim_text and '<result>' not in slim_text and '对白九' in slim_text
    sizes = [len(json.dumps(p.call('shot-context', target=ids['board'], outline=small), ensure_ascii=False, separators=(',', ':')).encode()) for small in (False, True)]
    print('shot-context full and outline data bytes', *sizes)
    assert sizes[1] < sizes[0]
    a, b = item['shots']
    assert b['key'] == 'm8' and b['before']['action'] == '画面8' and '<result>' in b['action']
    assert a['key'] == 'm7' and a['changedFields'] == [] and a['change'] == 'refsOnly'
    assert a['before']['audio'][0]['text'] == '对白九。' and a['audio'][0]['text'] == '对白九。'
    assert a['spokenChars'] == 3 and 'readMs' not in a and item['counts']['directShots'] == 1
    assert a['matches'][0]['status']=='confirmed' and 'ranges' not in a['matches'][0]
    assert not item['review'] and 'coverageIssues' not in item
    batch = p.call('batch-refs', targets=[a['id'], dict(target=ids['dialogue'], version=1), 'missing'])
    assert batch['missingCount'] == 1 and batch['items'][0]['sources'] == a['refs']
    assert batch['items'][1]['users'] == [] and batch['items'][2]['error'] == 'NOT_FOUND'
    short = cmd(STUDIO, p.path, 'shot-context', json.dumps(dict(target=ids['board'], shotKey='m7', neighbors=0)))
    assert [s['key'] for s in short['data']['items'][0]['shots']] == ['m7']
    options = dict(target=ids['board'], terms=['注释含','安全展示'], compareSpeech=True, outline=True)
    exact = p.call('shot-context', **options)
    assert exact['compareSpeech'] and exact['terms']==options['terms']
    board, = exact['items']
    assert [hit['term'] for hit in board['termHits']]==options['terms']
    assert board['speechDiff'] and '🌙' in json.dumps(board['speechDiff'],ensure_ascii=False)
    agent = subprocess.check_output([STUDIO, p.path, 'shot-context', json.dumps(options),'--format','agent'],env=ENV).decode()
    assert all(field in agent for field in ('compareSpeech','speechDiff','termHits','安全展示'))
    assert fingerprint(p.path) == before and not p.call('lock-status')['locked']
    check_trial(tmp, p, ids, before)


def check_trial(tmp, p, ids, before):
    directory = tmp/'trial'
    run = (sys.executable, '-B', ROOT/'tests/review_trial.py')
    cmd(*run, 'prepare', p.path, directory)
    review = directory/'review'
    cli, copy = review/'bin/studio', review/'projects'/p.path.name
    help_json = cmd(cli, 'help', 'shot-context', '--format', 'json')
    assert help_json['name'] == 'shot-context'
    assert cmd(cli, copy, 'lock', '-h', '--format', 'json')['name'] == 'lock'
    assert cmd(cli, copy, 'handoff')['commit'] == 9
    # Interactive, interleaved request/response. No use of communicate() to
    # flush requests in bulk. Each response must arrive before the next line.
    with subprocess.Popen([cli, copy], stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=ENV) as child:
        for req in [dict(op='shot-context', target=ids['lastShot']),
                    dict(op='batch-refs', targets=[ids['dialogue']])]:
            child.stdin.write(json.dumps(req).encode()+b'\n')
            child.stdin.flush()
            line = child.stdout.readline()
            assert json.loads(line)['ok']
        child.stdin.close()
        assert not child.wait(timeout=30)
    refused = subprocess.run([cli, copy, 'lock', '{"actor":"do-not-log-this"}'], env=ENV, capture_output=True)
    assert refused.returncode
    rejected = subprocess.run([cli, copy], input=b'{"op":"lock"}\n{"op":"brief"}\n', env=ENV, capture_output=True)
    assert rejected.returncode and [json.loads(s)['ok'] for s in rejected.stdout.splitlines()] == [False, True]
    metrics = cmd(*run, 'summary', directory, '--project', p.path)
    assert metrics['sourceUnchanged'] and metrics['copyUnchanged']
    assert metrics['streams'] == 2 and metrics['reads'] == 4 and metrics['helps'] == 2
    assert metrics['denied'] == 2 and metrics['failedProcesses'] == 2
    assert metrics['stdoutBytes'] > 1000 and metrics['starts'] == metrics['finished'] == 6
    trace = (directory/'events.jsonl').read_text()
    # The clients ran serially. Their timestamps must share a common
    # origin even on macOS with the system Python 3.9.
    times = [json.loads(line)['ns'] for line in trace.splitlines()]
    assert times == sorted(times), times
    assert metrics['firstToLastSeconds'] == round((times[-1]-times[0])/1e9, 3)
    for value in [ids['lastShot'], 'do-not-log-this', '对白', 'workspace/', str(p.path)]:
        assert value not in trace
    assert metrics['streamRequests'] == metrics['streamResponses'] == 4 and metrics['failedStreamRequests'] == 1
    assert fingerprint(p.path) == fingerprint(copy) == before
    edits = tmp/'revision'
    cmd(*run, 'prepare', p.path, edits, '--edit-copy')
    cli, copy = edits/'review/bin/studio', edits/'review/projects'/p.path.name
    key = subprocess.check_output([cli,copy,'lock','{"actor":"agent/private"}','--raw'],env=ENV,text=True).strip()
    assert key
    env = dict(ENV, STUDIO_SESSION=key, TRIAL_PHASE='revision')
    note = 'workspace/private-never-log.md'
    body = dict(op='submit',mode='edit',requestId='do-not-record',edits=[
        dict(target=note,base=0,set=dict(text='这是隐私数据'))])
    result = subprocess.run([cli,copy],input=(json.dumps(body)+'\n').encode(),capture_output=True,env=env,timeout=30)
    assert result.returncode == 0 and json.loads(result.stdout)['ok']
    probe = subprocess.run([cli,copy,'read','{"target":"ignored-unknown"}'],capture_output=True,
                           env=dict(env,TRIAL_PHASE='query',TRIAL_PROBE='1'),timeout=30)
    assert probe.returncode
    subprocess.run([cli,copy,'unlock'],check=True,capture_output=True,env=env,timeout=30)
    cmd(cli,copy,'asset','boards')
    stats = cmd(*run,'summary',edits,'--project',p.path)
    assert stats['editCopy'] and stats['sourceUnchanged'] and not stats['copyUnchanged']
    assert stats['commands']==5 and stats['operations']['asset boards']==1 and stats['phases']['revision']['commands']==2
    assert stats['probes']=={'read':1} and stats['failedProbeProcesses']==1
    safe = (edits/'events.jsonl').read_text()+json.dumps(stats,ensure_ascii=False)
    for secret in (key,note,'do-not-record','agent/private','这是隐私数据','ignored-unknown',str(p.path)):
        assert secret not in safe
    assert fingerprint(p.path)==before


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as temp:
        verify(Path(temp).resolve())
    print('OK: saved cuts, restored scope, exact cue comparison, CLI display, read-only trial and metrics')
