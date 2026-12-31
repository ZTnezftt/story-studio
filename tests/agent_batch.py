"""A disposable season spanning multiple catalog pages, with two cuts of episode two."""
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
from time import monotonic

from docdb_common import ENV, STUDIO, Project, cmd, dump


def populate(stream, episode_count=60, shot_count=15):
    token = None
    def call(op, **params):
        if token:
            params['session'] = token
        stream.stdin.write(json.dumps(dict(op=op, **params),ensure_ascii=False)+'\n')
        stream.stdin.flush()
        result = json.loads(stream.stdout.readline())
        assert result['ok'], (op,result.get('error'))
        return result['data']

    call('init',title='整季登记验证')
    token = call('lock',actor='agent/verify',ttl=900)['session']
    episodes = []
    for i in range(1,episode_count+1):
        scene = dict(key=f's{i}',location='门厅',time='日',setting='内景',cast=['甲'],blocks=[
            dict(key=f'a{i}',kind='action',text='乙拿走钥匙。'),
            dict(key=f'b{i}',kind='dialogue',text='你回来啦。',speaker='甲')])
        episodes.append(dict(key=f'e{i}',title=f'第{i}集',scenes=[scene]))
    product = dict(format='screenplay/1',title='核对',episodes=episodes)
    script = call('submit',mode='create',requestId='script',product=product)
    groups = []
    picks = {}
    for i in [*range(1,episode_count+1),2]:
        ep = script['keys'][f'e{i}']
        basis = call('checkout',target=ep)['basis']
        other = len(groups)==episode_count
        shots = [dict(key=f'm{j}',duration=2.222 if other else 2,size='中景',
                      angle='平视',move='固定',action='乙握着钥匙。' if j==1 else '空门厅',
                      links=[dict(kind='source',target=f'a{i}')],audio=[dict(speaker='甲',text='你回来啦。')] if j==2 else [])
                 for j in range(1,shot_count+1)]
        board = call('submit',mode='create',requestId=f'board-{len(groups)}',basis=basis,
                     product=dict(format='storyboard/2',scenes=[dict(scene='门厅',shots=shots)]))
        picks[ep] = board['id']
        use = {s['key']:dict(setting=['room']) for s in shots}
        use['m1']['visible'] = ['key']
        groups.append(dict(board=board['id'],shots=use))
    call('unlock')
    return groups, picks, script


def verify(root):
    p = Project(root/'project')
    with subprocess.Popen([STUDIO,p.path],env=ENV,text=True,stdin=subprocess.PIPE,stdout=subprocess.PIPE) as stream:
        groups,picks,script = populate(stream)
        stream.stdin.close()
        assert stream.wait(timeout=30)==0
    assert p.call('search',kind='block',duplicates=True)['items'][0]['count']==60
    p.request('export',preview=True,episodeIndex=True,error='AMBIGUOUS')
    basis = p.call('brief')
    def card(key,kind,name):
        row = dict(key=key,kind=kind,name=name,visual='特点：测试',evidence=[script['keys']['a1']])
        if kind=='character':
            row['voice']='音色：清亮'
        return row
    batch = dict(project=basis['project'],at=basis['through'],requestId='season',assignments=groups,
                 elements=[card('room','location','门厅'),card('key','prop','钥匙'),card('person','character','乙')])
    dump(root/'batch.json',batch)
    start = monotonic()
    request = cmd(STUDIO,p.path,'asset','plan','@'+str(root/'batch.json'))
    assert len(request['edits'])==920
    with p.lock('agent/verify'):
        preview = p.call('preview',**request)
        assert preview['changes']==920
        data = p.call('submit',**request)
        assert len(data['written'])==920 and p.call('submit',**request)==data
    elapsed = monotonic()-start
    assert p.call('brief')['through']==basis['through']+1
    uses = p.asset('uses','key','--episodes')['data']
    agent = subprocess.check_output([STUDIO,p.path,'asset','uses','key','--episodes','--format','agent',
                                     '--json-out',root/'uses.json'],text=True,env=ENV,timeout=60)
    assert 'episodeId' in agent and len(agent.splitlines())>=60 and json.loads((root/'uses.json').read_text())['data']==uses
    batch = p.asset('uses','--batch','[{"name":"key"},{"name":"room","role":"setting"}]','--episodes')['data']
    assert batch[0]==dict(uses,role=None) and batch[1]['count']==915
    assert uses['count']==61 and uses['episodeCount']==60 and uses['episodes'][1]['boards']==2
    audit = p.asset('audit','--summary')['data']
    assert audit['boardCount']==61 and audit['missingShotCount']==0 and audit['mapped']==915
    checks = p.asset('compare','person','--text','--board',groups[-1]['board'])['data']
    assert checks['counts']['actionNameOutsideCast']==15 and checks['counts']['pictureNameOnly']==1
    assert 'actionNameOutsideCast' in checks['truncated'] and len(checks['examples']['actionNameOutsideCast'])==8
    season = p.asset('compare','key','--summary')['data']
    assert season['counts']['picture']==season['counts']['visible']==61 and season['counts']['shots']==915
    frozen = p.call('export',format='zip',preview=True,episodeIndex=True,boardByEpisode=picks)
    assert frozen['episodeIndex'][1]['board']==groups[-1]['board']
    assert frozen['episodeIndex'][1]['durationMs']==15*2222 and frozen['shots']==900
    assert sum(row['durationMs'] for row in frozen['episodeIndex'])==frozen['durationMs']
    assert p.call('check')['verified']
    print('60 episodes, 61 boards, 915 registrations in one save, 900 selected shots,',
          round(elapsed,2),'seconds for local plan, preview, submit and receipt replay')


if __name__=='__main__':
    with TemporaryDirectory(prefix='studio-batch-') as directory:
        verify(Path(directory))
