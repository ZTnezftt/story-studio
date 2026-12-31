"""Changes of wording and revisions must not silently alter selected artwork."""
from pathlib import Path
import sys
from tempfile import TemporaryDirectory

from agent_receipts import run
from docdb_common import PREPARE, Project, dump

sys.path.insert(0, str(PREPARE.parent))
import rebind


def exercise(root):
    p = Project(root / 'assets')
    p.call('init', title='不同的判断依据')

    def batch(label, **spec):
        brief = p.call('brief')
        path = root / (label+'.json')
        dump(path, dict(requestId=label, project=brief['project'], at=brief['through'], **spec))
        return path

    def select(label, which):
        path = root / (label+'.json')
        dump(path, p.request('export', format='zip', preview=True, episodeIndex=True,
                            boardByEpisode={episode:which}))
        return path

    def inspect(label):
        return p.asset('audit','--selection-file',select(label,board))['data']

    def change_card(name, label, **fields):
        current = p.asset('read', name)
        e = dict(current['data'], baseHash=current['hash'], evidence=[
            r['target'] for r in current['refs'] if r['kind']=='evidence'])
        e.update(fields)
        p.save(p.asset('plan', batch(label, elements=[e])))

    with p.lock('agent/check'):
        # No text/board yet. Do not require invented appearances or voices.
        cards = [dict(key='caller', name='来电者', kind='character', voice='轻', origin='commission'),
                 dict(key='silent', name='阿宁', kind='character', visual='蓝衣', origin='original'),
                 dict(key='bag', name='封口袋', kind='prop', visual='有一条拉链', origin='original'),
                 dict(key='room', name='北宅东客厅',kind='location',visual='木地板',origin='original'),
                 dict(key='other',name='北宅西客厅',kind='location',visual='水泥地',origin='original')]
        path = batch('cards', elements=cards)
        req = p.asset('plan',path)
        p.save(dict(mode='edit',requestId='unrelated',edits=[
            dict(target='workspace/交接.md',base=0,set=dict(text='周三交付'))]))
        assert p.asset('plan',path)==req
        p.save(req)
        assert p.asset('audit')['data']['issues']==[]
        assert '读取位置变化' in run(p,'asset','plan',path,fail=True)
        assert '只有角色' in run(p,'asset','plan',batch('bad',elements=[
            dict(cards[2], voice='咔嗒')]),fail=True)
        assert '至少填写' in run(p,'asset','plan',batch('blank',elements=[
            dict(key='empty',kind='character',name='空',origin='original')]),fail=True)
        assert 'origin' in run(p,'asset','plan',batch('unauthorized',elements=[
            dict(key='fake',kind='prop',name='书',visual='薄',origin='workspace/交接.md')]),fail=True)
        scene = dict(key='s',location='北宅',time='日',setting='内',cast=['阿宁'],
                     blocks=[dict(key='b',kind='action',text='阿宁在听。')])
        script = p.call('submit',mode='create',requestId='script',product=dict(
            format='screenplay/1',title='静默',episodes=[dict(key='e',title='门口',scenes=[scene])]))
        episode = script['keys']['e']
        basis = p.call('checkout',target=episode)['basis']

        def cut(label, shots):
            return p.call('submit',mode='create',requestId=label,basis=basis,product=dict(
                format='storyboard/2', scenes=[dict(scene='北宅 日/内',shots=shots)]))

        empty = cut('empty',[])['id']
        zero = p.asset('audit','--selection-file',select('zero',empty))['data']
        assert zero['status']=='noShots' and zero['emptyBoards']==[empty]
        assert zero['emptySceneCount']==zero['coverage'][0]['emptySceneCount']==1
        shots = [dict(key='m1',action='全黑。',duration=2,audio=[dict(speaker='来电者',text='到门口了。')]),
                 dict(key='m2',action='分屏，两边都有袋子。',duration=3),
                 dict(key='m3',action='屏幕上显示阿宁的照片。',duration=3)]
        for n in range(4,12):
            shots.append(dict(key='m'+str(n),duration=2,action='她握着袋子。'))
        cut_info = cut('cut',shots)
        board = cut_info['id']
        main = cut_info['keys']['m1']
        rows = dict(m1=dict(setting=[],voice=['caller']),m2=dict(setting=['room','other'],visible=['bag']),
                    m3=dict(setting=['room'],screen=['silent']))
        for shot in shots[3:]:
            rows[shot['key']]=dict(setting=['room'],visible=['bag','blue'])
        elements = [dict(key='blue',base='silent',kind='character',name='蓝装',visual='蓝外套',
                         evidence=[script['id']], reason='这场换装'),
                    dict(cards[3],baseHash=p.asset('read','room')['hash'],evidence=[main])]
        p.save(p.asset('plan',batch('bind',elements=elements,board=board,shots=rows)))
        selected = select('original',board)
        frozen = p.asset('audit','--selection-file',selected)['data']
        assert frozen['status']=='registered' and frozen['mapped']==len(shots)
        assert frozen['locationCandidateCount']==0 and frozen['accuracy']['findingCount']==0
        assert not p.asset('shot',1,1,'--board',board,'--for-plan')['shots']['m1']['setting']
        scope = ['--selection-file',selected]
        counts = p.asset('compare','--all','--text',*scope)['data']['textCounts']
        assert counts=={'visibleNoName':17},counts
        assert 'pictureNameOnly' not in p.asset('compare','silent','--text',*scope)['data']['counts']
        change_card('bag','alias',aliases=['袋子'])
        aliases = inspect('aliases')
        assert aliases['referenceOnlyShotCount']==9 and aliases['totalReviewShotCount']==0
        assert all(s['impacts']==['aliases'] for s in aliases['referenceOnlyShots'])
        assert p.asset('compare','--all','--text','--board',board)['data']['textCounts']=={'visibleNoName':8}
        assert p.asset('compare','--all','--text',*scope)['data']['textCounts']==counts
        assert next(c for c in p.asset('shot',1,2,'--board',board)['data']['assets'] if c['key']=='bag')['used']==1
        change_card('silent','voice',voice='沙哑')
        assert inspect('silent')['totalReviewShotCount']==0
        p.save(dict(mode='edit',requestId='words',edits=[
            p.edit(main,dict(audio=[dict(speaker='来电者',text='到楼下了。')]))]))
        changed = inspect('words')
        assert changed['status']=='registered' and changed['evidenceChangeCount']==1,changed
        assert changed['referenceOnlyShotCount']==11 and changed['totalReviewShotCount']==0
        assert all('audioText' in row['impacts'] for row in changed['referenceOnlyShots'])
        assert p.asset('audit','--selection-file',selected)['data']==frozen
        p.save(dict(mode='edit',requestId='speaker',edits=[
            p.edit(main,dict(audio=[dict(speaker='阿宁',text='到楼下了。')]))]))
        speaker = inspect('speaker')
        assert speaker['reviewShots'][0]['speakerChange']['after']==['阿宁']
        assert speaker['accuracy']['counts']==dict(voiceWithoutSpeaker=1,speakerWithoutVoice=1)
        assert speaker['status']=='needsReview' and speaker['totalReviewShotCount']==1,speaker
        assert not p.asset('show','room')['data']['review']
        assert p.asset('show','room')['data']['referenceChanged']
        change_card('silent','appearance',visual='白衣')
        assert inspect('appearance')['totalReviewShotCount']==10
        assert p.asset('audit','--selection-file',selected)['data']==frozen
        assert p.call('check')['verified']


def aliases(root):
    # Compare the same 121 shots with/without a user-confirmed abbreviation.
    # Deliberately keep the generic word 车 unmatched. Two different cars
    # share it and a second voice has the same nickname as a registered one.
    p=Project(root / 'aliases')
    p.call('init',title='同名与简称')
    with p.lock('agent/aliases'):
        def install(label, elements, **kw):
            head=p.call('brief')
            path=root/(label+'.json')
            dump(path,dict(project=head['project'],at=head['through'],requestId=label,elements=elements,**kw))
            return p.save(p.asset('plan',path))

        def preview(label):
            path=root/(label+'.json')
            dump(path,p.request('export',format='zip',preview=True,episodeIndex=True))
            return path

        def scan(path,*extra):
            return p.asset('compare','--all','--selection-file',path,*extra)['data']

        script=p.call('submit',mode='create',requestId='script',product=dict(
            format='screenplay/1',title='钥匙',episodes=[dict(key='e',scenes=[
                dict(key='s',blocks=[dict(key='b',kind='dialogue',speaker='阿林',text='上车。')])])]))
        shots=[dict(key=f'm{i}',action='宾利停在院外。' if i<121 else '车停在院外。',duration=1)
               for i in range(1,122)]
        shots[0]['audio']=[dict(speaker='阿林',text='上车。')]
        shots[1]['audio']=[dict(speaker='阿林（姐姐）',text='我在等你。')]
        cut=p.call('submit',mode='create',requestId='board',basis=p.call('checkout',target=script['keys']['e'])['basis'],
                   product=dict(format='storyboard/2',scenes=[dict(scene='院外',shots=shots),dict(scene='待补场',shots=[])]))
        rows={s['key']:dict(setting=[],visible=['car']) for s in shots}
        rows['m1']['voice']=['lin']
        rows['m2']['voice']=['sister']
        car=dict(key='car',kind='prop',name='黑色宾利',visual='黑漆',evidence=[script['id']])
        install('register',[car,
                dict(key='taxi',kind='prop',name='白色出租车',visual='白漆',origin='original'),
                dict(key='lin',kind='character',name='林秋',aliases=['阿林'],voice='轻',origin='original'),
                dict(key='sister',kind='character',name='阿林（姐姐）',voice='沉',origin='original')],
                board=cut['id'],shots=rows)
        original=preview('before')
        assert scan(original,'--text')['textCounts']==dict(visibleNoName=121)
        assert p.asset('show','car')['data']['evidence'][0]['excerpt']=='钥匙'
        install('clarify',[dict(car,baseHash=p.asset('read','car')['hash'],aliases=['宾利']),
                dict(key='visitor',kind='character',name='林冬',aliases=['阿林'],voice='哑',origin='original')])
        revised=preview('after')
        report=scan(revised,'--text')
        assert report['ambiguousLabels']==['阿林'] and not report['items'],report
        assert report['textCounts']==dict(visibleNoName=1)
        last,=report['textItems']
        assert last['no']==121 and last['asset']=='car'
        assert scan(original)['findingCount']==0
        assert scan(original,'--text')['textCounts']==dict(visibleNoName=121)
        assert scan(revised)['findingCount']==0
        for name in ('lin','visitor','sister'):
            counts=p.asset('compare',name,'--selection-file',revised)['data']['counts']
            assert not {'voiceWithoutSpeaker','speakerWithoutVoice'}.intersection(counts),counts
        audit=p.asset('audit','--selection-file',revised)['data']
        assert audit['status']=='registered' and audit['referenceOnlyShotCount']==121
        assert audit['emptySceneCount']==audit['coverage'][0]['emptySceneCount']==1
        assert audit['totalReviewShotCount']==0 and audit['accuracy']['findingCount']==0
        assert p.call('check')['verified']

def review_scope(root):
    """Two episodes, 17 shots. Track one cue, shared evidence, then two aliases."""
    p=Project(root/'scope')
    p.call('init',title='分开核对来源和实际选用')
    def board_check(name):
        path=root/(name+'.json')
        dump(path,p.request('export',format='zip',preview=True,episodeIndex=True))
        return path, p.asset('audit','--selection-file',path)['data']

    def plan(rid,cards,**extra):
        head=p.call('brief')
        path=root/(rid+'.json')
        dump(path,dict(project=head['project'],at=head['through'],requestId=rid,elements=cards,**extra))
        return p.asset('plan',path)

    with p.lock('agent/control'):
        old,new='签收时间是八点十七分。','签收时间是八点二十七分。'
        episodes=[dict(key=f'e{n}',scenes=[dict(key=f's{n}',location='办公室',blocks=[
            dict(key=f'b{n}',kind='dialogue',speaker='甲',text=old)])]) for n in (1,2)]
        script=p.call('submit',mode='create',requestId='script',product=dict(
                      format='screenplay/1',title='核实',episodes=episodes))
        groups=[]
        for n,size in ((1,9),(2,8)):
            ep=script['keys'][f'e{n}']
            shots=[dict(key=f'm{i}',action='袋子与手机放在桌上。' if i<8 else '灯光柔和。',duration=2)
                   for i in range(1,size+1)]
            shots[3].update(audio=[dict(speaker='甲',text=old)],links=[dict(kind='audio',target=f'b{n}',cue=0)])
            cut=p.call('submit',mode='create',requestId=f'board{n}',basis=p.call('checkout',target=ep)['basis'],
                product=dict(format='storyboard/2',scenes=[dict(scene='办公室',shots=shots)]))
            rows={f'm{i}':dict(setting=['hall' if n==1 else 'office'],
                               visible=['bag','phone'] if i<8 else []) for i in range(1,size+1)}
            rows['m4']['voice']=['speaker']
            groups.append(dict(board=cut['id'],shots=rows))
        evidence=cut['keys']['m4']
        cards=[dict(key='hall',name='门厅',kind='location',visual='白墙',origin='original'),
               dict(key='office',name='办公室',kind='location',visual='木桌',evidence=[evidence]),
               dict(key='bag',name='密封档案袋',kind='prop',visual='黄纸',origin='original'),
               dict(key='phone',name='黑色电话',kind='prop',visual='镜面',origin='original'),
               dict(key='speaker',name='甲',kind='character',voice='轻',origin='original')]
        p.save(plan('register',cards,assignments=groups))
        initial, fixed=board_check('baseline')
        assert fixed['mapped']==17 and fixed['status']=='registered'
        before=root/'scope-before.zip'
        p.call('export',selectionFile=str(initial),output=str(before))
        p.save(dict(mode='edit',requestId='word',edits=[p.edit(script['keys']['b2'],dict(text=new))]))
        assert board_check('source')[1]['totalReviewShotCount']==1
        revised=list(shots)
        revised[3]=dict(shots[3],audio=[dict(speaker='甲',text=new)])
        req=rebind.request(p.request,p.request('checkout',target=ep),p.request('checkout',target=cut['id']),
                           revised,'audio')
        assert req['edits'][0]['set'].get('links')==shots[3]['links'],req['edits']
        req['confirm']=True
        proof=p.save(req)
        assert proof['updatedShots']==[evidence], proof
        assert p.call('checkout',target=cut['id'])['product']['scenes'][0]['shots']==revised
        chosen, after=board_check('after-cue')
        assert after['status']=='registered' and after['totalReviewShotCount']==0,after
        assert after['evidenceChangeCount']==1 and after['referenceOnlyShotCount']==8
        assert {s['episode'] for s in after['referenceOnlyShots']}=={2}
        assert all('audioText' in s['impacts'] for s in after['referenceOnlyShots'])
        assert p.asset('shot',2,4)['data']['usedShotVersion']==1
        assert p.asset('audit','--summary')['data']['totalReviewShotCount']==0
        rows=[]
        for key, alias in (('bag','袋子'),('phone','手机')):
            card=p.asset('read',key,'--for-plan')['elements'][0]
            rows.append(dict(card,aliases=[alias]))
        alias=plan('alias-only',rows)
        assert len(alias['edits'])==2
        p.save(alias)
        alias_file,changed=board_check('scope-aliases')
        assert changed['status']=='registered' and changed['totalReviewShotCount']==0
        assert sum('aliases' in s['impacts'] for s in changed['referenceOnlyShots'])==14
        assert p.asset('audit','--selection-file',initial)['data']==fixed
        assert p.asset('audit','--selection-file',chosen)['data']==after
        replay=root/'scope-replay.zip'
        p.call('export',selectionFile=str(initial),output=str(replay))
        assert replay.read_bytes()==before.read_bytes()
        latest, prior=root/'scope-after.zip',root/'scope-prior.zip'
        p.call('export',selectionFile=str(alias_file),output=str(latest))
        p.call('export',selectionFile=str(chosen),output=str(prior))
        assert latest.read_bytes()==prior.read_bytes() and prior.read_bytes()!=before.read_bytes()
        card=p.asset('read','bag','--for-plan')['elements'][0]
        p.save(plan('visual',[dict(card,visual='红布')]))
        visual=board_check('visual-changed')[1]
        assert visual['totalReviewShotCount']==14
        assert len({s['id'] for s in visual['reviewShots']})==14
        assert all('visual' in s['impacts'] for s in visual['reviewShots'])
        # Removing a cue link is a source change for this shot. A shared
        # location's background does not acquire 8 visual changes.
        p.save(dict(requestId='relink',mode='edit',edits=[p.edit(evidence,dict(links=None))]))
        relink=board_check('relink-check')[1]
        assert relink['totalReviewShotCount']==14
        affected,=[r for r in relink['reviewShots'] if r['id']==evidence]
        assert 'source' in affected['reasons'] and 'audioLinks' in affected['impacts']
        assert all('picture' not in r['impacts'] for r in relink['reviewShots'])
        # A real removal of the shared evidence link must reach every user,
        # including the one shot with no other pending production change.
        office=p.asset('show','office')['data']
        assert [item['id'] for item in office['evidence']]==[evidence]
        p.save(plan('drop-link',[dict(office['data'],key='office',baseHash=office['hash'],origin='commission')]))
        removed=board_check('removed')[1]
        assert removed['totalReviewShotCount']==15
        impacted=[s for s in removed['reviewShots'] if 'source' in s['impacts']]
        assert len(impacted)==8 and {s['episode'] for s in impacted}=={2}
        assert p.asset('audit','--selection-file',chosen)['data']==after
        assert p.call('check')['verified']

if __name__=='__main__':
    with TemporaryDirectory() as folder:
        exercise(Path(folder))
        aliases(Path(folder))
        review_scope(Path(folder))
    print('OK: preview history, empty/parallel settings, direct and inherited effects, text contrasts')
