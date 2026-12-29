"""Run with python3 -B tests/asset_extraction.py after building bin/studio."""
import json
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT/'bin/studio'
SCRIPT = ROOT/'.agents/skills/asset-extraction/scripts/assets.py'
env = {k:v for k,v in os.environ.items() if k not in ('STUDIO_SESSION','STUDIO_TOKEN')}


def studio(op, error=None, **data):
    proc = subprocess.run([CLI,project,op,json.dumps(data)],env=env,capture_output=True,timeout=30)
    result = json.loads(proc.stdout)
    if error:
        assert not result['ok'] and result['error']['code']==error, result.get('error')
        return
    assert proc.returncode==0 and result['ok'],result.get('error')
    return result['data']


def helper(*args, error=None):
    p = subprocess.run([sys.executable,'-B',SCRIPT,project,*map(str,args)],env=env,
                       timeout=30,capture_output=True)
    if error:
        assert p.returncode and error in p.stderr.decode(),p.stderr.decode()
        return
    assert p.returncode==0,p.stderr.decode()
    res = json.loads(p.stdout)
    return res if args[0]=='plan' else res['data']


def lock(actor):
    env['STUDIO_SESSION']=studio('lock',actor=actor)['session']


def unlock():
    studio('unlock')
    env.pop('STUDIO_SESSION')


def write(payload):
    studio('preview',**payload)
    return studio('submit',**payload)


def run():
    info=json.loads(subprocess.check_output([CLI,project,'demo'],env=env))['data']
    b=info['board']
    shots=studio('catalog',parent=b)['items']
    def card(k,name,kind,**kw):
        return dict(key=k,name=name,kind=kind,description=name,evidence=[shots[0]['id']],**kw)
    cards=[card('room','值班室','location'),card('box','工具箱','prop',aliases=['箱子']),
           card('opened','工具箱·打开','prop',base='box',reason='开盖后复用同一处划痕。')]
    spec=dict(board=b,requestId='extract-1',elements=cards,
              shots={'m1':{'setting':['room'],'visible':['box']},
                     'm2':{'setting':['room'],'visible':['opened']}})
    def plan(error=None,refresh=True):
        if refresh:
            br=studio('brief')
            spec.update(at=br['through'],project=br['project'])
        path=project.parent/'draft.json'
        path.write_text(json.dumps(spec,ensure_ascii=False))
        return helper('plan',path,error=error)
    assert helper('shot',1,1)['linked'] is False
    lock('agent/test')
    for value in (None,[],['room','room']):
        if value is None:
            del spec['shots']['m1']['setting']
        else:
            spec['shots']['m1']['setting']=value
        plan('第 1 集第 1 镜 m1 的 setting')
    spec['shots']['m1']['setting']=['room']
    for value in ('','   ',42):
        spec['shots']['m1']['detail']=value
        plan('m1 的 detail')
    del spec['shots']['m1']['detail']
    for aliases in (['A','A'], [' '], '名称'):
        cards[1]['aliases']=aliases
        plan('box 的 aliases')
    cards[1]['aliases']=['箱子']
    spec['shots']['m1']['visible']=['unknown']
    plan('资产不存在')
    spec['shots']['m1']['visible']=['room']
    plan('类型不匹配')
    spec['shots']['m1']['visible']=['box']
    cards[1]['base']='opened'
    plan('循环依赖')
    del cards[1]['base']
    cards[2]['reason']=''
    plan('需要理由')
    cards[2]['reason']='保持工具箱开口位置'
    cards[2]['base']='room'
    plan('须与来源同类')
    cards[2]['base']='box'
    cards[2]['references']=[dict(asset='none',role='内容物')]
    plan('缺少被引用资产')
    cards[2].pop('references')
    req=plan()
    write(req)
    assert 'reason' not in helper('show','opened')['data']
    assert not helper('why','box')['reasons']
    assert '保持工具箱开口位置' in helper('why','opened')['reasons'][0]['text']
    note=studio('read',target='workspace/assets/derivations/opened-v1.md')['object']
    assert '保持工具箱开口位置' in note['fields']['text'] and note['refs'][0]['version']==1
    old=studio('brief')['through']
    studio('submit',**req)
    assert old==studio('brief')['through']
    plan('读取位置变化',False)
    assert not plan()['edits']
    assert helper('uses','箱子')['count']==2 and helper('uses','box','--exact')['count']==1
    for ep in (0,-1):
        helper('uses','box','--episode',ep,error='正整数')
        helper('shot',ep,1,error='正整数')
    helper('uses','box','--episode',99,error='没有第 99 集')
    helper('shot',1,99,error='1 到 8')
    helper('shot',1,1,'--board','missing',error='--board')
    assert helper('uses','box','--episode',1,'--role','screen')['count']==0
    assert helper('find','BOX')[0]['key']=='box'
    assert helper('show','box')['variants'][0]['key']=='opened'
    assert helper('audit')['coverage'][0]['missing']==list(range(3,9))
    assert helper('shot',1,1)['shotId']==shots[0]['id']
    before=studio('catalog',target=b)['items'][0]
    order=[s['id']for s in shots]
    order[0],order[1]=order[1],order[0]
    write(dict(requestId='swap',mode='edit',edits=[dict(target=b,order=order,
          base=before['version'],baseHash=before['hash'])]))
    assert helper('shot',1,2)['shotId']==shots[0]['id']
    assert helper('uses','box','--exact','--summary')['groups'][0]['shots']==[2]
    assert helper('shot',1,2)['assets'][1]['key']=='box'
    box=helper('show','box')
    unlock()
    lock('human/ui')
    write(dict(requestId='revision',mode='edit',edits=[dict(target=box['id'],base=1,
          baseHash=box['hash'],set=dict(data=dict(box['data'],description='人工修订')))]))
    unlock()
    lock('agent/next')
    audit=helper('audit')
    assert len(audit['changes'])==2
    assert audit['directBindingShotCount']==audit['reviewShotCount']==1
    assert audit['totalReviewShotCount']==2 and audit['sourceChangedShotCount']==0
    assert {x['key']:x['reasons'] for x in audit['reviewShots']}=={'m1':['binding'],'m2':['dependency']}
    located=studio('impact',collection='assets',locate=True)['items']
    places=[x['location'] for x in located if 'location' in x]
    assert len(places)==1 and places[0]['shotNumber']==2 and places[0]['shot']==shots[0]['id']
    groups=studio('impact',groupBy='episode',collection='assets')['items']
    assert len(groups)==1 and groups[0]['assets']==groups[0]['shotCount']==1
    assert helper('shot',1,2)['assets'][1]['current']==2
    assert helper('shot',1,2)['assets'][1]['used']==1
    assert all(s['review'] for s in helper('uses','箱子')['groups'][0]['shots'])
    plan('baseHash')
    studio('submit',error='PROTECTED',mode='edit',requestId='overwrite',edits=[
        dict(target=box['id'],base=2,baseHash=helper('show','box')['hash'],set=dict(data=box['data']))])
    assert helper('show','box')['data']['description']=='人工修订'
    assert studio('read',target=box['id'],version=1)['object']['fields']['data']==box['data']
    draft = [
        card('night','工作室夜景','location',base='equipped',reason='保留已确定的工作台位置。'),
        card('equipped','布置完成','location',base='room',reason='固定工作台布局。',
             references=[dict(asset='opened',role='桌面陈设',note='靠窗')])]
    spec.update(elements=draft,shots={'m3':{'setting':['night']}},
                requestId='nested')
    write(plan())
    assert not plan()['edits']
    assert helper('show','night')['depth']==2
    assert helper('show','opened')['referencedBy']==['equipped']
    assert helper('uses','box')['count']==2
    related=helper('uses','box','--related')
    assert related['count']==3
    assert len(related['groups'][0]['shots'][-1]['via']['night'])==3
    assert helper('audit')['review']==['equipped','night','opened']
    assert helper('audit')['totalReviewShotCount']==3
    assert not helper('audit')['unused']
    live=helper('shot',1,3,'--expand','current')['expansion']['nodes']
    frozen=helper('shot',1,3,'--expand','recorded')['expansion']['nodes']
    def box_node(nodes):
        return next(n for n in nodes if n['key']=='box')
    assert box_node(live)['description']=='人工修订' and box_node(frozen)['version']==1
    assert frozen==helper('resolve','night','--version','1')['nodes']
    assert any(n.get('references',[{}])[0].get('note')=='靠窗' for n in live)
    room=helper('show','room')
    spec.pop('shots')
    spec.update(elements=[card('room','工作室','location',baseHash=room['hash'],
                          references=[dict(asset='night',role='现场')])])
    plan('循环依赖')
    spec['elements'][0]['references']=[dict(asset='box',role='  ')]
    plan('缺少引用用途')
    spec['elements'][0].pop('references')
    spec.update(requestId='revised',elements=draft+spec['elements'])
    for item in draft:
        item['baseHash']=helper('show',item['key'])['hash']
    write(plan())
    assert not plan()['edits']
    updated=helper('resolve','night','--version',2)['nodes']
    assert next(n for n in updated if n['key']=='room')['version']==2
    assert helper('resolve','night','--version',1)['nodes']==frozen
    spec['elements']=[card('night','工作室夜景','prop',baseHash=helper('show','night')['hash'])]
    plan('类型不匹配')
    # A direct generic edit can bypass the skill. Detect a diverging payload
    # and allow a subsequent complete edit to repair its missing links.
    current=helper('show','room')
    write(dict(mode='edit',requestId='raw',edits=[dict(target=current['id'],base=current['version'],
          baseHash=current['hash'],set=dict(data=dict(current['data'],references=[dict(asset='box',role='摆件')])))]))
    helper('audit',error='正文和版本引用不一致')
    raw=studio('read',target=current['id'])
    spec.update(requestId='repair',elements=[card('room','工作室','location',baseHash=raw['hash'],
                  references=[dict(asset='box',role='摆件')])])
    write(plan())
    assert not helper('audit')['issues']
    assert 'room' in helper('show','box')['referencedBy']
    # The scene changes all three assigned shots. A binding, a dependency
    # and a scene issue on the same shot still count once.
    scene_id=next(r['target'] for r in shots[0]['refs'] if r['kind']=='scene')
    scene=studio('read',target=scene_id)
    write(dict(requestId='change-scene',mode='edit',edits=[dict(target=scene_id,
          base=scene['object']['version'],baseHash=scene['hash'],set={'location':'另一个地点'})]))
    audit=helper('audit')
    assert audit['sourceChangedShotCount']==audit['totalReviewShotCount']==3
    assert any(len(row['reasons'])>1 for row in audit['reviewShots'])
    basis=studio('checkout',target=info['episode'])['basis']
    board=studio('checkout',target=b)['product']
    write(dict(mode='create',requestId='another-board',basis=basis,product=board))
    helper('shot',1,1,error='多份独立分镜')
    assert helper('shot',1,1,'--board',b)['board']==b
    script=json.loads((ROOT/'examples/fixture/screenplay.json').read_text())
    ep=script['episodes'][0]
    other=dict(ep,key='e2',scenes=[dict(ep['scenes'][0],key='s2',
               blocks=[dict(key='extra',kind='action',text='动作。')])])
    script['episodes'].append(other)
    write(dict(mode='create',requestId='episode-without-board',product=script))
    helper('shot',2,1,error='尚无分镜')
    assert helper('uses','box','--episode',2)['count']==0
    unlock()
    print('OK: asset v2, private reasons, cycle detection, snapshots, reverse lookup, shot order, human edits')


if __name__=='__main__':
    with TemporaryDirectory() as tmp:
        project=Path(tmp)/'project'
        run()
