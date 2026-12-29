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


def plan_batch(spec, error=None, refresh=True):
    if refresh:
        br=studio('brief')
        spec.update(at=br['through'],project=br['project'])
    path=project.parent/'draft.json'
    path.write_text(json.dumps(spec,ensure_ascii=False))
    return helper('plan',path,error=error)


def design_before_storyboard():
    studio('init',title='楼梯间')
    assert helper('overview')==dict(style=None,character=[],prop=[],location=[])
    lock('agent/test')
    spec=dict(requestId='art-1',style={'description':'   '})
    plan_batch(spec,'非空文字')
    spec['style']=dict(description='人物比例接近真人，室内明暗用大块冷灰区分。',prompt='无关')
    plan_batch(spec,'未知字段')
    del spec['style']['prompt']
    req=plan_batch(spec)
    assert [e['target'] for e in req['edits']]==['types/art-style-v1.json','assets/art-style-v1/global.json']
    write(req)
    style=helper('overview')['style']
    assert style['data']==spec['style'] and style['version']==1
    assert not plan_batch(spec)['edits']

    text='青年穿着蓝外套，左腰挂着钥匙。'
    novel=dict(format='novel/1',title='楼梯间',chapters=[
        dict(key='c1',title='第一章',paragraphs=[dict(key='p1',text=text)])])
    studio('import',product=novel,requestId='novel')
    evidence=[studio('catalog',kind='paragraph')['items'][0]['id']]
    youth=dict(key='youth',kind='character',name='青年',evidence=evidence,
               description='短下巴，肩头微微内收。\n\n【声音】中音偏亮，句尾收得短。')
    keys=dict(key='keys',kind='prop',name='钥匙',evidence=evidence,description='一大一小两把铜钥匙。')
    outfit=dict(key='blue',kind='character',name='青年·蓝外套',base='youth',evidence=evidence,
                description='湖蓝色运动外套，白色滚边。',reason='固定袖口和钥匙位置。',
                references=[dict(asset='keys',role='随身物品',note='挂在左腰')])
    write(plan_batch(dict(requestId='outfit',elements=[outfit,keys,youth])))
    overview=helper('overview')
    assert overview['style']==style
    assert {item['key']:item['parent'] for item in overview['character']}=={'youth':None,'blue':'youth'}
    original=helper('resolve','blue')['nodes']
    nodes={item['key']:item for item in original}
    assert nodes['blue']['references']==[dict(outfit['references'][0],version=1)]
    assert nodes['youth']['description']==youth['description']
    revised=dict(youth,description=youth['description'].replace('短下巴','下巴较长'),
                 baseHash=helper('show','youth')['hash'])
    write(plan_batch(dict(requestId='revise-youth',elements=[revised])))
    assert helper('resolve','blue','--version',1)['nodes']==original
    current={item['key']:item for item in helper('resolve','blue')['nodes']}
    assert current['youth']['description']==revised['description']
    assert helper('overview')['style']==style
    unlock()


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
        return plan_batch(spec,error,refresh)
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
    spec['style']=dict(description='平涂动画，轮廓用细线，暗部保留物体固有色。')
    req=plan()
    write(req)
    overview=helper('overview')
    style=overview['style']
    assert style['data']==spec['style']
    del spec['style']
    assert overview['location']==helper('find','--kind','location')
    assert {item['key'] for item in overview['prop']}=={'box','opened'}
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
    before=helper('shot',1,1,'--expand','recorded')
    revised=dict(requestId='art-2',style=dict(description='用干笔擦出水泥的颗粒，人物轮廓仍用细线。'))
    plan_batch(revised,'baseHash')
    revised['style']['baseHash']=style['hash']
    change=plan_batch(revised)
    assert [e['target'] for e in change['edits']]==[style['id']]
    write(change)
    assert helper('overview')['style']['version']==2
    assert studio('read',target=style['id'],version=1)['object']['fields']['data']==style['data']
    assert helper('shot',1,1,'--expand','recorded')==before
    assert not helper('audit')['totalReviewShotCount']
    revised['style']['description']='改回原稿。'
    plan_batch(revised,'baseHash')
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
    print('OK: global art style, asset v2, private reasons, cycle detection, snapshots, reverse lookup, shot order, human edits')


if __name__=='__main__':
    with TemporaryDirectory() as tmp:
        project=Path(tmp)/'style'
        design_before_storyboard()
        project=Path(tmp)/'project'
        run()
