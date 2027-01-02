"""Local media, version pins and readiness, using only disposable CLI projects."""
import base64
import io
import json
from pathlib import Path
import struct
import subprocess
from tempfile import TemporaryDirectory
import wave
import zipfile
import zlib

from docdb_common import ENV, ROOT, STUDIO, Project, cmd, dump, sha
from formal_recovery import FAULT


def png(value):
    def chunk(tag, content):
        return (struct.pack('>I', len(content)) + tag + content +
                struct.pack('>I', zlib.crc32(tag + content)))
    return (b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', 1, 1, 8, 2, 0, 0, 0)) +
            chunk(b'IDAT', zlib.compress(bytes([0, value, value, value]))) + chunk(b'IEND', b''))


def silence(samples):
    raw = io.BytesIO()
    with wave.open(raw, 'wb') as f:
        f.setparams((1, 2, 16000, 0, 'NONE', ''))
        f.writeframes(b'\0\0' * samples)
    return raw.getvalue()


def commit(p, op, key, **args):
    before = p.call('brief')['through']
    preview = p.call(op, **args)
    assert preview['preview'] and p.call('brief')['through'] == before
    req = dict(args, confirm=True, previewId=preview['previewId'], requestId=key)
    result = p.request(op, **req)
    assert result['commit'] == before + int(preview['changes'] > 0)
    data = result['data']
    assert {k: v for k, v in data.items() if k != 'summary'} == preview['plan']
    assert data['summary'] == dict(preview['summary'], requestId=key)
    if preview['changes']:
        assert p.call('receipt', requestId=key)['record'] == result
        assert p.request(op, **req) == result
    return data


def plan(p, label, **args):
    head = p.call('brief')
    path = p.path.parent / 'batch.json'
    dump(path, dict(project=head['project'], at=head['through'], requestId=label, **args))
    p.save(p.asset('plan', path))


def cut(p):
    scene = dict(key='s', location='客厅', time='日', setting='内', cast=['青', '周'],
                 blocks=[dict(key='b', kind='action', text='青提起袋子，听见周的声音。')])
    script = p.call('submit', mode='create', requestId='script', product=dict(
        format='screenplay/1', title='回家', episodes=[dict(key='e', title='来电', scenes=[scene])]))
    episode = script['keys']['e']
    basis = p.call('checkout', target=episode)['basis']
    shots = [dict(key='m1', action='青站在门口。', duration=1),
             dict(key='m2', action='屏幕上有青的照片。', duration=2),
             dict(key='m3', action='只有袋子，青提过周。', duration=3,
                  audio=[dict(speaker='周', text='稍等。')]),
             dict(key='m4', action='地上有个袋子。', duration=2),
             dict(key='m5', action='周进门。', duration=2)]
    product = dict(format='storyboard/2', scenes=[
        dict(key='first', scene='客厅', shots=shots[:4]), dict(key='next', scene='门外', shots=shots[4:])])
    board = p.call('submit', mode='create', requestId='storyboard', basis=basis, product=product)
    cards = [dict(key='qing', name='青', kind='character', visual='短发', origin='original'),
             dict(key='zhou', name='周', kind='character', voice='低声', origin='original'),
             dict(key='coat', name='外套', kind='character', base='qing', visual='风衣',
                  reason='保持外套一致', origin='original'),
             dict(key='rain', name='雨中', kind='character', base='coat', visual='淋湿',
                  reason='保持淋湿状态', origin='original'),
             dict(key='bag', name='袋子', kind='prop', visual='白色', origin='original'),
             dict(key='room', name='客厅', kind='location', visual='白墙', origin='original')]
    plan(p, 'cast', board=board['id'], elements=cards, shots=dict(
        m1=dict(setting=['room'], visible=['rain', 'coat', 'bag'], screen=['qing'], voice=['zhou']),
        m2=dict(setting=[], screen=['rain', 'bag', 'room']),
        m3=dict(setting=[], visible=['bag'], voice=['zhou']),
        m4=dict(setting=[]),
        m5=dict(setting=[], visible=['zhou'])))
    return episode, board['id'], board['keys'], basis, product


def exercise(root):
    p = Project(root/'project')
    p.call('init', title='媒体检查')
    with p.lock('agent/test'):
        episode, board, ids, basis, product = cut(p)

    def check(**opts):
        return p.call('media-check', **dict({'target': board}, **opts))

    def page(owner='qing', purpose='body', **opts):
        return p.call('media-list', owner=owner, purpose=purpose, **opts)

    def select(label, candidate, expected, purpose='body', owner='qing', version=1):
        return commit(p, 'media-select', label, owner=owner, purpose=purpose, ownerVersion=version,
                      expectedVersion=expected, candidate=candidate)

    def read_back(project, media, content):
        cid = media['candidate']
        data = project.call('media-read', candidate=cid)
        assert base64.b64decode(data['content'], validate=True) == content
        assert data['original'] == media['original'] and data['original']['digest'] == sha(content)
        raw = subprocess.check_output([STUDIO, project.path, 'media-read', json.dumps(dict(candidate=cid)),
                                       '--raw'], env=dict(ENV, STUDIO_FORMAT='agent'))
        assert raw == content

    first = dict(sceneKey='first')
    assert check(target=episode)['ownerCount'] == 2
    missing, = check(**first)['missing']
    assert missing['owner'] == 'qing' and missing['reason'] == 'notUploaded'
    assert [row['key'] for row in missing['shots']] == ['m1', 'm2']
    assert check(target=ids['m3'])['ready'] and check(shotKey='m4')['ownerCount'] == 0
    assert check(sceneKey='next')['missing'][0]['owner'] == 'zhou'
    p.request('media-check', target=board, sceneKey='wrong', error='NOT_FOUND')
    p.request('media-check', target=board, sceneKey='first', shotKey='m1', error='INVALID_REQUEST')
    p.request('media-check', target=board, shotKey='missing', error='NOT_FOUND')
    art = root/'人物.任意后缀'
    a, b = png(20), png(80)
    art.write_bytes(a)
    body = dict(owner='qing', ownerVersion=1, purpose='body')
    upload = dict(body, file=str(art), note='正面')
    through = p.call('brief')['through']
    pre = p.call('media-upload', **upload)
    confirmed = dict(upload, confirm=True, previewId=pre['previewId'], requestId='a')
    assert not (p.path/pre['plan']['original']['path']).exists()
    p.request('media-upload', **confirmed, error='SESSION_REQUIRED')
    for owner in ('rain', 'coat', 'bag', 'room', '../qing'):
        p.request('media-upload', **dict(upload, owner=owner), error='INVALID_REQUEST')
    p.request('media-upload', **dict(upload, owner='absent'), error='NOT_FOUND')
    p.request('media-upload', **dict(upload, purpose='voice'), error='INVALID_FORMAT')
    p.request('media-upload', **dict(upload, purpose='outfit'), error='INVALID_REQUEST')
    p.request('media-upload', **dict(upload, ownerVersion=2), error='VERSION_CONFLICT')
    p.request('media-upload', **dict(upload, file=str(root)), error='INVALID_REQUEST')
    assert page()['candidateCount'] == 0
    with p.lock('agent/test'):
        art.write_bytes(b)
        p.request('media-upload', **confirmed, error='PREVIEW_CHANGED')
        p.request('media-upload', **dict(confirmed, previewId=''), error='PREVIEW_REQUIRED')
        assert not list(p.path.glob('media/**/*')) and p.call('brief')['through'] == through
        art.write_bytes(a)
        reply = p.request('media-upload', **confirmed)
        uploaded = reply['data']
        one = uploaded['candidate']
        assert not uploaded['reused'] and not uploaded['reusedOriginal']
        assert uploaded['fileName'] == art.name and uploaded['note'] == '正面'
        assert uploaded['original']['format'] == 'png' and uploaded['original']['width'] == 1
        assert uploaded['original']['size'] == len(a) and uploaded['original']['digest'] == sha(a)
        assert page()['selection']['version'] == 0 and check(**first)['missing'][0]['reason'] == 'notSelected'
        art.unlink()
        assert p.request('media-upload', **confirmed) == reply
        p.request('media-upload', **dict(confirmed, note='changed'), error='REQUEST_REUSED')
        read_back(p, uploaded, a)
        output = root/'preview.png'
        p.call('media-read', candidate=one, output=str(output))
        assert output.read_bytes() == a
        for path in (output, p.path/'outside.png'):
            p.request('media-read', candidate=one, output=str(path), error='OUTPUT_ERROR')
        assert output.read_bytes() == a and not (p.path/'outside.png').exists()
        p.request('media-read', candidate=uploaded['original']['path'], error='NOT_FOUND')
        p.request('media-read', candidate=one, at=through, error='NOT_FOUND')
        for args in (dict(body, expectedVersion=0), dict(body, candidate=one), dict(body, candidate='', expectedVersion=0),
                     dict(body, candidate=None, expectedVersion=None), dict(body, candidate=0, expectedVersion=0)):
            p.request('media-select', **args, error='INVALID_REQUEST')
        for owner, purpose in [('zhou', 'body'), ('qing', 'voice')]:
            p.request('media-select', owner=owner, purpose=purpose, ownerVersion=1, candidate=one,
                      expectedVersion=0, error='INVALID_REFERENCE')
        assert page()['selection']['candidate'] is None
        picked = select('select-a', one, 0)['selection']
        assert picked['version'] == 1 and picked['candidate'] == one and not picked['basisChanged']
        old_at = picked['commit']
        assert check(**first)['ready'] and not check(target=episode)['ready']
        assert not select('repeat', one, 1)['changed']
        assert page()['selection'] == picked
        p.request('media-select', **body, candidate=None, expectedVersion=0, error='VERSION_CONFLICT')
        art.write_bytes(a)
        again = commit(p, 'media-upload', 'repeat-bytes', **dict(upload, note='第二次'))
        assert again['candidate'] == one and again['reused'] and again['note'] == '正面'
        shared = commit(p, 'media-upload', 'share', **dict(upload, owner='zhou'))
        assert shared['reusedOriginal'] and not shared['reused'] and shared['original'] == uploaded['original']
        assert shared['candidate'] != one and page('zhou')['selection']['version'] == 0
        art.write_bytes(b)
        second = commit(p, 'media-upload', 'b', **upload)
        two = second['candidate']
        assert one != two and not second['reusedOriginal'] and second['fileName'] == uploaded['fileName']
        assert page()['candidateCount'] == 2 and page()['selection'] == picked
        first_page = page(limit=1)
        assert first_page['items'][0]['candidate'] == one
        assert page(at=first_page['at'], offset=first_page['nextOffset'])['items'][0]['candidate'] == two
        assert page(offset=2**60)['items'] == []
        p.request('media-list', owner='qing', purpose='body', version=99, error='NOT_FOUND')
        p.request('media-list', owner='qing', purpose='body', unknown=True, error='INVALID_REQUEST')
        assert page(version=1)['candidateCount'] == 1 and page(version=1)['at'] == old_at
        p.request('media-list', owner='qing', purpose='body', at=old_at, version=1, error='INVALID_REQUEST')
        assert not p.call('changes', after=through)['items']
        assert not p.call('history', target=board, scope='tree', after=through)['items']
        assert p.asset('read', 'qing')['version'] == 1
        assert not p.call('status')['files']
        p.request('get', id=one, error='NOT_FOUND')
        assert 'ifMatch' not in p.call('get', id=one, workspace='internal')
        p.request('catalog', target=one, error='NOT_FOUND')
        p.request('restore', target=picked['id'], version=1, error='UNSUPPORTED_RESTORE')
        p.request('preview', mode='edit', edits=[p.edit(picked['id'], dict(candidate=two))], error='INVALID_REQUEST')
        p.request('preview', mode='edit', edits=[
            dict(target='comments/公开.md', base=0, set=dict(text='备注'),
                 refs=[dict(target=picked['id'], version=1, kind='body')])], error='INVALID_REFERENCE')
        # A production consumer can pin the selection via the normal internal
        # reference mechanism. Neither a shot card nor a different slot counts.
        use = 'workspace/render.md'
        p.save(dict(mode='edit', requestId='pin-body', edits=[
            dict(target=use, base=0, set=dict(text='核准素材'), refs=[
                dict(target=picked['id'], version=1, kind='body')])]))
        art.unlink()
        wav, mp3 = silence(540000), (b'\xff\xfb\x90\xc0' + bytes(413))*3
        voice = dict(upload, purpose='voice')
        art.write_bytes(wav)
        clip = commit(p, 'media-upload', 'voice-1', **voice)
        assert clip['original']['durationMs'] == 33750 and clip['original']['format'] == 'wav'
        assert not select('voice-a', clip['candidate'], 0, 'voice')['affected']
        art.write_bytes(mp3)
        other = commit(p, 'media-upload', 'voice-2', **voice)
        assert other['original']['durationMs'] == 78 and other['original']['format'] == 'mp3'
        art.unlink()
        read_back(p, clip, wav)
        read_back(p, other, mp3)
        assert not select('voice-b', other['candidate'], 1, 'voice')['affected']
        select('voice-none', None, 2, 'voice')
        assert page(purpose='voice')['candidateCount'] == 2 and page()['selection'] == picked
        preview = p.call('media-select', **body, candidate=two, expectedVersion=1)
        p.request('media-select', **body, candidate=None, expectedVersion=1, confirm=True,
                  requestId='clear-with-switch-preview', previewId=preview['previewId'], error='PREVIEW_CHANGED')
        assert page()['selection'] == picked
        switched = select('select-b', two, 1)
        assert [entry['id'] for entry in switched['affected']] == [use]
        assert switched['affected'][0]['usesVersion'] == 1
        assert page(version=1)['selection'] == picked and page(at=old_at)['selection'] == picked
        assert check(at=old_at, **first)['available'][0]['selection'] == picked
        assert not select('back', one, 2)['affected']
        cleared = select('clear', None, 3)['selection']
        assert cleared['candidate'] is None and cleared['version'] == 4
        assert check(**first)['missing'][0]['reason'] == 'notSelected'
        assert not select('again-none', None, 4)['changed']
        select('pick-again', one, 4)

        # Changing a card or a variant leaves the saved body and the shot's
        # original base chain intact. A renewed confirmation pins the new card.
        current = p.asset('read', 'qing')
        rain = p.asset('read', 'rain')
        plan(p, 'revise', elements=[
            dict(current['data'], baseHash=current['hash'], visual='短发微卷'),
            dict(rain['data'], baseHash=rain['hash'], base='zhou', reason='改为另一人物的造型')])
        listing = page()
        assert listing['ownerVersion'] == 2 and listing['selection']['basisChanged']
        assert listing['items'][0]['basisChanged'] and check(**first)['ready']
        assert check(shotKey='m2')['available'][0]['owner'] == 'qing'
        p.request('media-select', **body, candidate=one, expectedVersion=5, error='VERSION_CONFLICT')
        confirmed_again = select('confirm-new-base', one, 5, version=2)
        assert confirmed_again['selection']['version'] == 6 and not confirmed_again['selection']['basisChanged']
        assert confirmed_again['affected'] == []
        # Voice-only becomes visible on screen, with no change to any other shot.
        mapping = p.asset('shot', 1, 3)['data']
        plan(p, 'screen', board=board, shots={'m3': dict(setting=[], screen=['zhou'], voice=['zhou'],
                                                          baseHash=mapping['hash'])})
        blocked, = check(**first)['missing']
        assert blocked['owner'] == 'zhou' and [row['key'] for row in blocked['shots']] == ['m3']
        assert check(shotKey='m1')['ready']
        select('zhou-pick', shared['candidate'], 0, owner='zhou')
        assert check(target=episode)['ready']
        counts = dict(candidates=5, selectedCandidates=2, originals=4, selectedOriginals=1, unselectedOriginals=3)
        assert p.call('check')['media'] == counts
        plan_input = dict(upload, ownerVersion=2)
        failure_cases(p, root, check, page, plan_input, uploaded, second, a, b)
        another = p.call('submit', mode='create', basis=basis, product=product, requestId='another')
        p.request('media-check', target=episode, error='AMBIGUOUS')
        assert len(check(target=another['id'])['unregisteredShots']) == 5 and check()['ready']
        counts.update(selectedOriginals=2, unselectedOriginals=2)
        assert p.call('check')['media'] == counts
        delivery = root/'delivery.zip'
        p.call('export', output=str(delivery), boardByEpisode={episode: board})
        with zipfile.ZipFile(delivery) as z:
            for path in z.namelist():
                assert 'media/' not in path and not any(
                    token in z.read(path) for token in (one.encode(), picked['id'].encode(), a, b, wav, mp3))
        p.snapshot('角色媒体归档', expected_stale=p.call('status')['changedReferences'])
        target = root/'backup'
        proof = p.call('backup', destination=str(target))
        assert proof['verified'] and proof['media'] == counts
    copy = Project(target)
    proof = copy.call('check')
    assert proof['verified'] and proof['media'] == counts and copy.call('media-check', target=board)['ready']
    assert copy.call('media-list', owner='qing', purpose='body', version=1)['selection'] == picked
    for media, payload in [(uploaded, a), (second, b), (clip, wav), (other, mp3)]:
        read_back(copy, media, payload)


def failure_cases(p, root, check, page, upload, uploaded, second, a, b):
    original = p.path/uploaded['original']['path']
    source = Path(upload['file'])
    one, two = uploaded['candidate'], second['candidate']
    assert original.read_bytes() == a
    before = p.call('brief')['through']
    original.rename(root/'missing.png')  # Simulate loss outside the application.
    assert not check()['ready'] and {m['reason'] for m in check()['missing']} == {'missingFile'}
    assert page()['selection']['candidate'] == one
    p.request('media-read', candidate=one, error='MEDIA_MISSING')
    choose = dict(owner='qing', purpose='body', ownerVersion=2, expectedVersion=6)
    p.request('media-select', candidate=one, **choose, error='MEDIA_MISSING')
    p.request('backup', destination=str(root/'bad-backup'), error='BACKUP_INCOMPLETE')
    assert not (root/'bad-backup').exists()
    source.write_bytes(a)
    preview = p.call('media-upload', **upload)
    assert preview['plan']['repaired'] and not original.exists()
    original.write_bytes(b)  # A different valid image still fails integrity.
    p.request('media-upload', **upload, previewId=preview['previewId'], confirm=True,
              requestId='stale-repair', error='PREVIEW_CHANGED')
    assert page()['selection']['state'] == 'invalidContent'
    p.request('media-read', candidate=one, error='MEDIA_INVALID')
    p.request('media-select', candidate=one, **choose, error='MEDIA_INVALID')
    p.request('sync', paths=[uploaded['original']['path']], error='FILE_CONFLICT')
    p.request('check', error='FILE_CONFLICT')
    assert {m['reason'] for m in check()['missing']} == {'invalidContent'}
    assert p.call('brief')['through'] == before
    commit(p, 'media-select', 'choose-healthy', candidate=two, **choose)
    assert check(shotKey='m1')['ready'] and not check(shotKey='m5')['ready']
    repaired = commit(p, 'media-upload', 'restore', **upload)
    assert repaired['repaired'] and repaired['reused'] and repaired['original'] == uploaded['original']
    assert check()['ready'] and original.read_bytes() == a
    assert page()['selection']['candidate'] == two and page()['candidateCount'] == 2
    assert p.call('media-list', owner='zhou', purpose='body')['selection']['version'] == 1
    original.unlink()
    assert commit(p, 'media-upload', 'restore-missing', **upload)['repaired']
    assert original.read_bytes() == a and p.call('check')['verified']
    before = p.call('brief')['through']
    for buf, purpose in [(b'', 'body'), (b'not an image', 'body'), (b[:40], 'body'), (a, 'voice'),
                         (silence(80), 'body'), (silence(80)[:-2], 'voice'), (b'ID3' + bytes(14), 'voice')]:
        source.write_bytes(buf)
        p.request('media-upload', error='INVALID_FORMAT', **dict(upload, purpose=purpose))
    with source.open('wb') as f:
        f.truncate((64 << 20) + 1)
    p.request('media-upload', error='INVALID_FORMAT', **upload)
    assert p.call('brief')['through'] == before and not p.call('status')['files']


def local_cli(root):
    group = cmd(STUDIO, 'help', 'media', '--format', 'json')['commands']
    assert {c['name']: c['permission'] for c in group} == {
        'media-list': 'read', 'media-read': 'read', 'media-check': 'read',
        'media-upload': 'write', 'media-select': 'write'}
    p = Project(root/'short-lock')
    p.call('init', title='单笔写入')
    with p.lock('agent/setup'):
        plan(p, 'seed', elements=[dict(key='qing', kind='character', name='青', voice='低声', origin='original')])
    path = root/'sample.webp'
    data = base64.b64decode('UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==')
    path.write_bytes(data)
    slot = dict(owner='qing', purpose='body')
    lock = ['--with-lock', 'agent/short']
    request = dict(slot, ownerVersion=1, file=str(path))
    for op in ('media-upload', 'media-select'):
        assert cmd(STUDIO, 'help', op, '--format', 'json')['withLock']
        args = [STUDIO, p.path, op]
        rejected = subprocess.run([*args, json.dumps(request), *lock], env=ENV, capture_output=True, timeout=30)
        assert rejected.returncode and json.loads(rejected.stdout)['error']['code'] == 'INVALID_REQUEST'
        preview = p.call(op, **request)
        req = dict(request, confirm=True, requestId=op, previewId=preview['previewId'])
        result = cmd(*args, json.dumps(req), *lock)
        assert result['ok'] and not p.call('lock-status')['locked']
        if op == 'media-upload':
            path.unlink()
            cid = result['data']['candidate']
            assert result['data']['original']['format'] == 'webp'
            request = dict(slot, ownerVersion=1, candidate=cid, expectedVersion=0)
        else:
            assert result['data']['selection']['candidate'] == cid
            stale = json.dumps(dict(req, requestId='stale'))
            conflict = subprocess.run([*args, stale, *lock], env=ENV, capture_output=True, timeout=30)
            assert conflict.returncode and json.loads(conflict.stdout)['error']['code'] == 'VERSION_CONFLICT'
        assert cmd(*args, json.dumps(req), *lock) == result
        assert not p.call('lock-status')['locked']
    req = dict(op='media-read', candidate=cid)
    lines = [dict(op='media-list', **slot), req, dict(req, output=str(path))]
    out = subprocess.run([STUDIO, p.path], input=''.join(json.dumps(r)+'\n' for r in lines),
                         env=ENV, text=True, capture_output=True, timeout=30)
    listing, read, denied = map(json.loads, out.stdout.splitlines())
    assert listing['data']['selection']['version'] == 1 and base64.b64decode(read['data']['content']) == data
    assert out.returncode and denied['error']['code'] == 'INVALID_REQUEST' and not path.exists()
    args = [STUDIO, p.path, 'media-read']
    agent = subprocess.check_output([*args, json.dumps(req), '--format', 'agent'], env=ENV, timeout=30)
    assert base64.b64encode(data) not in agent and b'--raw' in agent
    for invalid in [dict(req, candidate='missing'), dict(req, output=str(path))]:
        denied = subprocess.run([*args, json.dumps(invalid), '--raw'], capture_output=True, env=ENV, timeout=30)
        assert denied.returncode and not denied.stdout and not json.loads(denied.stderr)['ok']
    alias = root/'project-link'
    alias.symlink_to(p.path, target_is_directory=True)
    p.request('media-read', candidate=cid, output=str(alias/'leaked.webp'), error='OUTPUT_ERROR')
    assert not (p.path/'leaked.webp').exists() and not path.exists()


def interrupted_uploads(root):
    # Enable DocDB's existing fault hook only in a private CLI build. Use
    # the ordinary CLI for setup, observations, recovery and all retries.
    source = ROOT/'internal/studio/media_write.go'
    marker = 'func (s *session) mediaWrite(op string, r M, dry bool) M {'
    body = source.read_text()
    assert body.count(marker) == 1
    instrumented = root/'media_write.go'
    instrumented.write_text(body.replace(marker, marker + '\n\ts.db.TestInterrupt(os.Getenv("TEST_STAGE"))'))
    hook = root/'media_fault.go'
    hook.write_text(FAULT)
    overlay = root/'overlay.json'
    dump(overlay, {'Replace': {str(source): str(instrumented),
                               str(ROOT/'third_party/docdb/media_fault.go'): str(hook)}})
    test_cli = root/'bin/studio'
    subprocess.run(['go', 'build', '-trimpath', '-overlay', overlay, '-o', test_cli, './cmd/studio'],
                   cwd=ROOT, env=dict(ENV, PWD=str(ROOT)), timeout=240, check=True)
    p = Project(root/'interrupt')
    p.call('init', title='中断恢复')
    slot = dict(owner='qing', purpose='body')
    source_file = root/'interrupt.png'
    with p.lock('agent/recovery'):
        plan(p, 'card', elements=[dict(key='qing', kind='character', name='青', visual='短发', origin='original')])
        for i, stage in enumerate(['before-intent', 'after-intent', 'after-file-3', 'after-file-5',
                                   'after-install-sync', 'after-save']):
            source_file.write_bytes(png(i))
            upload = dict(slot, ownerVersion=1, file=str(source_file))
            preview = p.call('media-upload', **upload)
            args = dict(upload, confirm=True, requestId=stage, previewId=preview['previewId'])
            out = subprocess.run([test_cli, p.path, 'media-upload', json.dumps(args)], capture_output=True,
                                 env=dict(ENV, STUDIO_SESSION=p.key, TEST_STAGE=stage), timeout=60)
            reply = json.loads(out.stdout)
            if stage == 'before-intent':
                assert out.returncode and reply['error']['code'] == 'STORAGE_ERROR'
                assert p.call('media-list', **slot)['candidateCount'] == i
                assert not (p.path/preview['plan']['original']['path']).exists()
            elif stage == 'after-save':
                assert not out.returncode and reply['ok'] and reply['warning']
            else:
                assert out.returncode and reply['error']['code'] == 'RECOVERY_REQUIRED'
                p.request('media-list', error='RECOVERY_REQUIRED', **slot)
                p.request('media-read', candidate=preview['plan']['candidate'], error='RECOVERY_REQUIRED')
                assert p.call('recover', preview=True)['state'] == 'ready'
                assert p.call('recover', confirm=True)['replayed']
            if stage != 'before-intent':
                source_file.unlink()
            saved = p.request('media-upload', **args)
            assert p.call('receipt', requestId=stage)['record'] == saved == p.request('media-upload', **args)
            listing = p.call('media-list', **slot)
            assert listing['candidateCount'] == i+1 and listing['selection']['version'] == 0
            assert listing['items'][-1]['candidate'] == preview['plan']['candidate']
            assert (p.path/saved['data']['original']['path']).read_bytes() == png(i)
            assert p.call('check')['saves'] == i+2


if __name__ == '__main__':
    with TemporaryDirectory() as tmp:
        local_cli(Path(tmp))
        exercise(Path(tmp))
        interrupted_uploads(Path(tmp))
    print('Media candidates, selection history, scope, repair, backup and six upload fault stages verified')
