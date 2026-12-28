"""End-to-end change propagation checks. Only verified project copies are edited.
Usage: python3 tests/cabinet.py BASE NEW_BAG_DIR RESULTS_DIR
"""
from collections import Counter,defaultdict
from docdb_common import *

APPEARANCE='七号布袋。一只粗麻袋，袋口穿着一根蓝麻绳，袋身绣着个七。把铝牌套进绳结，一拉就开。'
ACTION='我把七号铝牌扣进布袋的绳结，猛地一拉。袋口松开，整袋粉红色的纸角，雪片似的撒了一地。'
BLOCK='葵葵把七号铝牌扣进蓝绳结，猛地一拉。布袋张开，粉红纸角扑了江万春一身。'
# Deliberately selected context by context. The counter at the original
# business window in p23 and the counter employee in p43 are not the prop.
BROAD={
    'c3':'三　七号布袋',
    'p29':'我在寿行干过两年学徒。七号布袋早就撤了。上个月我去给赵平送饭，还看见工人把它扛过马路，送进了江家的宴会厅。',
    'p30':'江万春要在寿宴上捐出这只鹤城最早的收寿布袋，给自己挣个慈善家的好名声。',
    'p34':'我拉着她从送餐通道进了宴会厅。那锅长寿面早坨成了一块。领班劈头就骂，我把保温箱往他怀里一塞，扯下台上那块红绸。',
    'p35':APPEARANCE,
    'p38':ACTION,
    'p43':'袋口里翻出一块黑得发亮的掌印布。柜台职员要验票角，老布袋自己只认流水号和手。',
    'p46':'我将粉票剩下的大半截送进袋边的暗兜，托起我妈的左手，往掌印布上按。',
    'p47':'缝在袋口的铜喇叭里响起她早上清脆的声音。',
    'p56':'我猛地扭头。喇叭里只响了十几秒，袋边铜表上的红针停在十四。江万春的黑漆手杖，正压在袋底一块不起眼的踏板上。',
    'p66':'袋面浮出两行金线小字。约定四十天。实扣四十年。',
    'p67':'江万春扑过来拔掉电源。厅里的灯全灭了，布袋里还在咔嗒、咔嗒地响。',
    'p68':'“江老板，”我说，“您捐这只袋子的时候，没看看袋底刻的字？”',
    'p69':'手机的光照到袋底的铜扣上。鹤城钟表厂，手动上弦。电线接的是旁边那块写着他名字的灯牌。',
    'p70':'离十二点还有三分钟。老布袋吐出一张白票。四十年的时间像一把金色的细沙，从江万春的黑头发里倒飞出来，顺着我妈的手指往回钻。',
    'p74':'领班已经冲了过来。他把保温箱往布袋旁一扣。“给我把手拿开。”',
    'p76':'四千块投进袋口。白票上盖下一枚蓝章。买卖撤销。',
    'p79':'“过了一小时不能靠布袋退，”赵平在视频里说，“能去告。我把白底票都带出来了。我也去认罪。”',
}
def copy(base,dest):
    v=Project(base).call('backup',destination=str(dest))
    assert v['verified'] and v['saves']==23
    return Project(dest)

def work_edits(p,changes):
    # Only the editor receives the chosen inputs. The inspector below starts
    # in fresh CLI processes and reconstructs the scope from the project.
    docs=defaultdict(dict)
    for row in p.list('find',query={'collection':'paragraphs','limit':200}):
        if row['key'] in changes:docs[row['path']][row['key']]=changes[row['key']]
    for row in p.list('find',query={'collection':'chapters'}):
        if row['key'] in changes:docs[row['path']][row['key']]=changes[row['key']]
    assert sum(map(len,docs.values()))==len(changes)
    assert not p.call('lock-status')['locked']
    for name,delta in docs.items():
        f=p.path/name
        content=read(f)
        for item in content:
            if item.get('key')in delta:
                field='title' if item['kind']=='chapter' else 'text'
                item['fields'][field]=delta[item['key']]
        dump(f,content)

def changed(p):
    return p.list('impact',workspace='both',limit=4)

def audit(p):
    a=p.asset('audit')['data']
    assert not a['issues'] and a['mapped']==210
    return {k:a[k]for k in ('pendingReview','pendingReviewShotCount','review','reviewShotCount','changes')}

def observe(path):
    p=Project(path)
    summary=p.call('brief',limit=1)
    diff=p.call('project-diff',limit=500,maxBytes=1048576)
    assert not diff['hasMore']
    rows=changed(p)
    assert len(rows)==summary['changedReferences']==p.db('query',json.dumps({'filter':{'$refsChanged':True},'countOnly':True}))['total']
    return dict(through=summary['through'],pending=[x['path']for x in summary['pendingFiles']],
                diffIDs=[x['id']for x in diff['objects']],direct=rows,assets=audit(p))

def sync(p,rid):
    plan=p.call('sync')
    assert plan['preview'] and plan['changes']
    args=dict(confirm=True,previewId=plan['previewId'],requestId=rid)
    result=p.request('sync',**args)
    assert p.request('sync',**args)==result and not p.call('brief',limit=1)['pendingFiles']
    return result['commit']

def independent_graph(objs,starts,depth):
    incoming=defaultdict(set)
    for oid,x in objs.items():
        for r in x.get('refs',[]):incoming[r['target']].add(oid)
    seen=set(starts)
    layer=set(starts)
    for _ in range(depth):
        layer=set().union(*(incoming[t]for t in layer))-seen
        seen.update(layer)
    return seen-set(starts)

def run(base,dest,results):
    out=Path(results).resolve()
    out.mkdir(exist_ok=True,parents=True)
    state=Project(base).call('status')
    assert not state['files'] and not state['uncommittedFiles']
    baseline=state['git']['version']
    assert baseline in ('v1','v4')
    next_version='v'+str(int(baseline[1:])+1)
    old,events=load_revisions(base)
    objs={k:o for(k,v),o in old.items()}
    ids={o.get('key',k):k for k,o in objs.items()}
    def label(i):
        o=objs[i]
        if 'key'in o:return o['key']
        if i.startswith('assets/shot-use-'):return '选用/'+objs[o['refs'][0]['target']]['key']
        if i.startswith('assets/element-'):return o['fields']['data']['name']
        return i
    def summarize(phase):
        phase['changes']=sorted(map(label,phase['diffIDs']))
        phase['alerts']=sorted(label(x['id'])for x in phase['direct'])
        return phase
    def validate_raw(p,keys,depth=3):
        v=summarize(observe(p.path))
        assert sorted(keys)==v['changes'] and v['through']==23
        sources={ids[k] for k in keys}
        assert {x['id']for x in v['direct']}==independent_graph(objs,sources,1)
        for x in v['direct']:
            expect={r['target']for r in objs[x['id']]['refs']if r['target']in sources}
            assert expect==set(x['pendingTargets'])=={r['to']for r in x['changed']}
        # Rediscover the entry points without a list of what the editor did.
        actual=set()
        for key in sorted(v['diffIDs']):
            rows=p.list('graph',target=key,depth=depth,workspace='both',limit=70,maxBytes=1048576)
            scope={x['id']for x in rows}
            assert scope==independent_graph(objs,{key},depth)
            actual.update(scope)
        assert actual==independent_graph(objs,sources,depth)
        def category(i):
            if i.startswith('assets/shot-use-'):return 'shot-use'
            if i.startswith('assets/element-'):return 'element'
            return objs[i]['kind']
        v['reachable']=dict(Counter(category(i) for i in actual))
        v['directByKind']=dict(Counter(category(i['id'])for i in v['direct']))
        v['noDirectLinks']=sorted(k for k in keys if not independent_graph(objs,{ids[k]},1))
        v['linkedShots']=sorted(label(i)for i in actual if category(i)=='shot')
        v['affectedUses']=sorted(label(i)for i in actual if category(i)=='shot-use')
        v['affectedElements']=sorted(label(i)for i in actual if category(i)=='element')
        v['directElements']=sorted(label(x['id'])for x in v['direct']if category(x['id'])=='element')
        v['directBlocks']=sorted(label(x['id'])for x in v['direct']if category(x['id'])=='block')
        v['byEpisode']={}
        for cat,part in (('blocks',v['directBlocks']),('shots',v['linkedShots'])):
            for key in part:
                episode=key[1:].split('b' if cat=='blocks' else 'm')[0]
                v['byEpisode'].setdefault(episode,dict(blocks=[],shots=[]))[cat].append(key)
        v['downstreamUnmodified']=True
        assert set(v['diffIDs'])==sources
        return v
    proof={}
    def record(stage,v):
        proof[stage]=v
        dump(out/'cabinet.json',proof)
        print(stage,str(v.get('directByKind',v.get('alerts',v)))[:220],flush=True)
    with tempfile.TemporaryDirectory() as tmp:
        tmp=Path(tmp)
        # Appearance-only change vs punctuation-only control.
        for label1,text in [('appearance',APPEARANCE),('punctuation',objs[ids['p35']]['fields']['text'].replace('。','！',1))]:
            p=copy(base,tmp/label1)
            work_edits(p,{'p35':text})
            v=validate_raw(p,['p35'])
            assert v['directBlocks']==['e4b13','e4b14','e4b15']
            assert v['assets']['pendingReview']==['cab','feast','open','speaker']
            assert v['assets']['pendingReviewShotCount']==137 and not v['assets']['review']
            with p.lock('human/files'):
                assert sync(p,'sync-'+label1)==24
            after=audit(p)
            assert after['review']==v['assets']['pendingReview'] and after['reviewShotCount']==137
            assert not after['pendingReview']
            v['afterSync']=after
            record(label1,v)
        assert proof['appearance']['alerts']==proof['punctuation']['alerts']

        # A changed card reaches its consumers. A shot that merely selects an
        # asset is distinct from the record that binds it to that asset.
        p=Project(tmp/'appearance')
        card='assets/element-v2/cab.json'
        old=objs[card]
        desc=dict(old['fields']['data'],name='七号布袋',description='粗麻袋，袋身绣七，袋口穿蓝绳，铝牌卡进绳结。')
        refs=[dict(kind=r['kind'],target=r['target'],version=2 if r['target']==ids['p35']else r['version'])for r in old['refs']]
        with p.lock('agent/asset-review'):
            patch=p.edit(card,dict(data=desc),refs=refs)
            p.save(dict(requestId='sample-card',mode='edit',edits=[patch]),25)
        new=summarize(observe(p.path))
        users=independent_graph(objs,{card},1)
        assert {x['id']for x in new['direct']}==users|({x['id'] for x in proof['appearance']['direct']}-{card})
        assert not any(x['collection']=='shots'for x in new['direct'])
        assert p.call('evidence',target=card,source=ids['p35'])['data']['fields']['text']==APPEARANCE
        assert len(users)==14
        saved=p.asset('shot','4','13','--expand','recorded')['data']
        selection=next(x for x in saved['assets'] if x['key']=='cab')
        assert selection['used']==1 and selection['current']==2 and selection['review']
        new['cardUsers']=sorted(label(x)for x in users)
        new['selectionCheck']={'shot':'e4m13','used':selection['used'],'current':selection['current']}
        record('appearance-after-card',new)

        # Confirm all edited files together in an isolated scratch branch.
        # The unconfirmed version at the end remains untouched.
        p=copy(base,tmp/'whole-sync')
        work_edits(p,BROAD)
        raw=summarize(observe(p.path))
        assert len(raw['direct'])==72 and len(raw['pending'])==4
        with p.lock('agent/sync'):
            assert sync(p,'all-4-chapters')==24
        after=summarize(observe(p.path))
        assert not after['pending'] and after['alerts']==raw['alerts']
        assert after['assets']['review']==raw['assets']['pendingReview'] and after['assets']['reviewShotCount']==192
        script=next(v for v in objs.values() if v['kind']=='screenplay')
        src=script['basis']
        history=p.list('history',target=src['target'],scope='tree',after=src['at'],limit=3)
        assert {label(x['id'])for x in history}==set(BROAD)
        assert {x['commit']for x in history}=={24}
        assert not p.list('impact',collection='shots')
        assert p.call('check')['changedReferences']==72
        assert not any(row.get('pendingTargets') for row in after['direct'])
        assert len(p.call('status')['files'])==0 and p.call('status')['uncommittedFiles']>0
        assert p.call('catalog',target=ids['p38'])['items'][0]['protected']
        after['sourceHistorySinceBasis']=sorted(label(x['id'])for x in history)
        after['basisAt']=src['at']
        record('whole-book-after-sync',after)

        # Just one manual change to the opening action. The original and every
        # downstream file remain byte-identical until their own explicit update.
        p=copy(base,tmp/'opening')
        para,block,a,b=(ids[k]for k in ('p38','e4b16','e4m15','e4m16'))
        board=objs[b]['parent']
        ep=ids['e4']
        old_text=objs[para]['fields']['text']
        stale=p.edit(para,{'text':'旧稿覆盖尝试'})
        work_edits(p,{'p38':ACTION})
        v=validate_raw(p,['p38'])
        assert v['directBlocks']==['e4b16'] and v['linkedShots']==['e4m15','e4m16']
        assert len(v['direct'])==2 and not any(x['collection']=='shots'for x in v['direct'])
        assert p.call('live',target=para)['data']['fields']['text']==ACTION
        assert p.call('read',target=para)['object']['fields']['text']==old_text
        assert p.call('evidence',target=block,source=para)['data']['fields']['text']==old_text
        with p.lock('agent/observer'):
            p.request('review',error='FILE_CONFLICT')
            p.request('submit',mode='edit',edits=[stale],requestId='stale',error='FILE_CONFLICT')
            assert p.call('live',target=para)['data']['fields']['text']==ACTION
        record('opening-before-sync',v)
        with p.lock('human/files'):
            plan=p.call('sync')
            assert plan['changes']==1
            f=p.path/v['pending'][0]
            before=f.read_bytes()
            f.write_bytes(before+b'\n')
            p.request('sync',confirm=True,requestId='changed-proof',previewId=plan['previewId'],error='PREVIEW_CHANGED')
            f.write_bytes(before)
            assert sync(p,'sync-opening')==24
        with p.lock('agent/screenwriter'):
            change=p.call('changes',after=23,workspace='both')['items']
            assert len(change)==1 and change[0]['id']==para
            assert p.call('read',target=para)['object']['protected']
            p.request('submit',requestId='overwrite',mode='edit',edits=[p.edit(para,{'text':'不得覆盖'})],error='PROTECTED')
            receipt=p.call('review')
            old_stage=p.call('checkout',target=ep)
            new=p.edit(block,{'text':BLOCK},refs=[dict(kind='adapted_from',target=para,version=2)])
            p.save(dict(mode='edit',edits=[new],requestId='script-bag'),25)
            p.request('snapshot',reviewToken=receipt['token'],confirm=True,message='stale proof',error='PREVIEW_CHANGED')
            assert p.call('evidence',target=block,source=para)['data']['fields']['text']==ACTION
            assert p.call('evidence',target=block,source=para,version=baseline)['data']['fields']['text']==old_text
            assert p.call('evidence',target=b,source=block)['data']['fields']['text']==objs[block]['fields']['text']
            p.request('preview',mode='rebind',target=board,baseAt=25,basis=old_stage['basis'],error='INPUT_CHANGED')
        v=summarize(observe(p.path))
        assert {x['id']for x in v['direct']if x['collection']=='shots'}=={a,b}
        assert v['assets']['review']==['tag'] and v['assets']['reviewShotCount']==12
        assert len(p.call('export',preview=True)['warnings'])==1
        record('opening-after-script',v)

        with p.lock('agent/director'):
            basis=p.call('checkout',target=ep)['basis']
            r=p.save(dict(requestId='relink',mode='rebind',target=board,basis=basis,baseAt=25,confirm=True),26)
            assert set(r['updatedShots'])=={a,b}
            edits=[p.edit(a,dict(angle='袋侧微仰',action='她喝出四十年，将铝牌扣进绳结',end='蓝绳在她掌中绷紧',
                         extra={'continuity':{'in':{'牌':'葵葵右手'},'out':{'牌':'扣入布袋绳结'}}})),
                   p.edit(b,dict(angle='袋口向外斜拍',start='绳结松开，一撮粉纸先钻出来',action='布袋张开，纸角迎面扑向江万春',
                         audio=[{'text':'麻绳摩擦，纸片爆开'}]))]
            p.save(dict(mode='edit',edits=edits,requestId='bag-shot-pair'),27)
            assert not p.call('export',preview=True)['warnings']
            assert p.call('evidence',target=b,source=block)['data']['fields']['text']==BLOCK
            assert not p.list('impact',collection='shots')
        v=summarize(observe(p.path))
        assert set(v['alerts'])=={'七号铝牌','七号寿柜·开门','选用/e4m15','选用/e4m16','workspace/adaptation/十集改编.md','workspace/storyboard/04-给寿星尝尝.md'}
        assert set(v['diffIDs'])=={para,block,board,a,b}
        record('opening-after-boards',v)
        with p.lock('agent/qa'):
            # Only in this discarded test copy, preserve all six historical
            # references as an explicit choice to verify the two state axes.
            note='workspace/qa/保留依据测试.md'
            p.save(dict(mode='edit',requestId='retain',edits=[dict(target=note,base=0,set={'text':'仅用于复验。保留以下原版依据，供对照，不作为交付稿。\n'+'\n'.join(v['alerts'])})]),28)
            shot=p.snapshot('试验版本，保留六项旧依据用于原版对照',expected_stale=6)
            assert shot['version']==next_version
            assert p.call('project-diff')['objectCount']==0 and len(changed(p))==6
            diff=p.call('project-diff',**{'from':baseline,'to':next_version},target=board,subtree=True)
            assert {x['id'] for x in diff['objects']}=={board,a,b}
            tree=p.call('tree-history',target=board)['items']
            assert [x['name']for x in tree]==['v3' if baseline=='v4' else 'v1',next_version]
            assert p.call('live',target=para,version=baseline)['data']['fields']['text']==old_text
            assert p.call('live',target=para,version=next_version)['data']['fields']['text']==ACTION
            assert p.call('check')['verified']
        record('intentional-retention',dict(snapshot=shot,tree=tree,alerts=v['alerts'],uncommitted=0))

        # A downstream rewrite must allow tracing back to the source, but
        # must not overwrite it, nor be mistaken for a stale upstream edge.
        p=copy(base,tmp/'reverse')
        with p.lock('human/ui'):
            p.save(dict(mode='edit',requestId='reverse',edits=[p.edit(b,{'action':'江万春亲手把布袋递给葵葵，里面空无一物'})]),24)
        upward=p.list('graph',target=b,direction='outgoing',depth=2)
        assert {block,para}.issubset({x['id']for x in upward})
        assert p.call('read',target=block)['object']==objs[block] and p.call('read',target=para)['object']==objs[para]
        v=summarize(observe(p.path))
        assert v['changes']==['e4m16']
        assert set(v['alerts'])=={'七号寿柜·开门','选用/e4m16'}
        v['upstream']=[dict(target=label(x['id']),depth=x['depth'],status=x['status'])for x in upward]
        with p.lock('human/ui'):
            q=dict(target=b,version=1)
            plan=p.call('restore',**q)
            p.call('restore',**q,requestId='undo',previewId=plan['previewId'],confirm=True)
        assert p.call('read',target=b)['object']['fields']==objs[b]['fields']
        assert p.call('read',target=b,version=2)['object']['fields']['action'].startswith('江万春亲手')
        v['afterRestore']={'version':p.call('read',target=b)['object']['version'],'alerts':[label(t['id'])for t in changed(p)]}
        record('reverse',v)

    # Retain the last experiment for inspection. Keep the original delivery
    # immutable and do not publish a formal version of the unresolved rewrite.
    p=copy(base,dest)
    work_edits(p,BROAD)
    v=validate_raw(p,BROAD,depth=6)
    assert len(v['pending'])==4 and len(v['diffIDs'])==len(BROAD)
    assert all(row['kind']!='shot' for row in v['direct'])
    assert v['directByKind']==dict(block=55,element=14,note=3)
    assert v['noDirectLinks']==['c3'] and len(v['linkedShots'])==60
    assert v['assets']['pendingReviewShotCount']==192 and len(v['assets']['pendingReview'])==18
    assert v['alerts']==proof['whole-book-after-sync']['alerts']
    assert {x['id']for x in p.list('impact',workspace='both',maxBytes=4096)}=={x['id']for x in v['direct']}
    for key,text in BROAD.items():
        assert p.call('live',target=ids[key])['data']['fields']['title' if key=='c3'else 'text']==text
    v['originalHash']=sha(p.call('original',target=next(i for i,o in objs.items() if o['kind']=='novel'))['content'].encode())
    assert v['originalHash']==sha((FIX/'original.txt').read_bytes())
    record('whole-book',v)
    assert not Project(base).call('status')['files']
    return proof

if __name__=='__main__':
    run(*sys.argv[1:])
