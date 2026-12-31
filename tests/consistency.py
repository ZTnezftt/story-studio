"""The same work through different Studio entry points must yield the same result."""
from copy import deepcopy
import csv
import io
import json
import subprocess
import sys
import unittest
import zipfile
from pathlib import Path
from tempfile import TemporaryDirectory

from docdb_common import ENV, PREPARE, STUDIO, Project, check_summary, dump

NOTE = 'workspace/guide.md'


def script(count=1):
    episodes = []
    for i in range(1, count + 1):
        scene = dict(key=f's{i}', location='客厅', time='日', setting='内景', cast=['甲'], blocks=[
            dict(key=f'a{i}', kind='action', text='门开了。'),
            dict(key=f'b{i}', kind='dialogue', speaker='甲', text='请进。')])
        episodes.append(dict(key=f'e{i}', title=('初遇' if i == 1 else '告别'), scenes=[scene]))
    return dict(format='screenplay/1', title='回归样例', episodes=episodes)


def shot(i=1, **overrides):
    row = dict(key=f'm{i}', action='开门。', duration=2, audio=[dict(speaker='甲', text='请进。')])
    return dict(row, **overrides)


def cut(shots):
    return dict(format='storyboard/2', scenes=[dict(key='room', scene='客厅', shots=shots)])


def create(p, product=None, rid='script', **options):
    return p.call('submit', requestId=rid, mode='create', product=product or script(), **options)


def board(p, work, i=1, shots=None, product=None):
    basis = p.call('checkout', target=work['keys'][f'e{i}'])['basis']
    product = product or cut([shot()] if shots is None else shots)
    return create(p, product, f'board{i}', basis=basis)


def obj(p, key):
    return p.call('read', target=key)['object']


def edit(p, key, fields, rid, **options):
    return p.call('submit', mode='edit', requestId=rid, edits=[p.edit(key, fields, **options)])


def note(p, text='第一版', path=NOTE, rid='note'):
    p.call('submit', requestId=rid, mode='edit', edits=[dict(target=path, base=0, set=dict(text=text))])
    return dict(kind='reference', target=path, version=1)


def export(p, root, name, **options):
    f = root / (name + '.zip')
    data = p.call('export', output=str(f), **options)
    with zipfile.ZipFile(f) as z:
        if z.testzip() is not None:
            raise ValueError('ZIP 校验失败')
        return data, {k: z.read(k).decode('utf-8-sig') for k in z.namelist()}


def notes(files):
    return [text for name, text in files.items() if name.endswith('.md')]


def asset_plan(p, root, name, **request):
    brief = p.call('brief')
    f = root / (name + '.json')
    dump(f, dict(project=brief['project'], at=brief['through'], requestId=name, **request))
    return p.asset('plan', '@' + str(f))


class Consistency(unittest.TestCase):
    def setUp(self):
        folder = TemporaryDirectory(prefix='studio-consistency-')
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.p = Project(self.root / 'synthetic')
        self.p.call('init', title='跨入口核对')
        self.lock = self.p.lock('agent/manager')
        self.lock.__enter__()
        self.addCleanup(self.lock.__exit__, None, None, None)

    def tearDown(self):
        self.assertTrue(self.p.call('check')['verified'])

    def test_candidate_inputs(self):
        p = self.p
        explicit = note(p)
        work = create(p)
        ref = dict(target=NOTE, kind='reference')
        proposals = {
            'edit': dict(edits=[p.edit(work['id'], dict(title='第二稿'), refs=[ref])]),
            'create': dict(product=script(), noteRefs=[ref]),
            'explicit': dict(product=script(), noteRefs=[explicit]),
            'by_hash': dict(product=script(), noteRefs=[dict(ref, hash=p.call('read', target=NOTE)['hash'])]),
        }
        requests = {k: dict(mode='candidate', requestId=k, **v) for k, v in proposals.items()}
        pending = {k: p.request('submit', **v) for k, v in requests.items()}
        at = p.call('brief')['through']
        edit(p, NOTE, dict(text='第二版'), 'revise')
        for name, reply in pending.items():
            with self.subTest(name=name):
                cid = reply['data']['candidate']
                self.assertEqual(p.request('submit', **requests[name]), reply)
                self.assertFalse(p.call('proposal', target=cid, at=at)['stale'])
                review = p.call('proposal', target=cid, workspace='both')
                args = dict(requestId='apply_' + name, candidate=cid, confirm=True)
                if name == 'explicit':
                    self.assertFalse(review['stale'])
                    adopted = p.call('adopt', **args)
                    self.assertEqual(obj(p, adopted['id'])['refs'][0]['version'], 1)
                    self.assertEqual(notes(export(p, self.root, name, format='zip', target=adopted['id'])[1]), ['第一版'])
                else:
                    self.assertTrue(review['stale'])
                    self.assertEqual((review['conflicts'][0]['expected'], review['conflicts'][0]['actual']), (1, 2))
                    p.request('adopt', error='INPUT_CHANGED', **args)
                    self.assertEqual(p.call('proposal', target=cid)['state'], 'open')
        self.assertEqual(obj(p, work['id'])['version'], 1)

    def test_asset_template_round_trip(self):
        p = self.p
        work = create(p)
        card = dict(key='key', kind='prop', name='钥匙', visual='金色', evidence=[work['keys']['b1']])
        p.save(asset_plan(p, self.root, 'card', elements=[card]))
        key = p.asset('read', 'key')['id']
        links = [{k: r[k] for k in ('kind', 'target', 'version')} for r in obj(p, key)['refs']]
        edit(p, key, {}, 'attach', refs=links + [note(p)])
        before = obj(p, key)

        def attachments(label):
            return notes(export(p, self.root, label, format='zip', includeAssetNotes=True)[1])

        def plan(label, **patch):
            spec = p.asset('read', 'key', '--for-plan')
            spec['requestId'] = label
            spec['elements'][0].update(patch)
            f = self.root / (label + '.json')
            dump(f, spec)
            return p.asset('plan', '@' + str(f))

        self.assertEqual(attachments('before'), ['第一版'])
        self.assertEqual(plan('stock')['edits'], [])
        silver = plan('silver', visual='银色')
        edit(p, NOTE, dict(text='第二版'), 'revise')
        p.save(silver)
        after = obj(p, key)
        self.assertEqual(after['fields']['data']['visual'], '银色')
        self.assertEqual(after['version'], before['version'] + 1)
        self.assertEqual(after['refs'], before['refs'])
        self.assertEqual(attachments('after'), ['第一版'])

    def test_candidate_private_inputs_and_public_pins(self):
        p = self.p
        pin = note(p)
        work = create(p)
        public = work['keys']['a1']
        hidden = dict(kind='reference', target=NOTE)
        cid = p.save(dict(requestId='new', mode='candidate', product=script(), noteRefs=[hidden]))['candidate']
        explicit = p.edit(work['id'], {}, refs=[pin])
        cid2 = p.save(dict(requestId='linked', mode='candidate', edits=[explicit]))['candidate']
        for c in (cid, cid2):
            view = p.call('proposal', target=c)
            self.assertTrue(view['hiddenReferences'])
            self.assertNotIn(NOTE, json.dumps(view))
            complete = p.call('proposal', target=c, workspace='both')
            self.assertIn(NOTE, json.dumps(complete))
        self.assertEqual(complete.get('referenceInputs', []), [])
        # A user relation named "basis" is not automatically a product input.
        target = work['keys']['b1']
        updated = p.edit(target, {}, refs=[dict(kind='basis', target=public)])
        args = dict(mode='candidate', edits=[updated], requestId='public',
                    basis=p.call('checkout', target=work['keys']['e1'])['basis'], inputPolicy='pinned')
        proposal = p.save(args)['candidate']
        edit(p, public, dict(text='等一下。'), 'source2')
        self.assertTrue(p.call('proposal', target=proposal)['stale'])
        p.request('adopt', candidate=proposal, requestId='block', confirm=True, error='INPUT_CHANGED')
        edit(p, NOTE, dict(text='更新。'), 'note2')
        self.assertEqual(p.call('proposal', target=cid)['conflicts'], [dict(internal=True)])
        self.assertFalse(p.call('proposal', target=cid2)['stale'])
        p.call('adopt', candidate=cid2, requestId='adopt', confirm=True)
        self.assertNotIn(NOTE, json.dumps(p.call('proposal', target=cid2)))
        self.assertEqual(notes(export(p, self.root, 'linked', format='zip')[1]), ['第一版'])

    def test_batch_versions_and_wrong_flags(self):
        p = self.p
        work = create(p)
        a, b = work['keys']['a1'], work['keys']['b1']
        first = p.edit(a, dict(text='关门。'), refs=[dict(kind='see', target=b)])
        second = p.edit(b, dict(text='别走。'), refs=[dict(kind='see', target=a)])
        candidate = p.save(dict(requestId='both', mode='candidate', edits=[first, second]))['candidate']
        self.assertEqual(p.call('proposal', target=candidate, workspace='both').get('referenceInputs', []), [])
        p.call('adopt', requestId='adopt', candidate=candidate, confirm=True)
        for source, target in ((a, b), (b, a)):
            row = obj(p, source)
            self.assertEqual(row['refs'], [dict(kind='see', target=target, version=2, at=row['commit'])])
        before = p.call('brief')['through']
        for req, code in [
            (dict(mode='candidate', product=script(), edits=None), 'INVALID_ARGUMENT'),
            (dict(mode='candidate', product=script(), inputPolicy='pinnd'), 'INVALID_REQUEST'),
            (dict(mode='create', product=script(), inputPolicy=False), 'INVALID_REQUEST'),
            (dict(mode='edit', edits=[p.edit(a, dict(text='无效'))], inputPolicy=None), 'INVALID_REQUEST'),
            (dict(mode='edit', edits=[p.edit(a, dict(text='无效'))], noteRefs=[]), 'INVALID_REQUEST'),
            (dict(mode='candidate', product=script(), noteRefs=None), 'INVALID_ARGUMENT'),
            (dict(mode='create', product=script(), productFile=None), 'INVALID_REQUEST'),
            (dict(mode='candidate', product=script(), noteRefs=[dict(kind='bad', target=NOTE, typo=None)]),
             'UNKNOWN_ARGUMENT'),
            (dict(mode='edit', edits=[p.edit(a, {}, refs=[dict(kind='see', target=b, hash='0'*64)]),
                                      p.edit(b, dict(text='未发布'))]), 'INPUT_CHANGED')]:
            for op in ('preview', 'validate', 'submit'):
                with self.subTest(op=op, code=code):
                    p.request(op, **req, requestId='bad', error=code)
        self.assertEqual(before, p.call('brief')['through'])

    def test_asset_usage_and_style_round_trip(self):
        p = self.p
        work = create(p)
        cut_id = board(p, work)['id']
        spec = dict(style='素描', board=cut_id, shots={'m1': dict(setting=[], detail='已查')})
        p.save(asset_plan(p, self.root, 'base', **spec))
        style = p.asset('overview')['data']['styleInfo']['id']
        usage = p.asset('shot', 1, 1)['data']['mapping']
        pin = note(p)
        for label, key in [('st', style), ('us', usage)]:
            refs = [dict(kind=r['kind'], target=r['target'], version=r['version']) for r in obj(p, key).get('refs', [])]
            edit(p, key, {}, label, refs=refs + [pin])
        before = {key: obj(p, key)['refs'] for key in (style, usage)}
        template = p.asset('shot', 1, 1, '--for-plan')
        spec = dict(board=cut_id, shots=template['shots'], style='素描',
                    styleBaseHash=p.asset('overview')['data']['styleInfo']['hash'])
        self.assertEqual(asset_plan(p, self.root, 'unchanged', **spec)['edits'], [])
        spec['style'] = '木刻'
        spec['shots']['m1']['detail'] = '复查'
        p.save(asset_plan(p, self.root, 'changed', **spec))
        self.assertEqual({key: obj(p, key)['refs'] for key in (style, usage)}, before)
        self.assertEqual(notes(export(p, self.root, 'notes', format='zip', includeAssetNotes=True)[1]), ['第一版'])

    def test_historical_script_and_board_batch(self):
        p = self.p
        work = create(p)
        old = board(p, work)['id']
        at = p.call('brief')['through']
        edit(p, work['keys']['b1'], dict(text='再见。'), 'rewrite')
        basis = p.call('checkout', target=work['keys']['e1'])['basis']
        new = create(p, cut([shot(audio=[dict(speaker='甲', text='再见。')])]), 'alt', basis=basis)['id']
        args = dict(boardIds=[new, old], includeScript=True, outline=True)
        view = p.call('shot-context', **args)
        self.assertEqual([g['board'] for g in view['items']], [new, old])
        for item, text in zip(view['items'], ('再见。', '请进。')):
            self.assertEqual(item['script'][-1]['text'], text)
            self.assertEqual(item['script'], p.call('shot-context', target=item['board'])['items'][0]['script'])
            self.assertEqual(item['shots'][0]['audio'][0]['text'], text)
        page = p.call('shot-context', **args, limit=1)
        self.assertEqual(page['next']['at'], view['at'])
        self.assertEqual(p.call('shot-context', **args, at=view['at'], offset=1)['items'], view['items'][1:])
        p.request('shot-context', **args, at=at, error='NOT_FOUND')
        for bad in [dict(boardIds=[]), dict(boardIds=[old, old]), dict(boardIds=[work['id']]),
                    dict(boardIds=[None]), dict(boardIds=[old]*101), dict(target=old), dict(after=at),
                    dict(outline=False), dict(selection='affected')]:
            p.request('shot-context', **dict(args, **bad), error='INVALID_REQUEST')
        item, = p.call('catalog', target=old, fields=['refs', 'refPins', 'children'])['items']
        for full, light in zip(item['refs'], item['refPins']):
            self.assertEqual(full.pop('hash'), p.call('read', target=full['target'], version=full['version'])['hash'])
            self.assertEqual(light, full)
        self.assertEqual(item['children'], obj(p, old)['children'])
        self.assertNotIn('children', p.call('catalog', target=old)['items'][0])

    def test_spoken_chars_and_search_pages(self):
        p = self.p
        text = '你A２𠀀、③🌙。'
        body = script()
        scene = body['episodes'][0]['scenes'][0]
        scene['cast'].append('梁&王')
        scene['blocks'][1]['text'] = text
        scene['blocks'].append(dict(key='n1', kind='narration', text='旁白！'))
        work = create(p, body)
        shots = [shot(i, action='出门。', audio=[]) for i in range(1, 18)]
        shots[0]['audio'] = [dict(speaker='甲', text=text), dict(text='旁白！')]
        cut_data = board(p, work, shots=shots)
        sid = cut_data['keys']['m1']
        at = p.call('brief')['through']
        self.assertEqual(p.call('search', kind='scene', q='梁&王', countOnly=True)['count'], 1)
        for collection in ('blocks', 'shots'):
            metrics = dict(spoken={'sum': 'spokenChars'})
            result = p.call('aggregate', collection=collection, metrics=metrics)
            self.assertEqual(result['items'][0]['metrics']['spoken'], 7)
            rows = p.list('find', collection=collection, select=['spokenChars'])
            self.assertEqual(sum(row['spokenChars'] for row in rows), 7)
        self.assertEqual(p.call('get', id=sid)['spokenChars'], 7)
        self.assertEqual(p.call('shot-context', target=cut_data['id'], speechSummary=True)['pageCounts']['spokenChars'], 7)
        p.request('preview', mode='edit', edits=[p.edit(sid, dict(spokenChars=500))], error='UNKNOWN_FIELD')
        edit(p, sid, dict(audio=[]), 'silent')
        self.assertEqual(p.call('get', id=sid)['spokenChars'], 0)
        self.assertEqual(p.call('get', id=sid, at=at)['spokenChars'], 7)
        args = dict(kind='shot', q='出门。')
        self.assertEqual(p.call('search', **args)['nextOffset'], 8)
        self.assertEqual(len(p.list('search', **args)), 17)
        self.assertEqual(p.call('search', **args, countOnly=True)['count'], 17)
        groups = p.list('search', **args, groupBy='board', limit=4)
        self.assertEqual([n for row in groups for n in row['shots']], list(range(1, 18)))
        for bad in [dict(groupBy='board', countOnly=True), dict(groupBy='other'), dict(pictureMatch='fields'),
                    dict(pictureMatch='arbitrary', duplicates=True)]:
            p.request('search', **args, **bad, error='INVALID_REQUEST')

    def test_selection_replay(self):
        p = self.p
        work = create(p, noteRefs=[note(p)])
        board(p, work)

        def pick(label):
            path = self.root / (label + '.json')
            dump(path, p.request('export', format='zip', preview=True, episodeIndex=True, checklist=True))
            return dict(selectionFile=str(path))

        clean = pick('clean')
        edit(p, NOTE, dict(text='第二版'), 'revise')
        stale = pick('stale')
        first, a = export(p, self.root, 'first', **stale)
        note(p, '无关文档', 'workspace/other.md', 'unrelated')
        edit(p, NOTE, dict(text='第三版'), 'again')
        second, b = export(p, self.root, 'next', **stale)
        self.assertEqual(first['at'], second['at'])
        historical = p.call('export', target=work['id'], format='md', at=first['at'])
        ref, = historical['referencedNotes']
        self.assertEqual((ref['version'], ref['currentVersion'], ref['stale']), (1, 2, True))
        self.assertEqual(ref['currentHash'], p.call('read', target=NOTE, version=2)['hash'])
        self.assertNotIn(p.call('read', target=NOTE)['hash'], json.dumps(historical))
        self.assertEqual(len(first['warnings']), 1)
        self.assertEqual(first['warnings'], second['warnings'])
        self.assertEqual(a, b)
        self.assertEqual(notes(b), ['第一版'])
        self.assertIn('1 份引用笔记', next(v for k, v in b.items() if '核对清单' in k))
        earlier, c = export(p, self.root, 'earlier', **clean)
        self.assertFalse(earlier['warnings'])
        self.assertEqual(notes(c), ['第一版'])

    def test_invalid_patch_no_effect(self):
        p = self.p
        work = create(p, noteRefs=[note(p)])
        for key, fields, extra, code in [
            (work['keys']['b1'], dict(speker=None), {}, 'UNKNOWN_FIELD'),
            (work['id'], dict(title='第二稿'), dict(refs=None), 'INVALID_ARGUMENT'),
            (work['id'], dict(title='第二稿'), dict(refs=[dict(kind='reference', target=NOTE, version=None)]), 'INVALID_ARGUMENT'),
        ]:
            with self.subTest(fields=fields, extra=extra):
                before = obj(p, key)
                op = dict(op='update', id=key, ifMatch=p.call('get', id=key)['ifMatch'], set=fields, **extra)
                for preview in (True, False):
                    p.request('save', preview=preview, ops=[op], requestId='save_bad', error=code)
                for mode in ('edit', 'candidate'):
                    for action in ('validate', 'preview', 'submit'):
                        p.request(action, mode=mode, requestId='bad', edits=[p.edit(key, fields, **extra)], error=code)
                self.assertEqual(before, obj(p, key))
        edit(p, work['id'], dict(title='只改标题'), 'keep')
        self.assertEqual(notes(export(p, self.root, 'keep', format='zip')[1]), ['第一版'])
        edit(p, work['id'], {}, 'clear', refs=[])
        self.assertEqual(notes(export(p, self.root, 'clear', format='zip')[1]), [])
        # A refs-only update is valid even if a serializer includes an empty set.
        def request(**extra):
            token = p.call('get', id=work['id'])['ifMatch']
            return dict(op='update', id=work['id'], ifMatch=token, set={}, **extra)
        for i, links in enumerate(([dict(kind='reference', target=NOTE, version=1)], [])):
            args = dict(ops=[request(refs=links)], requestId=f'links_{i}')
            plan = p.call('save', preview=True, **args)
            result = p.call('save', **args)
            self.assertEqual(result['summary'], dict(plan['summary'], requestId=args['requestId']))
            self.assertEqual(len(obj(p, work['id']).get('refs', [])), len(links))
        at = p.call('brief')['through']
        p.request('save', ops=[request()], requestId='empty', error='INVALID_REQUEST')
        p.request('submit', mode='edit', edits=[p.edit(work['id'], {})], requestId='empty', error='INVALID_REQUEST')
        self.assertEqual(p.call('brief')['through'], at)

    def test_product_file_matches_inline(self):
        p = self.p
        bundle = dict(product=script(), noteRefs=[note(p)])
        f = self.root / 'bundle.json'
        dump(f, bundle)
        for label, request in [('inline', bundle), ('wrapped', dict(productFile=str(f)))]:
            out = p.save(dict(mode='create', requestId=label, **request))
            files = export(p, self.root, label, format='zip', target=out['id'])[1]
            self.assertEqual(notes(files), ['第一版'])
        before = p.call('brief')['through']
        for body, args, name in [(bundle, dict(noteRefs=bundle['noteRefs']), 'noteRefs'),
                                 (dict(bundle, noteRef=[]), {}, 'noteRef')]:
            dump(f, body)
            for op in ('preview', 'submit'):
                err = p.request(op, mode='create', requestId='bad', productFile=str(f), error='INVALID_REQUEST', **args)
                self.assertIn(name, err['error']['message'])
        self.assertEqual(before, p.call('brief')['through'])

    def test_episode_positions(self):
        p = self.p
        work = create(p, script(2))
        key = board(p, work, shots=[shot(action='动作甲')])['id']
        board(p, work, i=2, shots=[shot(action='动作乙')])
        plan = p.call('finalize', target=key, allowDraftDependencies=True)['plan']
        p.call('finalize', requestId='seal', confirm=True, reason='保留原集序', **plan['confirmInput'])
        old = p.call('release', target=key, format='shotlist', requestId='freeze', confirm=True)
        at = p.call('brief')['through']
        edit(p, work['id'], {}, 'swap', order=[work['keys']['e2'], work['keys']['e1']])

        def number(text):
            return next(int(row[0]) for row in csv.reader(io.StringIO(text)) if '动作甲' in row)

        formal = p.call('export', target=key, format='shotlist', formalVersion=1)
        self.assertEqual(number(formal['content']), 1)
        self.assertEqual(formal['content'], p.call('released', target=old['id'])['content'])
        for expected, when in [(2, {}), (1, dict(at=at))]:
            view = p.call('shot-context', target=key, **when)['items'][0]
            self.assertEqual([view['basisEpisodeNumber'], view['episodeNumber']], [1, expected])
            md = p.call('export', format='md', target=key, **when)
            solo = p.call('export', format='shotlist', target=key, **when)
            data, files = export(p, self.root, 'pack' + str(expected), format='zip', **when)
            self.assertIn(f'第 {expected} 集', md['content'].splitlines()[0])
            self.assertEqual(number(solo['content']), expected)
            self.assertEqual(number(next(v for k, v in files.items() if k.endswith('.csv'))), expected)
            for reply in (md, solo, data):
                self.assertEqual(any('集号' in w for w in reply.get('warnings', [])), expected != 1)

    def test_complete_duration(self):
        p = self.p
        work = create(p, script(2))
        board(p, work)

        def season():
            return p.call('export', preview=True, episodeIndex=True, format='zip')

        self.assertNotIn('durationMs', season())
        blank = board(p, work, 2, [])
        partial = season()
        self.assertEqual(partial['knownDurationMs'], 2000)
        self.assertEqual([x.get('durationMs') for x in partial['episodeIndex']], [2000, None])
        self.assertNotIn('durationMs', partial)
        edit(p, blank['id'], dict(insert=dict(scene='room', shots=[shot(duration=3)])), 'fill')
        self.assertEqual(season()['durationMs'], 5000)

    def test_restore_receipt(self):
        p = self.p
        key = board(p, create(p))['keys']['m1']
        edit(p, key, dict(duration=5), 'long')
        args = dict(target=key, version=1, base=2, field='durationMs')
        preview = p.call('restore', **args)
        self.assertEqual(obj(p, key)['fields']['durationMs'], 5000)
        saved = p.call('restore', **args, confirm=True, requestId='restore', previewId=preview['previewId'])
        self.assertEqual(obj(p, key)['fields']['durationMs'], 2000)
        summary = saved['summary']
        self.assertEqual(summary.pop('requestId'), 'restore')
        self.assertEqual(summary, preview['summary'])
        self.assertEqual(summary['durationChanged'], 1)
        self.assertEqual(summary['objectCount'], preview['changes'])
        self.assertEqual(summary['timing']['durationMs'], 2000)

    def test_restore_preview_checks_entire_board(self):
        p = self.p
        keys = board(p, create(p), shots=[shot(1), shot(2)])['keys']
        edit(p, keys['m1'], dict(durationMs=1), 'short')
        edit(p, keys['m2'], dict(durationMs=9007199254740990), 'limit')
        at = p.call('brief')['through']
        p.request('restore', target=keys['m1'], version=1, base=2, field='durationMs', error='INVALID_FORMAT')
        self.assertEqual(obj(p, keys['m1'])['fields']['durationMs'], 1)
        self.assertEqual(p.call('brief')['through'], at)

    def test_move_across_scene(self):
        p = self.p
        scenes = [dict(key='room_a', scene='门内', shots=[shot(1), shot(2, action='等待。')]),
                  dict(key='room_b', scene='门外', shots=[shot(3)])]
        key = board(p, create(p), product=dict(format='storyboard/2', scenes=scenes))['id']

        def rows(**args):
            return p.call('shot-context', target=key, neighbors=0, **args)['items'][0]['shots']

        at = p.call('brief')['through']
        before = rows()
        boundary = obj(p, key)['fields']['scenes']
        boundary[0]['count'], boundary[1]['count'] = 1, 2
        summary = edit(p, key, dict(scenes=boundary), 'repartition')['summary']
        self.assertEqual([r['key'] for r, s in zip(before, rows()) if r['sceneKey'] != s['sceneKey']], ['m2'])
        self.assertEqual(summary['shotsMoved'], 1)
        self.assertFalse(summary['orderChanged'])
        for mode in ('changed', 'affected'):
            subset = rows(selection=mode, after=at)
            self.assertEqual([r['key'] for r in subset], ['m2'])
            self.assertEqual(subset[0]['sceneKey'], 'room_b')
            self.assertEqual(subset[0]['previousSceneKey'], 'room_a')
            self.assertEqual(subset[0]['before']['sceneKey'], 'room_a')
        summary = p.call('change-summary', target=key, after=at)['items'][0]['boards'][0]
        self.assertEqual(summary['shotsMoved'], 1)

    def test_mentions_independent_of_registration(self):
        p = self.p
        work = create(p)
        shots = [shot(i, action='甲握着钥匙。', audio=[dict(speaker='甲', text='钥匙在哪里')]) for i in (1, 2)]
        key = board(p, work, shots=shots)['id']
        prop = dict(key='key', kind='prop', name='钥匙', visual='金色', origin='original')
        room = dict(key='room', kind='location', name='客厅', visual='方桌', origin='commission')
        p.save(asset_plan(p, self.root, 'card', elements=[prop, room], board=key,
                          shots={'m1': dict(setting=['room'], visible=['key'])}))

        def counts():
            return p.asset('compare', 'key', '--board', key, '--text', '--summary')['data']['counts']

        before = counts()
        raw = '[{"name":"room","name":"key"}]'
        failed = subprocess.run([STUDIO, p.path, 'asset', 'uses', '--batch', raw, '--format', 'json'],
                                capture_output=True, env=ENV, timeout=30)
        self.assertNotEqual(failed.returncode, 0)
        err = json.loads(failed.stdout)['error']
        self.assertEqual((err['code'], err['path']), ('INVALID_REQUEST', '/batch'))
        self.assertIn('重复', err['message'])
        p.save(asset_plan(p, self.root, 'map', board=key, shots={'m2': dict(setting=['room'])}))
        for c in (before, counts()):
            self.assertEqual([c[k] for k in ('shots', 'picture', 'audioText', 'mention', 'visible')], [2, 2, 2, 2, 1])

    def test_search_content_not_encoding(self):
        p = self.p
        story = script()
        phrase = r'例A&B<门>"乙"\原文'
        story['episodes'][0]['scenes'][0]['blocks'][1]['text'] = phrase
        work = create(p, story)
        board(p, work, shots=[shot(audio=[dict(speaker='甲', text=phrase)])])
        for q, expected in [(phrase, 1), (r'例A\u0026B', 0), ('speaker', 0), ('例A', 1)]:
            for kind in ('block', 'shot'):
                with self.subTest(kind=kind, q=q):
                    args = dict(kind=kind, q=q)
                    detail = p.call('search', **args)['items']
                    self.assertEqual(p.call('search', **args, countOnly=True)['count'], expected)
                    self.assertEqual(len(detail), expected)
                    summary = p.call('search', **args, summaryOnly=True)['items']
                    self.assertEqual([r['id'] for r in detail], [r['id'] for r in summary])
                    if expected:
                        self.assertIn(phrase, detail[0]['excerpt'])

    def test_prepare_rejects_lossy_input(self):
        p = self.p
        work = create(p)
        check = self.root / 'checkout.json'
        dump(check, p.request('checkout', target=work['keys']['e1']))
        raw = json.dumps(cut([shot(duration='TOKEN')])).replace('"TOKEN"', '0.123000000000000001')
        duplicate = json.dumps(script(), ensure_ascii=False).replace('"请进。"', '"第一句","text":"第二句"')
        for label, content, code, args in [
            ('duplicate', duplicate, 'INVALID_REQUEST', []), ('fraction', raw, 'INVALID_FORMAT', [check]),
            ('finite', raw.replace('0.123000000000000001', 'NaN'), 'INVALID_REQUEST', [check]),
        ]:
            with self.subTest(label=label):
                draft, output = self.root / (label + '.json'), self.root / (label + '-out.json')
                draft.write_text(content, encoding='utf-8')
                extra = dict(basisFile=str(check)) if args else {}
                p.request('preview', mode='create', productFile=str(draft), error=code, **extra)
                proc = subprocess.run([sys.executable, '-B', PREPARE, *args, draft, output],
                                      capture_output=True, env=ENV, timeout=30)
                self.assertNotEqual(proc.returncode, 0)
                self.assertNotIn(b'Traceback', proc.stderr)
                self.assertFalse(output.exists())
        draft.write_text(raw.replace('0.123000000000000001', '0.123'), encoding='utf-8-sig')
        subprocess.check_output([sys.executable, '-B', PREPARE, check, draft, output], env=ENV, timeout=30)
        self.assertEqual(json.loads(output.read_bytes())['product']['scenes'][0]['shots'][0]['duration'], 0.123)
        p.call('preview', mode='create', productFile=str(output), basisFile=str(check))

    def test_new_type_and_card_in_candidate(self):
        p = self.p
        work = create(p)
        card = dict(key='key', kind='prop', name='钥匙', visual='金色', evidence=[work['keys']['b1']])
        request = asset_plan(p, self.root, 'card', elements=[card])
        trial = dict(request, mode='candidate', requestId='candidate')
        p.call('preview', **request)
        p.call('preview', **trial)
        bad = json.loads(json.dumps(trial))
        next(e for e in bad['edits'] if e['target'].startswith('assets/'))['set']['data'] = {}
        p.request('submit', **bad, error='INVALID_FORMAT')
        reject = p.save(dict(trial, requestId='to_reject'))['candidate']
        p.call('reject', candidate=reject, requestId='reject')
        cid = p.save(trial)['candidate']
        self.assertFalse(p.call('types')['items'])
        self.assertFalse(p.call('assets')['items'])
        self.assertFalse(p.call('proposal', target=cid)['stale'])
        p.call('adopt', candidate=cid, confirm=True, requestId='adopt')
        self.assertTrue(p.call('types')['items'])
        self.assertEqual(p.asset('read', 'key')['data']['name'], '钥匙')

    def test_edit_needs_digest(self):
        p = self.p
        work = create(p)
        key = work['keys']['b1']
        for mode in ('edit', 'candidate'):
            for op in ('validate', 'preview', 'submit'):
                change = dict(target=key, base=1, set=dict(text='晚安。'))
                p.request(op, mode=mode, requestId='missing_hash', edits=[change], error='BASE_REQUIRED')
        self.assertEqual(obj(p, key)['version'], 1)
        basis = p.call('checkout', target=work['keys']['e1'])['basis']
        p.save(dict(requestId='keyed', mode='edit', basis=basis, edits=[dict(key='b1', set=dict(text='晚安。'))]))
        self.assertEqual(obj(p, key)['fields']['text'], '晚安。')

    def test_init_sidecar(self):
        def init(path, dest):
            return subprocess.run([STUDIO, path, 'init', '{"title":"样例"}', '--format', 'json', '--json-out', dest],
                                  capture_output=True, env=ENV, timeout=30)
        for label in ('new', 'existing'):
            path, dest = self.root / label, self.root / (label + '.json')
            if label == 'existing':
                path.mkdir()
            proc = init(path, dest)
            self.assertEqual(proc.returncode, 0, proc.stdout)
            self.assertEqual(json.loads(proc.stdout), json.loads(dest.read_bytes()))
            self.assertTrue(Project(path).call('check')['verified'])
        unused = self.root / 'unused'
        original = dest.read_bytes()
        parent = self.root / 'alias'
        parent.symlink_to(self.root, target_is_directory=True)
        for invalid in (dest, unused / 'inside.json', unused, self.root / 'missing' / 'out.json',
                        parent / 'unused', self.root / 'existing' / '..' / 'unused'):
            self.assertNotEqual(init(unused, invalid).returncode, 0)
            self.assertFalse(unused.exists())
        self.assertNotEqual(init(parent / 'unused' / 'nested', unused).returncode, 0)
        self.assertFalse(unused.exists())
        self.assertEqual(dest.read_bytes(), original)

    def test_rebind_warns_about_retained_note(self):
        p = self.p
        pin = note(p)
        work = create(p)
        episode = work['keys']['e1']
        basis = p.call('checkout', target=episode)['basis']
        key = create(p, cut([shot()]), 'board', basis=basis, noteRefs=[pin])['id']
        edit(p, NOTE, dict(text='第二版'), 'revise_note')
        edit(p, work['keys']['a1'], dict(text='等待。'), 'revise_block')
        scenes = obj(p, key)['fields']['scenes']
        scenes[0]['scene'] = '客厅门口'
        p.request('preview', mode='edit', edits=[p.edit(key, dict(scenes=scenes))], error='INPUT_CHANGED')
        current = p.call('checkout', target=episode)['basis']
        change = dict(mode='rebind', target=key, baseAt=current['at'], basis=current, confirm=True)
        for policy in ('pinned', 'unknown'):
            p.request('preview', **change, inputPolicy=policy, error='INVALID_REQUEST')
        preview = p.call('preview', **change)['plan']
        plan = dict(change, confirm=False, asCandidate=True, requestId='review')
        trial = p.call('preview', view='compact', **plan)['plan']['proposed']
        pending = p.save(plan)['candidate']
        saved = p.call('adopt', requestId='rebind', candidate=pending, confirm=True)
        after = p.call('export', target=key, format='md')
        for reply in (preview, trial, saved, after):
            self.assertTrue(any(NOTE in w and '第 1 版' in w for w in reply.get('warnings', [])))
        self.assertEqual([r['version'] for r in after['referencedNotes']], [1])

    def test_review_receipt_identity(self):
        p = self.p
        episode = create(p)['keys']['e1']
        basis = p.call('checkout', target=episode)['basis']
        # An explicit name can look exactly like an auto-generated one.
        named, empty = 'k_' + '1' * 24, 'sc_' + '2' * 24
        product = cut([dict(action='等。'), dict(key=named, action='开门。')])
        product['scenes'].extend([dict(scene='院子', shots=[]), dict(scene='院子', shots=[], key=empty)])
        req = dict(mode='create', requestId='unnamed', product=product, basis=basis)
        preview = p.call('preview', **req)
        saved = p.save(req)
        original = deepcopy((preview, saved))
        check_summary(p, req, preview, saved)
        self.assertEqual((preview, saved), original)

        for index, fields in [(0, dict(shot=2)), (0, dict(key=named)), (0, dict(issue='missingPicture')),
                              (1, dict(key='k_' + '3' * 24)), (2, dict(sceneKey=empty)),
                              (3, dict(sceneKey='sc_' + '4' * 24))]:
            with self.subTest(index=index, fields=fields), self.assertRaises(AssertionError):
                altered = deepcopy(saved)
                altered['summary']['review'][index].update(fields)
                check_summary(p, req, preview, altered)
        altered = deepcopy(saved)
        altered['summary']['timing']['knownDurationMs'] += 1
        with self.assertRaises(AssertionError):
            check_summary(p, req, preview, altered)
        altered = deepcopy(saved)
        altered['shots'][0]['id'] = '5' * 24
        with self.assertRaises(AssertionError):
            check_summary(p, req, preview, altered)

        key = saved['id']
        scenes = saved['scenes'] + [dict(scene='门口', count=0)]
        p.save(dict(mode='edit', requestId='scene', edits=[p.edit(key, dict(scenes=scenes))]))
        insert = dict(scene='room', before=named, shots=[dict(action='看表。')])
        addition = dict(mode='edit', requestId='insert', edits=[p.edit(key, dict(insert=insert))])
        before = p.call('preview', **addition)
        after = p.save(addition)
        # A generated key from a previous commit is now a stable identity.
        after['summary']['review'][0]['key'] = 'k_' + '6' * 24
        with self.assertRaises(AssertionError):
            check_summary(p, addition, before, after)

    def test_picture_equality(self):
        p = self.p
        work = create(p)
        shots = [shot(1, action='电话响。'), shot(2, action='电话响。'),
                 shot(3, action='门 → 窗'), shot(4, start='门', action='窗')]
        board_data = board(p, work, shots=shots)

        def groups(**kw):
            return p.call('search', kind='shot', duplicates=True, **kw)

        self.assertEqual(groups()['total'], 1)
        change = edit(p, board_data['keys']['m2'], dict(start='电话响。', action=None), 'move_text')
        self.assertEqual(change['summary']['pictureChanged'], 1)
        self.assertEqual(groups()['total'], 0)
        self.assertEqual(groups(pictureMatch='fields')['total'], 0)
        self.assertEqual(groups(pictureMatch='text')['total'], 2)
        checkout = self.root / 'checkout.json'
        draft, output = self.root / 'draft.json', self.root / 'product.json'
        dump(checkout, p.request('checkout', target=work['keys']['e1']))
        dump(draft, p.call('checkout', target=board_data['id'])['product'])
        out = subprocess.check_output([sys.executable, '-B', PREPARE, checkout, draft, output, '--short-drama'],
                                      env=ENV, timeout=30)
        self.assertFalse(json.loads(out)['matchingPictureText'])
        edit(p, board_data['keys']['m3'], dict(start='门', action='窗'), 'same_fields')
        self.assertEqual(groups(q='窗')['total'], 1)
        self.assertEqual(groups(q='门 → 窗')['total'], 0)
        self.assertEqual(groups(q='门 → 窗', pictureMatch='text')['total'], 1)


if __name__ == '__main__':
    unittest.main()
