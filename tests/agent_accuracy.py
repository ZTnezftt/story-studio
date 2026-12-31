"""Selected-cut accuracy checks use only synthetic text and an isolated project."""
import json
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory

from agent_batch import populate
from agent_receipts import run
from docdb_common import ENV, STUDIO, Project, dump, read


def verify(tmp, compound=False):
    p = Project(tmp/'project')
    p.call('init', title='逐镜复核')
    blocks = [dict(key='a', kind='action', text='小林放下钥匙。'),
              dict(key='b', kind='dialogue', speaker='林秋', text='赵医生到了吗？'),
              dict(key='c', kind='action', text='屏幕显示赵医生的照片。')]
    scene = dict(key='s', location='北宅', time='日', setting='内景', cast=['林秋','值班员'], blocks=blocks)
    if compound:
        scene['location']='北宅客厅/校门口'
    ep = dict(key='e', title='来电', scenes=[scene])
    with p.lock('agent/test'):
        script = p.call('submit', mode='create', requestId='script',
                        product=dict(format='screenplay/1', title='复核', episodes=[ep]))
        eid = script['keys']['e']
        basis = p.call('checkout', target=eid)['basis']

        def cut(label, inferred=False):
            shots = [dict(key='m'+str(n), duration=3, size='近景', angle='平视',
                          move='固定', action=text, links=[dict(kind='source',target=blocks[n-1]['key'])],
                          audio=[dict(speaker='林秋',text='赵医生到了吗？')] if n==2 else [])
                     for n,text in enumerate(('小林放下钥匙。', '电话指示灯亮起。', '屏幕显示赵医生的照片。'),1)]
            if inferred:
                for shot in shots:
                    shot.pop('links')
            return p.call('submit', mode='create', requestId=label, basis=basis,
                          product=dict(format='storyboard/2', scenes=[dict(scene=scene['location'],shots=shots)]))['id']

        first, second = cut('first'), cut('second')

    def card(key, kind, name, **extra):
        return dict(key=key, kind=kind, name=name, visual='特点：清晰', evidence=[script['keys']['a']], **extra)

    cards = [card('hall','location','北宅客厅'), card('room','location','北宅主楼客厅'),
             card('lin','character','林秋', voice='音色：轻', aliases=['小林','小友']),
             card('coat','character','秋装造型', base='lin', reason='同人换装'),
             card('doctor','character','赵医生', voice='音色：低', aliases=['小友']),
             card('key','prop','门钥', aliases=['钥匙']),
             card('spare','prop','备用款',base='key',reason='备用同型号'),
             card('tagged','prop','挂牌款',base='spare',reason='使用后挂牌')]

    def assignment(board, correct):
        return dict(board=board, shots={
            'm1':dict(setting=['hall'], visible=['coat','key'] if correct else ['coat']),
            'm2':dict(setting=['room'], voice=['lin']) if correct else
                 dict(setting=['room'], visible=['lin','doctor']),
            'm3':dict(setting=['room'], screen=['doctor'])})

    def register(name, groups, elements):
        info = p.call('brief')
        path = tmp/'batch.json'
        dump(path, dict(requestId=name, at=info['through'], project=info['project'],
                        assignments=groups, elements=elements))
        req = p.asset('plan', '@'+str(path))
        with p.lock('agent/test'):
            p.save(req)

    def selection(board, label):
        path = tmp/label
        dump(path, p.request('export', format='zip', preview=True, episodeIndex=True,
                             boardByEpisode={eid:board}))
        return path

    def selected(path, *args):
        return p.asset(*args, '--selection-file', path)['data']

    info = p.call('brief')
    invalid = tmp/'invalid.json'
    invalid.write_text('{', encoding='utf-8')
    for arg, code, hint in [('{"private":"hidden-value"}','INVALID_REQUEST','@batch.json'),
                            (tmp/'absent.json','NOT_FOUND','找不到'),
                            (invalid,'INVALID_REQUEST','第 1 行'),
                            (tmp,'INVALID_REQUEST','无法读取')]:
        raw=run(p,'asset','plan',arg,fail=True,output='json')
        err=json.loads(raw)['error']
        assert err['code']==code and err['path']=='/file' and hint in err['message']
        assert 'Errno' not in raw and 'hidden-value' not in raw
    trial = dict(requestId='copied', at=info['through'], project=info['project'], board=first, elements=list(cards),
                 shots={k:dict(setting=['hall'],visible=['lin','doctor']) for k in ('m1','m2','m3')})
    path = tmp/'copied.json'
    dump(path,trial)
    # The same three creative decisions are independent of batching or prose.
    combined = p.asset('plan',path)
    def uses(req):
        return [e for e in req['edits'] if any(r['kind']=='of_shot' for r in e.get('refs',[]))]
    split = []
    for keys in [('m1','m2'),('m3',)]:
        dump(path,dict(trial,shots={k:trial['shots'][k] for k in keys}))
        split.extend(uses(p.asset('plan',path)))
    assert len(split)==3 and split==uses(combined)
    for k,row in trial['shots'].items():
        row['detail']=k+' 经核对两人均在背景'
    dump(path,trial)
    assert p.asset('plan','@'+str(path))['edits']
    group = dict(board=first, shots={'m2':dict(setting=['hall'], voice=['caller'])})
    batch = dict(requestId='voice', at=info['through'], project=info['project'],
                 assignments=[group], elements=[cards[0]])
    dump(path,batch)
    err=json.loads(run(p,'asset','plan',path,fail=True,output='json'))['error']
    assert err['path']=='/assignments/0/shots/m2/voice/0' and '同批 elements' in err['message']
    batch['elements'].append(card('caller','character','来电人',voice='音色：低'))
    dump(path,batch)
    edits = p.asset('plan',path)['edits']
    roles = [r['kind'] for edit in edits for r in edit.get('refs',[])]
    assert roles.count('voice')==1 and 'visible' not in roles
    trial['elements'][0]=dict(cards[0],evidence=['0'*24])
    dump(path,trial)
    err=json.loads(run(p,'asset','plan','@'+str(path),fail=True,output='json'))['error']
    assert err['code']=='INVALID_REFERENCE' and err['path']=='/elements/0/evidence/0'
    assert p.call('brief')['through']==info['through']
    initial_shot = p.asset('shot',1,1,'--board',first,'--for-plan')
    assert initial_shot['shots']==dict(m1={})
    register('art', [assignment(first, False), assignment(second, True)], cards)
    wrong, right = selection(first,'wrong.json'), selection(second,'right.json')
    if compound:
        audit = selected(right,'audit')
        assert audit['status']=='registered' and audit['accuracy']['counts']=={}
        return
    initial = p.call('brief')['through']
    audit = selected(wrong,'audit')
    assert audit['registrationStatus']=='registered' and audit['missingShotCount']==0
    assert audit['status']=='registered' and audit['locationCandidateCount']==0
    scan = selected(wrong, 'compare','--all')
    assert scan==audit['accuracy'] and scan['suspectShots']==1 and scan['checkedShots']==3, scan
    assert scan['ambiguousLabels']==[] and scan['findingCount']==1
    assert scan['counts']==dict(speakerWithoutVoice=1), scan
    clue, = scan['items']
    assert clue['board']==first and clue['asset']=='lin' and clue['no']==2
    lexical=selected(wrong,'compare','--all','--text')
    assert lexical['textCounts']==dict(pictureNameOnly=1,visibleNoName=2), lexical
    assert {item['asset'] for item in lexical['textItems']}=={'lin','doctor','key'}
    assert lexical['items']==scan['items']
    assert selected(right,'audit')['status']=='registered'
    assert selected(right,'compare','--all')['items']==[]
    assert selected(wrong,'compare','key','--text')['counts']['pictureNameOnly']==1
    assert selected(right,'compare','key','--summary')['counts']['visible']==1
    doctor=selected(right,'compare','doctor','--text','--summary')['counts']
    assert doctor['mention']==2 and doctor['screen']==1 and not doctor.get('visible') and not doctor.get('voice')
    lin=selected(right,'compare','lin','--text','--summary')['counts']
    assert lin['mention']==1 and lin['voice']==1 and not lin.get('visible')
    assert selected(right,'compare','钥匙','--literal')['counts']['picture']==1
    assert selected(wrong,'compare','--all','--episode',1,'--board',first)==scan
    assert 'items' not in selected(wrong,'audit','--summary')['accuracy']
    assert 'items' not in selected(wrong,'compare','--all','--summary')
    assert p.asset('compare','--all','--summary')['data']['checkedShots']==6
    side = tmp/'all.json'
    text = run(p,'asset','compare','--all','--selection-file',wrong,'--json-out',side)
    assert 'speakerWithoutVoice' in text and read(side)['data']==scan
    tags = run(p,'asset','audit','--selection-file',wrong)
    assert 'check1' in tags and 'speakerWithoutVoice' in tags and 'registered' in tags
    assert '发声与登记有差异' in tags and '--episode' in tags
    assert '未核画面和发声' in run(p,'asset','audit','--summary')
    assert 'reviewHint' not in run(p,'asset','audit','--selection-file',right)
    assert 'reviewHint' not in audit
    single = run(p,'asset','compare','key','--selection-file',wrong)
    assert 'matchScope' in single and 'picture' in single and 'selection' in single
    for opts in [(), ('--all','key'), ('--all','--literal'), ('--all','--board',second),
                 ('key','--board',second), ('--all','--episode','2')]:
        run(p,'asset','compare',*opts,'--selection-file',wrong,fail=True)
    altered = read(wrong)
    altered['data']['selection']['editHead']=altered['data']['editHead']='f'*64
    dump(tmp/'fork.json',altered)
    assert 'INPUT_CHANGED' in run(p,'asset','compare','--all','--selection-file',tmp/'fork.json',fail=True)
    assert p.call('brief')['through']==initial
    # Draft the repair from the saved inputs. Both evidence and version
    # preconditions must survive, with no guessed request ID or new evidence.
    assert p.asset('read','tagged','--for-plan')['elements'][0]['base']=='spare'
    prepared = p.asset('read','key','--for-plan')
    editable = prepared['elements'][0]
    assert editable['baseHash']==p.asset('read','key')['hash'] and editable['evidence']==[script['keys']['a']]
    assert not prepared['requestId'] and editable['aliases']==['钥匙']
    dump(tmp/'edit.json',prepared)
    assert 'requestId' in run(p,'asset','plan',tmp/'edit.json',fail=True)
    prepared['requestId']='new-card'
    editable['visual']='外观：两道划痕'
    dump(tmp/'edit.json',prepared)
    edit = p.asset('plan',tmp/'edit.json')
    assert len(edit['edits'])==1 and edit['edits'][0]['baseHash']==editable['baseHash']
    assert p.call('preview',**edit)['changes']==1
    run(p,'asset','read','key','--version','1','--for-plan',fail=True)
    run(p,'asset','shot','1','1','--board',first,'--expand','current','--for-plan',fail=True)
    fix = dict(board=first, shots={})
    for i in (1,2):
        spec = p.asset('shot',1,i,'--board',first,'--for-plan')
        assert spec['board']==first and spec['at']==initial and not spec['requestId']
        fix['shots'].update(spec['shots'])
    assert fix['shots']['m1']['visible']==['coat'] and fix['shots']['m1']['baseHash']
    fix['shots']['m1']['visible'].append('key')
    del fix['shots']['m2']['visible']
    fix['shots']['m2']['voice']=['lin']
    assert p.call('brief')['through']==initial
    register('fix',[fix],[])
    assert selected(selection(first,'fixed.json'),'audit')['status']=='registered'
    assert selected(wrong,'audit')==audit
    historical = selected(wrong,'uses','--batch','[{"name":"lin","role":"visible"},{"name":"key"}]')
    assert historical == [dict(selected(wrong,'uses','lin','--role','visible'),role='visible'),
                          dict(selected(wrong,'uses','key'),role=None)]
    assert selected(wrong,'compare','--all')==scan
    assert '项目或读取位置变化' in run(p,'asset','plan',tmp/'edit.json',fail=True)
    with p.lock('agent/editor'):
        p.save(edit)
    assert '已有变化' in run(p,'asset','shot','1','1','--board',first,'--for-plan',fail=True)
    # A changed grandparent must also block a derived card's editable template.
    for key in ('spare', 'tagged'):
        assert p.asset('show',key)['data']['review']
        assert '引用已有变化' in run(p,'asset','read',key,'--for-plan',fail=True)
    # At this later cut a card exists for a silent cast entry. Its name is
    # absent from the whole scene, so there is one gap, not three.
    info=p.call('brief')
    dump(tmp/'extra.json',dict(at=info['through'], project=info['project'],requestId='extra',
         elements=[card('staff','character','值班员',voice='音色：低'),
                   card('one','prop','旧照片',aliases=['照片']),card('two','prop','新照片',aliases=['照片'])]))
    with p.lock('agent/editor'):
        p.save(p.asset('plan',tmp/'extra.json'))
    detected = selected(selection(first,'extra-selection.json'),'audit')['accuracy']
    assert detected['castGapCount']==1 and detected['castGaps'][0]['asset']=='staff', detected
    assert detected['castGaps'][0]['scene']=='s' and detected['ambiguousLabels']==['照片']
    assert selected(wrong,'compare','--all')==scan
    # Even the first assignment on a new cut needs a current script.
    with p.lock('agent/editor'):
        blank = cut('blank')
        suggested = cut('suggested', inferred=True)
        sid = script['keys']['s']
        src = p.call('read',target=sid)
        p.save(dict(requestId='scene-change',mode='edit',edits=[dict(target=sid,
                    base=src['object']['version'],baseHash=src['hash'],set={'location':'南宅'})]))
    guessed = p.asset('shot',1,1,'--board',suggested)['data']
    assert guessed['sourceSuggestions'] and not guessed['sourceChanges']
    assert p.asset('shot',1,1,'--board',suggested,'--for-plan')['shots']=={'m1':{}}
    linked = p.asset('shot',1,1,'--board',blank)['data']
    assert linked['sourceChanges'] and linked['picture']['sourceScenes']==['s']
    assert '已有变化' in run(p,'asset','shot','1','1','--board',blank,'--for-plan',fail=True)
    assert selected(wrong,'compare','--all')==scan
    assert p.call('check')['verified']


def check_samples(tmp):
    p = Project(tmp/'sample-limit')
    with subprocess.Popen([STUDIO,p.path], env=ENV, text=True, stdin=subprocess.PIPE,
                          stdout=subprocess.PIPE) as proc:
        groups, picks, script = populate(proc, episode_count=2, shot_count=13)
        proc.stdin.close()
        assert proc.wait(timeout=30)==0
    for group in groups:
        for shot in group['shots'].values():
            shot['visible'] = ['key']
            shot['voice'] = ['speaker']
    info=p.call('brief')
    cards=[dict(key=key, kind=kind, name=name, visual='外观：清晰', evidence=[script['keys']['a1']])
           for key,kind,name in [('room','location','门厅'),('key','prop','钥匙')]]
    cards.append(dict(key='speaker',kind='character',name='甲',voice='轻',origin='original'))
    dump(tmp/'many.json', dict(at=info['through'], project=info['project'], requestId='many',
                               elements=cards, assignments=groups))
    with p.lock('agent/editor'):
        p.save(p.asset('plan','@'+str(tmp/'many.json')))
    preview=tmp/'frozen.json'
    dump(preview,p.request('export',format='zip',preview=True,episodeIndex=True,boardByEpisode=picks))
    scope=['--selection-file',preview]
    sample=p.asset('audit',*scope)['data']['accuracy']
    assert sample['counts']=={'voiceWithoutSpeaker':24}
    assert sample['findingCount']==24 and len(sample['items'])==8 and sample['omittedFindings']==16
    full=tmp/'full.json'
    tag=run(p,'asset','compare','--all',*scope,'--json-out',full)
    assert 'omittedFindings: 4' in tag and '--json-out' in tag, tag[:300]
    result=read(full)['data']
    assert len(result['items'])==result['suspectShots']==24 and result['omittedFindings']==0
    assert result['items'][:8]==sample['items'] and result['checkedShots']==26
    assert {x['board'] for x in result['items']}==set(picks.values())
    assert p.asset('compare','--all','--summary')['data']['suspectShots']==36


if __name__=='__main__':
    with TemporaryDirectory() as folder:
        verify(Path(folder))
        check_samples(Path(folder))
    with TemporaryDirectory() as folder:
        verify(Path(folder),compound=True)
    print('Selected-cut accuracy, speaker, mention, variant, screen and historical checks OK')
