"""CLI coverage for local Markdown selections and draft review reasons."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory

from agent_workflow import Project, dump, note, read, run
from agent_workflow_edges import CFG, FIRST, PLAN
from original_episodes import original

PEOPLE = 'workspace/人物.md'
LOG = 'workspace/讨论.md'
VISUAL = 'workspace/视觉.md'
A = '## 沈栀\n### 基础设定\n不知道归属。\n### 进展\n第20集收到信。'
B = '## 陆媛\n### 基础设定\n保管项链。'
C = '## 店主\n中段出场。'
TEXT = '# 人物\n' + A + '\n' + B
SEL = ['--note-section', PEOPLE, '沈栀/基础设定']
BOTH = [*SEL, '--note-section', PEOPLE, '陆媛']


def setup(tmp, count):
    p = Project(tmp/'project')
    p.call('init', title='笔记选区')
    with p.lock('agent/setup'):
        note(p, CFG, json.dumps({'集数': count}), 'cfg')
        note(p, PLAN, '\n'.join(f'第{n}集 选择{n}' for n in range(1, count+1)), 'plan')
        note(p, PEOPLE, TEXT, 'people')
        note(p, LOG, '讨论中', 'log')
    return p


def progress(p, expected):
    status = p.call('handoff', limit=100)['draftProgress']
    assert status['reviewCount'] == len(expected) and status['review'] == list(expected), status


def write(p, tmp, n, *args):
    ctx, body = tmp/f'ctx{n}', tmp/f'ep{n}'
    output = run(p, 'context', n, *args, '--out', ctx)
    dump(body, original(n))
    run(p, 'save', ctx, body, '--request-id', f'ep{n}', '--out', tmp/f'proof{n}')
    return output


def sections(tmp):
    p = setup(tmp, 1)
    with p.lock('agent/check'):
        bad = tmp/'bad'
        for args, reason in [
            (['--note-section', PEOPLE, '基础设定'], '重名'),
            (['--note-section', PEOPLE, '店主'], '未找到'),
            (['--note-section', CFG, '人物'], 'Markdown'),
            ([*SEL, *SEL], '重复选择'),
            ([*SEL, '--note', PEOPLE], '同一笔记'),
            (['--note-lines', PEOPLE, 1, 3, *SEL], '同一笔记'),
            ([*SEL, '--note-lines', PEOPLE, 1, 3], '同一笔记'),
            (['--reference', PEOPLE, *SEL], '只读参考'),
        ]:
            run(p, 'context', 1, *args, '--out', bad, error=reason)
            assert not bad.exists()
        assert 'draftProgress' not in p.call('handoff')
        ctx, body = tmp/'ctx', tmp/'ep'
        info = run(p, 'context', 1, *BOTH, '--out', ctx)
        assert '不知道归属' in info and '保管项链' in info and '收到信' not in info
        # The card remains valid when other sections move between context and save.
        reordered = '# 人物\n' + B + '\n\n' + A
        note(p, PEOPLE, reordered, 'move', 1)
        dump(body, original(1))
        save = ['save', ctx, body, '--cite', 's1', PEOPLE, '--request-id', 'draft']
        run(p, *save)
        saved = p.call('read', target=FIRST)['object']
        plan = json.loads(saved['fields']['text'])['planning']
        assert plan['notes'] == [PEOPLE] and plan['inputs'][PEOPLE] == 2
        assert plan['noteSections'] == {PEOPLE: ['沈栀/基础设定', '陆媛']}
        more = reordered.replace('收到信', '打开信') + '\n' + C
        note(p, PEOPLE, more, 'more', 2)
        assert '已核回执' in run(p, *save)
        progress(p, [])
        row, = p.list('episode-context', memory=PEOPLE)
        assert row['sections'] == plan['noteSections'][PEOPLE] and row['keys'] == ['s1']
        assert row['change']['selectionChanged'] is False and not row['needsReview']
        package = tmp/'script'
        run(p, 'assemble', '--count', 1, '--title', '选区', '--record', 'workspace/采用.md', '--out', package)
        assert '不知道归属' not in package.read_text() and 'noteSections' not in package.read_text()
        receipt = p.save(dict(mode='create', requestId='adopt', productFile=str(package)))
        ep = receipt['keys']['e1']
        assert p.call('export', target=receipt['id'], format='zip', preview=True)['noteCounts']['selected'] == 0
        stale = tmp/'stale'
        run(p, 'context', 1, '--revise', 1, *BOTH, '--out', stale)
        changed = more.replace('不知道归属', '已经知情')
        note(p, PEOPLE, changed, 'new-fact', 3)
        run(p, 'save', stale, body, '--revise', 1, '--request-id', 'stale', error='创作依据或选区变化')
        assert p.call('read', target=FIRST)['object'] == saved
        progress(p, [1])
        assert p.call('impact', workspace='both')['draftProgress']['review'] == [1]
        rows = p.list('episode-context', memory=PEOPLE, limit=1)
        assert len(rows) == 2
        for r in rows:
            assert r['needsReview'] and r['change']['changedSections'] == ['沈栀/基础设定']
        for args in (['--number', 1], ['--target', ep]):
            text = run(p, 'read', *args, '--sources')
            assert '不知道归属' in text and '已经知情' not in text and '收到信' not in text
            assert '待核标题节 沈栀/基础设定' in text
        run(p, 'assemble', '--count', 1, '--title', '失效', '--record', 'workspace/失效.md',
            '--out', bad, error='汇总前请核对依据')
        assert not bad.exists()
        for i, replacement in enumerate(('## 别人', '## 陆媛\n## 陆媛'), 4):
            note(p, PEOPLE, more.replace('## 陆媛', replacement), f'invalid-{i}', i)
            row = p.list('episode-context', memory=PEOPLE)[0]
            assert row['needsReview'] and row['change']['changedSections'] == ['陆媛']
        # Explicitly change the original selection, preserving the old adopted version.
        rev = tmp/'revision'
        run(p, 'context', 1, '--revise', 1, '--out', bad, error='原稿笔记')
        info = run(p, 'context', 1, '--revise', 1, *SEL, '--out', rev)
        assert '待核标题节 陆媛' in info and '原稿标题节' in info
        run(p, 'save', rev, body, '--revise', 1, '--request-id', 'narrow')
        progress(p, [])
        current = p.call('episode-context', number=1)['current']['creativeBasis']
        assert current['noteSections'][PEOPLE] == ['沈栀/基础设定'] and current['scopes'][PEOPLE] == ['s1']
        adopted = p.call('episode-context', target=ep)['current']['creativeBasis']
        assert adopted['needsReview'] and adopted['noteSections'] == plan['noteSections']
        assert p.call('read', target=FIRST, version=1)['object'] == saved
        assert p.call('check')['verified']


def reasons(tmp):
    p = setup(tmp, 4)
    with p.lock('agent/reasons'):
        ref = p.call('read', target=PEOPLE)
        p.save(dict(mode='edit', requestId='visual', edits=[dict(target=VISUAL, base=0, set=dict(text='构图'),
               refs=[dict(kind='uses', target=PEOPLE, version=1, hash=ref['hash'])])]))
        write(p, tmp, 1, '--note', PEOPLE)
        write(p, tmp, 2, '--note-lines', PEOPLE, 2, 4)
        write(p, tmp, 3, *SEL)
        assert '另有整篇引用' in write(p, tmp, 4, *SEL, '--note', VISUAL)
        note(p, PEOPLE, TEXT+'\n'+C, 'append', 1)
        progress(p, [1, 4])
        uses = p.list('episode-context', memory=PEOPLE)
        assert all(r['change']['kind'] == 'appendedOnly' for r in uses)
        assert all(not r['change']['selectionChanged'] for r in uses if r['number'] > 1)
        assert next(r for r in uses if r['number'] == 4)['wholeInput']
        assert '仅末尾追加' in run(p, 'read', '--number', 1)
        assert '选区正文未变，另有整篇引用' in run(p, 'read', '--number', 4)
        note(p, PEOPLE, '说明\n'+TEXT, 'shift', 2)
        progress(p, [1, 2, 4])
        assert '选区正文已变' in run(p, 'read', '--number', 2)
        note(p, PEOPLE, TEXT, 'restore', 3)
        progress(p, [1, 4])
        assert '正文相同' in run(p, 'read', '--number', 1)
        # Keep selected text identical but change the note's own links.
        source = p.call('read', target=LOG)
        p.save(dict(mode='edit', requestId='refs', edits=[dict(target=PEOPLE, base=4,
               baseHash=p.call('read', target=PEOPLE)['hash'], set=dict(text=TEXT),
               refs=[dict(kind='uses', target=LOG, version=1, hash=source['hash'])])]))
        progress(p, [1, 2, 3, 4])
        change = p.call('episode-context', number=3)['current']['draftReview']['noteChanges'][PEOPLE]
        assert change['refsChanged'] and not change['selectionChanged'] and change['kind'] == 'unchangedText'
        assert '引用关系已变' in run(p, 'read', '--number', 3)


def revisions(tmp):
    p = setup(tmp, 2)
    with p.lock('agent/revise'):
        write(p, tmp, 1, '--note', PEOPLE)
        note(p, PEOPLE, TEXT+'\n'+C, 'append', 1)
        progress(p, [1])
        ctx, proof = tmp/'rev', tmp/'saved'
        info = run(p, 'context', 1, '--revise', 1, *SEL, '--out', ctx)
        assert '仅末尾追加' in info and '中段出场' not in info
        run(p, 'save', ctx, tmp/'ep1', '--revise', 1, '--request-id', 'narrow', '--out', proof)
        progress(p, [])
        info = write(p, tmp, 2, '--note-section', PEOPLE, '店主', '--seen', proof)
        assert '中段出场' in info and '保管项链' not in info
        # Adding prose inside the selected final section must trigger review.
        note(p, PEOPLE, TEXT+'\n'+C+'\n他认出这条项链。', 'inside', 2)
        progress(p, [2])
        review = p.call('episode-context', number=2)['current']['draftReview']
        assert review['noteChanges'][PEOPLE]['changedSections'] == ['店主']
        run(p, 'context', 2, '--revise', 1, '--drop-note', PEOPLE, '--out', tmp/'drop')
        run(p, 'save', tmp/'drop', tmp/'ep2', '--revise', 1, '--request-id', 'drop')
        progress(p, [])
        assert [r['number'] for r in p.list('episode-context', memory=PEOPLE)] == [1]
        # A corrupted historical selector must not fall back to a valid whole-file pin.
        draft = json.loads(p.call('read', target=FIRST)['object']['fields']['text'])
        draft['planning']['noteSections'][PEOPLE] = ['缺失标题']
        note(p, FIRST, json.dumps(draft, ensure_ascii=False), 'bad-title', 2)
        assert p.call('read', target=FIRST)['draftReview']['untracked']
        assert p.call('episode-context', number=2)['current']['draftReview']['changed'] == [FIRST]
        progress(p, [1, 2])


def ensemble(tmp):
    p = setup(tmp, 2)
    with p.lock('agent/ensemble'):
        titles = [f'角色{i}/设定' for i in range(1, 9)]
        text = '# 人物\n' + ''.join(f'## 角色{i}\n### 设定\n动作{i}。\n' for i in range(1, 9))
        text += '## 旧友，来客\n带信。'
        note(p, PEOPLE, text, 'cast', 1)
        bad = tmp/'bad'
        group = ['--note-sections', PEOPLE, '角色1/设定， 角色2/设定']
        for flags, error in [
            (['--note-sections', PEOPLE, '角色1/设定,,角色2/设定'], '非空标题'),
            (['--note-sections', PEOPLE, '角色1/设定,设定'], '重名'),
            (['--note-sections', PEOPLE, '角色1/设定,未知'], '未找到'),
            ([*group, '--note-section', PEOPLE, '角色1/设定'], '重复选择'),
            ([*group, '--note', PEOPLE], '同一笔记'),
            ([*group, '--note-lines', PEOPLE, 1, 2], '同一笔记'),
            ([*group, '--reference', PEOPLE], '只读参考'),
        ]:
            run(p, 'context', 1, *flags, '--out', bad, error=error)
            assert not bad.exists()
        assert 'draftProgress' not in p.call('handoff')
        flags = ['--note-sections', PEOPLE, ','.join(titles)]
        repeated = [arg for title in titles for arg in ['--note-section', PEOPLE, title]]
        run(p, 'context', 1, *repeated, '--out', tmp/'single')
        info = write(p, tmp, 1, *flags)
        assert all(f'动作{i}。' in info for i in range(1, 9)) and '带信。' not in info
        plan = json.loads(p.call('read', target=FIRST)['object']['fields']['text'])['planning']
        assert plan['notes'] == [PEOPLE] and plan['noteSections'] == {PEOPLE: titles}
        assert json.loads((tmp/'single').read_text())['spec'] == json.loads((tmp/'ctx1').read_text())['spec']
        info = write(p, tmp, 2, *group, '--note-section', PEOPLE, '旧友，来客', '--seen', tmp/'proof1')
        assert '带信。' in info and '动作1。' not in info and '动作2。' not in info
        progress(p, [])
        note(p, PEOPLE, text+'\n## 店主\n新到。', 'later', 2)
        progress(p, [])
        note(p, PEOPLE, (text+'\n## 店主\n新到。').replace('动作8', '改动8'), 'revise-cast', 3)
        progress(p, [1])
        assert p.call('check')['verified']


def seen_sections(tmp):
    p = setup(tmp, 2)
    with p.lock('agent/seen'):
        note(p, VISUAL, TEXT, 'copy')
        write(p, tmp, 1, *BOTH)
        seen = ['--seen', tmp/'proof1']
        batch = ['--note-sections', PEOPLE, '陆媛， 沈栀/基础设定']
        cold = run(p, 'context', 2, *batch, '--out', tmp/'cold')
        warm = run(p, 'context', 2, *batch, *seen, '--out', tmp/'warm')
        assert '保管项链' in cold and '不知道归属' in cold
        assert '保管项链' not in warm and '不知道归属' not in warm and '选择2' in warm
        assert read(tmp/'cold') == read(tmp/'warm')
        assert read(tmp/'proof1')['marks'] == read(tmp/'warm')['marks']
        assert '保管项链' not in (tmp/'proof1').read_text()
        dump(tmp/'wrong', dict(read(tmp/'proof1'), project='other'))
        assert run(p, 'context', 2, *batch, '--seen', tmp/'wrong', '--out', tmp/'fallback') == cold
        # Exact selectors only, even when another path or a longer selector yields identical text.
        info = run(p, 'context', 2, *seen, '--note-section', VISUAL, '沈栀/基础设定',
                   '--note-section', PEOPLE, '人物/陆媛', '--out', tmp/'other')
        assert '保管项链' in info and '不知道归属' in info
        for flag, args in [('note', []), ('note-lines', [2, 4]), ('reference', [])]:
            info = run(p, 'context', 2, *seen, '--'+flag, PEOPLE, *args, '--out', tmp/flag)
            assert '不知道归属' in info

        # Omitted sections still guard save. An edit to one must not redisplay its sibling.
        changed = '\ufeff' + TEXT.replace('保管项链', '交还项链').replace('\n', '\r\n')
        note(p, PEOPLE, changed, 'changed', 1)
        dump(tmp/'ep2', original(2))
        run(p, 'save', tmp/'warm', tmp/'ep2', '--request-id', 'stale', error='创作依据或选区变化')
        assert p.call('episode-context', number=2)['current']['missing']
        info = run(p, 'context', 2, *batch, *seen, '--out', tmp/'changed')
        assert '交还项链' in info and '不知道归属' not in info
        note(p, PEOPLE, TEXT+'\n'+B, 'duplicate', 2)
        run(p, 'context', 2, *batch, *seen, '--out', tmp/'bad', error='重名')
        assert not (tmp/'bad').exists()
        # Restore the original selections with only the note's refs changed.
        p.save(dict(mode='edit', requestId='links', edits=[dict(target=PEOPLE, base=3,
               baseHash=p.call('read', target=PEOPLE)['hash'], set=dict(text=TEXT),
               refs=[dict(kind='uses', target=LOG, version=1, hash=p.call('read', target=LOG)['hash'])])]))
        info = run(p, 'context', 2, *batch, *seen, '--out', tmp/'links')
        assert '保管项链' in info and '不知道归属' in info
        note(p, LOG, '更新讨论', 'stale-link', 1)
        run(p, 'context', 2, *batch, *seen, '--out', tmp/'bad', error='请先核对原依据')
        assert not (tmp/'bad').exists()


def rolling(tmp):
    p = setup(tmp, 60)
    with p.lock('agent/series'):
        for n in range(1, 61):
            selectors = BOTH if n <= 19 else ['--note-section', PEOPLE, '陆媛'] if n <= 39 else SEL
            seen = ['--seen', tmp/f'proof{n-1}'] if n > 1 else []
            info = write(p, tmp, n, *selectors, '--reference', LOG, *seen)
            assert ('不知道归属' in info) == (n in (1, 40))
            assert ('保管项链' in info) == (n == 1)
            assert '仅参考' in info
            if n == 19:
                note(p, LOG, '决定加入店主', 'decision', 1)
                note(p, PEOPLE, TEXT+'\n'+C, 'shopkeeper', 1)
                progress(p, [])
        moved = '# 人物\n'+C+'\n'+B+'\n'+A
        note(p, PEOPLE, moved, 'reorder', 2)
        progress(p, [])
        note(p, PEOPLE, moved.replace('不知道归属', '已经知情'), 'knowledge', 3)
        affected = [*range(1, 20), *range(40, 61)]
        progress(p, affected)
        rows = p.list('episode-context', memory=PEOPLE, limit=15)
        assert sorted(r['number'] for r in rows if r['needsReview']) == affected
        assert not p.list('episode-context', memory=LOG)
        assert p.call('check')['verified']


if __name__ == '__main__':
    for case in (sections, reasons, revisions, ensemble, seen_sections, rolling):
        with TemporaryDirectory() as folder:
            case(Path(folder).resolve())
        print(case.__name__, 'passed', flush=True)
