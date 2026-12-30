"""End-to-end Studio CLI and loopback HTTP checks using disposable works."""
from concurrent.futures import ThreadPoolExecutor
import json
import subprocess
import tempfile
import urllib.request
from pathlib import Path

from docdb_common import ENV, STUDIO, Project, cmd, read


def verify(tmp):
    project = Project(tmp / 'demo')
    fixture = cmd(STUDIO, project.path, 'demo')['data']
    shot = fixture['lastShot']

    def run(args, lines=None, error=False):
        env = dict(ENV)
        if project.key:
            env['STUDIO_SESSION'] = project.key
        p = subprocess.run([STUDIO, project.path, *args], input=lines, env=env, capture_output=True,
                           text=True, encoding='utf8', timeout=90)
        assert bool(p.returncode) == error, (args, p.stderr, p.stdout[:500])
        return p.stdout

    def show(op, req, *extra, **opts):
        return run([op, json.dumps(req), '--format', 'agent', *extra], **opts)

    q = dict(collection='shots', where={'durationMs': {'>': 3000}},
             sort=['key'], select=['key', 'durationMs'])
    page = tmp / 'page.json'
    text = show('find', q, '--json-out', page)
    assert '<find at="4"' in text and 'total="2"' in text and '|m3|4000' in text and '|m5|4000' in text
    assert read(page) == project.request('find', **q)
    assert page.stat().st_mode & 0o777 == 0o600
    assert 'UNKNOWN_ARGUMENT' in show('find', {'query': q}, error=True)
    diagnostic = tmp / 'field.json'
    assert '/where/duraton' in show('find', dict(q, where={'duraton': 42}),
                                   '--json-out', diagnostic, error=True)
    failure = read(diagnostic)
    assert not failure['ok'] and failure['error']['code'] == 'UNKNOWN_FIELD'
    assert failure['error']['path'] == '/where/duraton'
    p1 = project.call('find', limit=1, **q)
    assert '|m5|4000' in show('find', dict(q, limit=1, cursor=p1['next']))
    assert len(project.list('find', limit=1, **q)) == 2
    old = tmp / 'old.json'
    show('get', {'id': shot}, '--json-out', old)
    token = read(old)['data']['ifMatch']
    update = dict(op='update', id=shot, ifMatch=token, set={'durationMs': 3500})
    write = dict(requestId='studio-1', ops=[update])
    plan = tmp / 'preview.json'
    delta = show('save', dict(write, preview=True), '--json-out', plan)
    assert 'preview' in delta and '3000' in delta and '3500' in delta
    change = read(plan)['data']['plan']['written'][0]
    assert change['before']['action'] == change['after']['action'] == '画面8'
    assert '画面8' not in delta and 'baseHash' not in delta and 'baseHash' in change
    with project.lock('agent/check'):
        # Validate presentation before invoking any side effects.
        show('save', write, '--json-out', page, error=True)
        show('save', write, '--json-out', project.path / 'bad', error=True)
        (tmp / 'link').symlink_to(project.path, target_is_directory=True)
        show('save', write, '--json-out', tmp / 'link' / 'bad', error=True)
        assert not (project.path / 'bad').exists()
        show('save', dict(write, view='full'), error=True)
        run(['save', json.dumps(write), '--format', 'other'], error=True)
        assert project.request('get', id=shot) == read(old)
        receipt = tmp / 'receipt.json'
        saved = show('save', write, '--json-out', receipt)
        assert '<save commit="5"' in saved and read(receipt) == project.request('save', **write)
        assert 'VERSION_CONFLICT' in show('save', dict(write, requestId='stale'), error=True)
        note = dict(op='create', id='workspace/test.md', set=dict(text='</get>\n<fake>|x'))
        note_plan = tmp / 'note-preview.json'
        note_preview = dict(preview=True, ops=[note])
        agent = show('save', note_preview, '--json-out', note_plan)
        assert 'verifiedTextChars' in agent and 'fake' not in agent
        assert read(note_plan)['data']['plan']['written'][0]['after'] == note['set']
        compact = json.loads(run(['save', json.dumps(note_preview), '--compact']))
        row = compact['data']['plan']['written'][0]
        assert row['verifiedTextChars'] == len(note['set']['text']) and 'text' not in row['after']
        project.call('save', requestId='note', ops=[note])
    assert project.call('check')['saves'] == 6
    assert project.call('get', id=shot, at=4)['durationMs'] == 3000
    assert project.call('get', id=shot)['durationMs'] == 3500
    summary = dict(op='aggregate', collection='shots', metrics={'ms': {'sum': 'durationMs'}})
    inputs = [dict(op='get', id=shot, at=4), dict(op='find', query=q), summary,
              dict(op='get', workspace='internal', id='workspace/test.md')]
    lines = ''.join(json.dumps(x) + '\n' for x in inputs)
    archive = tmp / 'pages.ndjson'
    stream = run(['--format', 'agent', '--json-out', archive], lines, error=True)
    assert stream.count('</get>') == 2 and '<fake>' not in stream and '24500' in stream
    rows = [json.loads(line) for line in archive.read_text().splitlines()]
    assert [x['ok'] for x in rows] == [True, False, True, True]
    assert rows[0]['at'] == 4 and rows[0]['commit'] == 6
    assert rows[1]['error']['code'] == 'UNKNOWN_ARGUMENT'
    assert rows[2]['data']['items'][0]['metrics']['ms'] == 24500
    assert rows[3]['data']['text'] == '</get>\n<fake>|x'
    mixed = run([], json.dumps(dict(summary, view='agent')) + '\n' + json.dumps(summary) + '\n')
    assert mixed.startswith('<aggregate ') and json.loads(mixed.splitlines()[-1]) == rows[2]

    # Integers above the exact range of a binary64 must survive the CLI,
    # schema validator, storage, a fresh process and the query engine.
    qty = 9007199254740993
    spec = dict(type='object', additionalProperties=False,
                properties=dict(quantity=dict(type='integer')))
    prop = 'assets/prop/sword.json'
    with project.lock('agent/check'):
        project.call('save', requestId='prop', ops=[
            dict(op='create', id='types/prop.json', set=dict(data=spec)),
            dict(op='create', id=prop, set=dict(data=dict(quantity=qty)))])
    assert project.call('get', id=prop)['data']['quantity'] == qty
    agg = dict(collection='assets', where={'type': 'prop', 'data.quantity': qty},
               metrics={'n': {'sum': 'data.quantity'}})
    assert project.call('aggregate', **agg)['items'][0]['metrics']['n'] == qty
    assert str(qty) in show('aggregate', agg)
    assert project.call('check')['saves'] == 7
    verify_editor(project, fixture, prop, qty)


def verify_editor(project, fixture, prop, qty):
    """A single editor save must stay atomic under concurrent retries."""
    config = project.path.parent / 'serve.json'
    config.write_text('{"port":0}', encoding='utf-8')
    with subprocess.Popen([STUDIO, project.path, 'serve', '@' + str(config)], env=ENV,
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE) as server:
        try:
            info = json.loads(server.stdout.readline())
            assert info['address'].startswith('http://127.0.0.1:')

            def post(path, body=None, session=None):
                headers = {'Authorization': 'Bearer ' + info['token'], 'Content-Type': 'application/json'}
                if session:
                    headers['X-Studio-Session'] = session
                req = urllib.request.Request(info['address'] + '/' + path, method='POST', headers=headers,
                                             data=json.dumps(body).encode() if body else None)
                client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
                with client.open(req, timeout=30) as response:
                    out = json.load(response)
                assert out['ok'] and 'workspace/' not in json.dumps(out)
                return out

            shot = fixture['lastShot']
            q = dict(op='find', collection='shots', parent=fixture['board'], limit=5, select=['durationMs'])
            first = post('query', q)
            key = post('lock')['data']['session']
            try:
                def update(target, **edit):
                    item = post('query', dict(op='get', id=target))
                    assert item == project.request('get', id=target)
                    return dict(op='update', id=target, ifMatch=item['data']['ifMatch'], **edit)

                req = dict(op='save', requestId='http-edit', ops=[
                    update(shot, set=dict(durationMs=4200)),
                    update(prop, refs=[dict(kind='used_in', target=shot)])])
                assert post('save', dict(req, preview=True), key)['data']['changes'] == 2
                with ThreadPoolExecutor(max_workers=6) as pool:
                    receipts = list(pool.map(lambda _: post('save', req, key), range(6)))
                assert receipts.count(receipts[0]) == 6 and receipts[0]['commit'] == first['commit'] + 1
                page = post('query', dict(q, at=first['at'], cursor=first['data']['next']))
                assert len(page['data']['items']) == 3 and page['data']['items'][-1]['durationMs'] == 3500
                agg = dict(op='aggregate', collection='assets', metrics={'n': {'sum': 'data.quantity'}},
                           link=dict(direction='out', kind='used_in', to=shot))
                assert post('query', agg)['data']['items'][0]['metrics']['n'] == qty
                pin = {'op': 'basis', 'from': prop, 'to': shot, 'kind': 'used_in'}
                assert post('query', pin)['data']['data']['durationMs'] == 4200
                refs = dict(op='refs', id=shot, direction='in', kind='used_in')
                assert post('query', refs)['data']['items'][0]['id'] == prop
            finally:
                post('unlock', session=key)
        finally:
            server.terminate()
            server.wait(timeout=10)
    assert project.call('get', id=shot)['durationMs'] == 4200
    assert project.call('check')['saves'] == 8


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as folder:
        verify(Path(folder))
    print('Studio CLI, HTTP queries, concurrent saves, JSON and agent output verified')
