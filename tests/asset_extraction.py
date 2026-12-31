"""Run with python3 -B tests/asset_extraction.py after building bin/studio."""
import json
import os
from pathlib import Path
import shutil
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT/'bin/studio'
env = {k:v for k,v in os.environ.items() if k not in ('STUDIO_SESSION','STUDIO_TOKEN','STUDIO_FORMAT')}
exercised = set()


def studio(op, error=None, **data):
    proc = subprocess.run([CLI,project,op,json.dumps(data)],env=env,capture_output=True,timeout=30)
    result = json.loads(proc.stdout)
    if error:
        assert not result['ok'] and result['error']['code']==error, result.get('error')
        return
    assert proc.returncode==0 and result['ok'],result.get('error')
    return result['data']


def helper(*args, error=None):
    p = subprocess.run([CLI,project,'asset',*map(str,args)],env=env,
                       timeout=30,capture_output=True)
    if error:
        assert p.returncode and not p.stdout and error in p.stderr.decode(),p.stderr.decode()
        assert b'Traceback' not in p.stderr, p.stderr.decode()
        return
    assert p.returncode==0,p.stderr.decode()
    res = json.loads(p.stdout)
    action = args[2] if args[0]=='--edition' else args[0]
    exercised.add(action)
    return res if action=='plan' else res['data']


def check_entry_point():
    # A standalone executable must not discover Python code in its cwd.
    outside=project.parent/'工具 目录'
    outside.mkdir()
    cli=outside/CLI.name
    shutil.copy2(CLI,cli)
    (outside/'json.py').write_text("raise RuntimeError('unexpected local import')")
    def call(*args, **extra):
        return subprocess.run([cli,*args],cwd=outside,capture_output=True,timeout=30,
                              env=dict(env,PYTHONPATH=str(outside),**extra))
    index=call('help','asset')
    assert not index.returncode and index.stdout==call(project,'asset').stdout
    actions = {item['name'] for item in json.loads(call('help','asset','--format','json').stdout)['commands']}
    for action in sorted(actions):
        assert action.encode() in index.stdout
        detail=call('help','asset',action)
        assert not detail.returncode and b'asset '+action.encode() in detail.stdout
    usage=call('help','asset','uses').stdout
    assert b'--related' in usage and usage==call(project,'asset','uses','--help').stdout
    assert usage==call(project,'asset','--edition','v4','uses','--help').stdout
    assert usage==call(project,'asset','uses','箱子','--related','-h').stdout
    assert index.stdout==call(project,'asset','--edition=v4','--help').stdout
    assert not project.exists()
    missing=call(project,'asset','boards')
    assert missing.returncode and b'NO_PROJECT' in missing.stderr and not project.exists()
    unsupported=call(project,'asset','submit')
    assert unsupported.returncode==1 and not unsupported.stdout and not project.exists()
    assert call('help','asset',PATH=str(outside)).stdout==index.stdout
    no_python=call(project,'asset','boards',PATH=str(outside))
    assert no_python.returncode and b'NO_PROJECT' in no_python.stderr
    return call, actions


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
    for bad in ('   ', {}, {'光影表现':'平涂'}, None):
        plan_batch(dict(requestId='bad-style',style=bad),'非空文字')
    plan_batch(dict(requestId='bad-hash',styleBaseHash='old'),'需要同时填写 style')
    spec=dict(requestId='art-1',style='渲染方式：三渲二。\n光影表现：亮暗分成两档，投影连成整块。')
    req=plan_batch(spec)
    assert [e['target'] for e in req['edits']]==['types/art-style-v1.json','assets/art-style-v1/global.json']
    write(req)
    overview=helper('overview')
    style=overview['style']
    assert style==spec['style'] and overview['styleInfo']['version']==1
    assert not plan_batch(spec)['edits']

    text='青年穿着蓝外套，左腰挂着钥匙，走进老旧居民楼的楼梯间。'
    novel=dict(format='novel/1',title='楼梯间',chapters=[
        dict(key='c1',title='第一章',paragraphs=[dict(key='p1',text=text)])])
    studio('import',product=novel,requestId='novel')
    evidence=[studio('catalog',kind='paragraph')['items'][0]['id']]
    youth=dict(key='youth',kind='character',name='青年',evidence=evidence,
               profile='年龄：22岁\n身份：普通城市青年',
               visual='身形：瘦高，肩头往里扣。\n脸型轮廓：圆脸，短下巴。\n眉眼：浓眉的尾梢往下垂。',
               voice='音调：偏高。\n音色：细亮，略带鼻音。\n情绪变化：一紧张就结巴，开头的字要重复两三遍。')
    keys=dict(key='keys',kind='prop',name='钥匙',evidence=evidence,visual='外观：一大一小两把铜钥匙。')
    outfit=dict(key='blue',kind='character',name='青年·蓝外套',base='youth',evidence=evidence,
                visual='上装：湖蓝色运动外套，白色滚边。',reason='固定袖口和钥匙位置。',
                references=[dict(asset='keys',role='随身物品',note='挂在左腰')])
    stairs=dict(key='stairs',kind='location',name='老旧居民楼楼梯间',evidence=evidence,
                visual='建筑风格：20世纪90年代中国老式单位住宅\n空间结构：封闭式双跑折返楼梯，中央为实体隔墙\n'
                       '空间尺度：层高2.8米，楼梯宽1.2米\n墙面设计：灰白色石灰墙面，下半部分为浅绿色油漆墙裙\n'
                       '地面材质：灰色水磨石台阶，边缘磨损圆滑\n楼梯扶手：深墨绿色金属圆管扶手\n'
                       '门窗设计：半层平台设有高窄的钢框磨砂玻璃窗\n采光条件：自然采光较弱，楼层入口光线昏暗\n'
                       '空间氛围：狭窄、陈旧、阴冷')
    for card, error in [
            (dict(keys, description='旧字段'), '未知字段'),
            (dict(keys, visual={'材质':'铜'}), '非空文字'),
            (dict(keys, visual=' \n\t'), '非空文字'),
            (dict(keys, kind='sound'), 'kind 应为'),
            (dict(keys, kind='effect'), 'kind 应为'),
            (dict(keys, voice=youth['voice']), '只有角色'),
            (dict(keys, origin='made-up'), 'origin'),
            (dict(youth, profile={}), '非空文字'),
            (dict(youth, voice='  '), '非空文字')]:
        plan_batch(dict(requestId='bad',elements=[card]), error)
    write(plan_batch(dict(requestId='outfit',elements=[outfit,keys,youth,stairs])))
    assert helper('read','stairs')==dict(key='stairs', **helper('show','stairs')['data'])
    # Generic preview must apply the same schema even when bypassing asset plan.
    record=helper('show','youth')
    for data in (dict(record['data'],visual={'face':'圆脸'}),
                 dict(record['data'],visual='  '),
                 {k:v for k,v in record['data'].items() if k not in ('profile','visual','voice')}):
        studio('preview',mode='edit',requestId='bad-generic',error='INVALID_FORMAT',
               edits=[dict(target=record['id'],base=1,baseHash=record['hash'],set=dict(data=data))])
    assert helper('read',stairs['name'])['visual']==stairs['visual']
    assert helper('read','blue')==dict(key='blue', **helper('show','blue')['data'])
    assert helper('read','keys')['visual']==keys['visual']
    stored=helper('read','youth')
    for key in ('profile','visual','voice'):
        assert stored[key]==youth[key]
    helper('read','楼梯',error='未精确匹配')
    helper('read','youth','--version',2,error='版本超出范围')
    overview=helper('overview')
    assert overview['style']==style
    assert {item['key']:item['parent'] for item in overview['character']}=={'youth':None,'blue':'youth'}
    original=helper('resolve','blue')['nodes']
    nodes={item['key']:item for item in original}
    assert nodes['blue']['references']==[dict(outfit['references'][0],version=1)]
    assert all(nodes['youth'][g]==stored[g] for g in ('profile','visual','voice'))
    assert 'references' not in nodes['youth'] and 'voice' not in nodes['blue']
    revised=dict(stored,visual=stored['visual'].replace('短下巴','下巴较长'),
                 baseHash=helper('show','youth')['hash'],evidence=evidence)
    write(plan_batch(dict(requestId='revise-youth',elements=[revised])))
    assert helper('resolve','blue','--version',1)['nodes']==original
    current={item['key']:item for item in helper('resolve','blue')['nodes']}
    assert current['youth']['visual']==revised['visual']
    assert helper('read','youth','--version',1)==stored
    assert helper('read','youth')==dict(stored,visual=revised['visual'])
    assert helper('overview')['style']==style
    unlock()


def run():
    outside, actions=check_entry_point()
    info=json.loads(subprocess.check_output([CLI,project,'demo'],env=env))['data']
    isolated = project.parent/'git-only'
    isolated.mkdir()
    (isolated/'git').symlink_to(shutil.which('git'))
    boards = outside(project, 'asset', 'boards', PATH=str(isolated))
    assert not boards.returncode and json.loads(boards.stdout)['data'][0]['board']==info['board'], boards.stderr
    b=info['board']
    moved=outside(project,'asset','boards')
    boards=helper('boards')
    assert not moved.returncode and json.loads(moved.stdout)['data']==boards and boards[0]['board']==b
    shots=studio('catalog',parent=b)['items']
    def card(k,name,kind,**kw):
        return dict(key=k,name=name,kind=kind,visual='外观：'+name,evidence=[shots[0]['id']],**kw)
    cards=[card('room','值班室','location'),card('box','工具箱','prop',aliases=['箱子']),
           card('opened','工具箱·打开','prop',base='box',reason='开盖后复用同一处划痕。')]
    spec=dict(board=b,requestId='extract-1',elements=cards,
              shots={'m1':{'setting':['room'],'visible':['box']},
                     'm2':{'setting':['room'],'visible':['opened']}})
    def plan(error=None,refresh=True):
        return plan_batch(spec,error,refresh)
    assert helper('shot',1,1)['linked'] is False
    lock('agent/test')
    for value in (None,['room','room']):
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
    spec['style']='渲染方式：三维卡通渲染。\n线条：外轮廓用细线。\n阴影：边缘清晰的色块。'
    before_plan=studio('brief')['through']
    req=plan()
    assert helper('plan','@'+str(project.parent/'draft.json'))==req
    request_file=project.parent/'request.json'
    report=outside(project,'asset','plan','@'+str(project.parent/'draft.json'),
                   '--format','agent','--json-out',request_file)
    assert not report.returncode and b'op="asset plan"' in report.stdout
    assert json.loads(request_file.read_bytes())==req and request_file.stat().st_mode&0o777==0o600
    assert studio('brief')['through']==before_plan and not helper('find')
    write(req)
    overview=helper('overview')
    style=overview['styleInfo']
    assert overview['style']==spec['style']
    del spec['style']
    assert overview['location']==helper('find','--kind','location')
    assert {item['key'] for item in overview['prop']}=={'box','opened'}
    assert studio('assets',type='element-v4')['items']
    for version in ('v1','v2','v3'):
        rejected=outside(project,'asset','--edition',version,'find','--format','json')
        assert rejected.returncode==1 and json.loads(rejected.stdout)['error']['code']=='INVALID_REQUEST'
    missing=outside(project,'asset','read','absent','--format','json')
    assert missing.returncode==1 and json.loads(missing.stdout)['error']['path']=='/name'
    assert helper('--edition','v4','find','箱子')[0]['key']=='box'
    assert helper('find','带空格的 "名称"')==[]
    report=outside(project,'asset','find','箱子','--format','agent')
    assert not report.returncode and b'op="asset find"' in report.stdout and b'box' in report.stdout
    assert json.loads(outside(project,'asset','find','箱子','--format','json').stdout)['data']==helper('find','箱子')
    for invalid in (request_file, project/'unsafe.json'):
        assert outside(project,'asset','boards','--json-out',invalid).returncode
    assert not (project/'unsafe.json').exists() and json.loads(request_file.read_bytes())==req
    fail_file=project.parent/'invalid.json'
    invalid=outside(project,'asset','uses','箱子','--rel','--json-out',fail_file,'--format','agent')
    assert invalid.returncode==1 and b'<error code="INVALID_REQUEST"' in invalid.stdout
    assert json.loads(fail_file.read_bytes())['ok'] is False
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
    revised=dict(requestId='art-2',style='渲染方式：写实三维渲染。\n光影表现：明暗连续过渡，表面越粗糙，高光越分散。')
    plan_batch(revised,'styleBaseHash')
    revised['styleBaseHash']=style['hash']
    change=plan_batch(revised)
    assert [e['target'] for e in change['edits']]==[style['id']]
    write(change)
    updated=helper('overview')
    assert updated['styleInfo']['version']==2
    assert updated['style']==revised['style']
    assert all(updated[k]==overview[k] for k in ('character','prop','location'))
    assert studio('read',target=style['id'],version=1)['object']['fields']['data']['description']==overview['style']
    assert helper('shot',1,1,'--expand','recorded')==before
    assert not helper('audit')['totalReviewShotCount']
    revised['style']='改回原稿。'
    plan_batch(revised,'styleBaseHash')
    assert helper('uses','箱子')['count']==2 and helper('uses','box','--exact')['count']==1
    # The public query counts direct assignments, with one row per shot.
    # Inherited variants and components need the asset helper's traversal.
    direct=helper('uses','box','--exact','--role','visible','--detail')
    assert helper('uses','box')['groups']==[dict(episode=1,board=b,shots=[1,2])]
    catalog=helper('overview')
    assert helper('overview','--summary')==dict(hasStyle=bool(catalog['style']),
            counts={k:len(catalog[k]) for k in ('character','prop','location')})
    items=[dict(name='box',role='visible'),dict(name='room'),dict(name='box',role='voice')]
    for flags in [[],['--related','--detail'],['--exact','--count']]:
        multi=helper('uses','--batch',json.dumps(items),*flags)
        assert len(multi)==len(items)
        for item,hit in zip(items,multi):
            role=item.get('role')
            assert hit==dict(helper('uses',item['name'],*(['--role',role] if role else []),*flags),role=role)
    for bad in ['[]','[','{}','[1]','[{"name":"box","role":"typo"}]',
                '[{"name":"box","op":"save"}]','[{"name":"box"},{"name":"missing"}]',json.dumps(items*34)]:
        helper('uses','--batch',bad,error='--batch')
    helper('uses','--batch',json.dumps(items),'--role','visible',error='--batch')
    helper('uses','box','--batch','[]',error='--batch')
    assert helper('uses','box','--count')=={'key':'box','count':2,'episodeCount':1}
    assert helper('uses','box','--exact','--count')=={'key':'box','count':1,'episodeCount':1}
    compared = helper('compare','箱子','--text','--episode',1)
    assert compared['counts']['visibleNoName']==1 and compared['counts']['visible']==1
    assert compared['examples']['visibleNoName'][0]['key']=='m1'
    literal = helper('compare','画面','--literal','--board',b,'--summary')
    assert literal['counts']['picture']==8 and 'pictureNameOnly' not in literal['counts'] and 'examples' not in literal
    speaker = helper('compare','角色丙','--literal')
    assert speaker['counts']['speaker']==1 and 'speakerWithoutVoice' not in speaker['counts'] and speaker['counts']['castScenes']==1
    helper('compare','box','--board','other',error='指定的分镜不在范围内')
    helper('uses','box','--exact','--related',error='--related')
    helper('uses','box','--count','--detail',error='--detail')
    helper('uses','box','--rel',error='--rel')
    found=studio('find',collection='assets',select=['data.name','data.visual'],
        where={'type':'element-v4','data.kind':'prop','data.name':'工具箱'})
    assert found['total']==1 and found['items'][0]['data']['name']=='工具箱'
    assert found['items'][0]['data']['visual']=='外观：工具箱'
    box_id=found['items'][0]['id']
    assert box_id==helper('show','box')['id']
    link=dict(direction='out',kind='visible',to=box_id)
    assignments=dict(collection='assets',where={'type':'shot-use-v4'},link=link)
    counts=studio('aggregate',**assignments,groupBy=['data.boardId'],metrics={'shots':{'count':True}})
    assert counts['items']==[{'group':{'data.boardId':b},'metrics':{'shots':direct['count']}}]
    uses=studio('find',**assignments,select=['data.boardId'])
    assert uses['total']==1 and uses['items'][0]['data']['boardId']==b
    use_id=uses['items'][0]['id']
    def locate(**point):
        edge={'direction':'in','kind':'of_shot','from':use_id}
        return studio('find',collection='shots',link=edge,select=['key','position'],**point)['items']
    assert locate()==[{'id':direct['groups'][0]['shots'][0]['id'],'key':'m1','position':1}]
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
    stats=helper('audit','--summary')
    assert stats['boardCount']==1 and stats['missingShotCount']==6 and stats['issueCount']==0
    assert 'coverage' not in stats and 'reviewShots' not in stats
    assert helper('shot',1,1)['shotId']==shots[0]['id']
    before=studio('catalog',target=b)['items'][0]
    order=[s['id']for s in shots]
    order[0],order[1]=order[1],order[0]
    write(dict(requestId='swap',mode='edit',edits=[dict(target=b,order=order,
          base=before['version'],baseHash=before['hash'])]))
    assert helper('shot',1,2)['shotId']==shots[0]['id']
    assert helper('uses','box','--exact','--summary')['groups'][0]['shots']==[2]
    assert locate()[0]['position']==2 and locate(at=old)[0]['position']==1
    assert helper('shot',1,2)['assets'][1]['key']=='box'
    box=helper('show','box')
    unlock()
    lock('human/ui')
    write(dict(requestId='revision',mode='edit',edits=[dict(target=box['id'],base=1,
          baseHash=box['hash'],set=dict(data=dict(box['data'],visual='外观：人工修订')))]))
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
    source=studio('basis',**{'from':use_id,'to':box_id,'kind':'visible'})
    assert source['reference']['status']=='changed' and source['data']['data']==box['data']
    assert studio('get',id=box_id)['data']['visual']=='外观：人工修订'
    assert all(s['review'] for s in helper('uses','箱子','--detail')['groups'][0]['shots'])
    plan('baseHash')
    studio('submit',error='PROTECTED',mode='edit',requestId='overwrite',edits=[
        dict(target=box['id'],base=2,baseHash=helper('show','box')['hash'],set=dict(data=box['data']))])
    assert helper('show','box')['data']['visual']=='外观：人工修订'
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
    related=helper('uses','box','--related','--detail')
    assert related['count']==3
    assert len(related['groups'][0]['shots'][-1]['via']['night'])==3
    assert helper('audit')['review']==['equipped','night','opened']
    assert helper('audit')['totalReviewShotCount']==3
    assert not helper('audit')['unused']
    live=helper('shot',1,3,'--expand','current')['expansion']['nodes']
    frozen=helper('shot',1,3,'--expand','recorded')['expansion']['nodes']
    def box_node(nodes):
        return next(n for n in nodes if n['key']=='box')
    assert box_node(live)['visual']=='外观：人工修订' and box_node(frozen)['version']==1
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
    # The same shot selects the base and a variant. One shot, two paths.
    spec.clear()
    spec.update(board=b,requestId='both',shots={'m4':dict(setting=['room'],visible=['box','opened'])})
    write(plan())
    unlock()
    before_read=studio('brief')['through']
    read=json.loads(outside(project,'asset','read','箱子').stdout)
    shown=helper('show','box')
    assert read['data']==dict(shown['data'],key='box')
    assert read['at']==before_read and read['edition']=='v4' and read['version']==2
    assert all(read[k]==shown[k] for k in ('hash','refs','id','protected'))
    assert not {'variants','referencedBy','evidence','depth','review'}.intersection(read)
    assert helper('read',box_id,'--version',1)==dict(box['data'],key='box')
    report=outside(project,'asset','read','工具箱','--format','agent')
    assert not report.returncode and b'op="asset read"' in report.stdout and '人工修订' in report.stdout.decode()
    summary=helper('uses','box','--related','--role','visible')
    assert summary['groups']==[dict(episode=1,board=b,shots=[1,2,4])]
    assert summary['count']==helper('uses','box','--related','--role','visible','--count')['count']==3
    details=helper('uses','box','--related','--role','visible','--detail')
    last=details['groups'][0]['shots'][-1]
    assert last['no']==4 and last['via']=={'box':[],'opened':[dict(kind='variant_of',target='box')]}
    assert studio('brief')['through']==before_read and not studio('lock-status')['locked']
    lock('agent/next')
    other_board, = [row['board'] for row in helper('boards') if row['board']!=b]
    assignments=[dict(board=b,shots=dict(m5=dict(setting=['room'],visible=['box']))),
                 dict(board=other_board,shots=dict(m1=dict(setting=['room'],visible=['box'])))]
    batch = dict(requestId='cross',assignments=assignments)
    plan_batch(dict(batch,assignments=[]),'非空数组')
    plan_batch(dict(batch,shots={}),'二选一')
    plan_batch(dict(batch,assignments=[assignments[0]]*2),'重复分镜')
    plan_batch(dict(batch,assignments=[assignments[0],dict(board=other_board,shots=dict(m1={}))]),'setting')
    req=plan_batch(batch)
    assert len(req['edits'])==2
    broken=dict(req,requestId='cross-error',edits=[req['edits'][0],dict(req['edits'][1],base=99)])
    old_head=studio('brief')['through']
    studio('submit',error='NOT_FOUND',**broken)
    assert old_head==studio('brief')['through']
    assert not helper('shot',1,5,'--board',b)['linked']
    written=write(req)
    assert studio('submit',**req)==written
    assert not plan_batch(batch)['edits']
    hits=helper('uses','box','--episodes')
    assert hits['episodeCount']==1 and hits['episodes'][0]['boards']==2 and hits['count']==5
    draft=[card('home','陆家客厅','location'),card('house','陆家主宅客厅','location'),
           card('guest','会客区','location',aliases=['陆家客厅'])]
    write(plan_batch(dict(requestId='locations',elements=draft)))
    audit=helper('audit')
    assert {p['reason'] for p in audit['locationCandidates']}=={'sameNameOrAlias'}
    assert helper('audit','--summary')['locationCandidateCount']==audit['locationCandidateCount']
    unlock()
    assert actions == exercised, ('asset help and successful calls differ', sorted(actions ^ exercised))
    print('OK: global art style, asset v4, private reasons, cycle detection, snapshots, reverse lookup, shot order, human edits')


if __name__=='__main__':
    with TemporaryDirectory() as tmp:
        project=Path(tmp)/'style'
        design_before_storyboard()
        project=Path(tmp)/'临时 project'
        run()
