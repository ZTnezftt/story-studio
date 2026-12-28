"""Replay the two *separate* creative fixtures and asset plans through Studio.
No SQLite input, model call, shared session or copied project is used.
Usage: python3 tests/forty_days.py EMPTY_DIR RESULTS_DIR
"""
import csv
import io
import zipfile
from docdb_common import *

def prepare(p,target,at,skill,draft):
    checkout=p.request('checkout',target=target,at=at)
    with tempfile.TemporaryDirectory() as d:
        src,raw,out=[Path(d)/s for s in ('checkout.json','draft.json','result.json')]
        dump(src,checkout)
        dump(raw,draft)
        report=cmd(sys.executable,'-B',PREPARE,src,raw,out,'--skill',skill)
        result=read(out)
        assert result['sourceBasis']==checkout['data']['basis']
        return dict(mode='create',basis=result['sourceBasis'],**result),report

def replay(path,results):
    p=Project(path)
    out=Path(results).resolve()
    out.mkdir(exist_ok=True,parents=True)
    assert not p.path.exists() or not any(p.path.iterdir())
    title=read(FIX/'novel.json')['title']
    p.call('init',title=title)
    proof=dict(stages=[],boards=[],assets=[])
    def milestone(name):
        info=p.call('check')
        snap=p.snapshot(name)
        proof['stages'].append(dict(name=name,snapshot=snap,verification=info))
        dump(out/'replay.json',proof)
        print(name,info['saves'],info['objects'],info['references'],snap['version'],flush=True)

    with p.lock('agent/screenwriter'):
        original=p.call('import',productFile=str(FIX/'novel.json'),novelFile=str(FIX/'original.txt'),title=title,requestId='clock-original-01')
        assert original['count']==96 and p.call('original',target=original['id'])['content'].encode()==(FIX/'original.txt').read_bytes()
        assert not p.list('catalog',kind='screenplay')
        milestone('原著与六章工作本')
        req,info=prepare(p,original['id'],1,'novel-to-screenplay',read(FIX/'script.draft.json'))
        assert info['episodes']==10 and info['sourceParagraphs']==89 and info['recordCount']==3
        proof['adaptation']=info
        req['requestId']='clock-screenplay-01'
        script=p.save(req,2)
        assert script['count']==209 and p.call('checkout',target=script['id'])['product']==req['product']
        assert not p.list('catalog',kind='storyboard')
        milestone('十集剧本与三篇改编记录')

    # Reacquire the lock and discover the screenplay and notes through the
    # project. Never pass the previous writer's token or checkout into this stage.
    p=Project(path)
    with p.lock('agent/director'):
        h=p.call('brief',limit=3)
        assert h['through']==2 and not h['pendingFiles'] and h['counts']['note']==3
        root,=p.list('catalog',kind='screenplay')
        episodes=p.list('catalog',parent=root['id'],at=h['through'])
        assert len(episodes)==10
        for no,ep in enumerate(episodes,1):
            draft=read(FIX/f'boards/{no:02}.json')
            for note in draft['records']:
                for ref in note['uses']:
                    latest=p.call('read',target=ref['target'])
                    assert latest['object']['version']==ref['version']
                    assert ref.pop('textSha')==sha(latest['object']['fields']['text'].encode())
                    ref['hash']=latest['hash']
            req,stats=prepare(p,ep['id'],h['through'],'screenplay-to-storyboard',draft)
            assert stats['durationMs']==60000 and not stats['warnings']
            req['requestId']=f'clock-director-e{no}-v1'
            board=p.save(req,no+2)
            assert p.call('checkout',target=board['id'])['product']==req['product']
            assert len(p.list('catalog',parent=board['id']))==stats['shots']
            proof['boards'].append(dict(episode=no,**{k:v for k,v in stats.items()if k!='timeline'}))
            print('board',no,stats['shots'],stats['durationMs'],flush=True)
        assert sum(b['shots'] for b in proof['boards'])==210
        assert sum(b['coveredBlocks']for b in proof['boards'])==184
        milestone('十集分镜与十篇分镜记录')

    p=Project(path)
    with p.lock('agent/extractor-v2'):
        h=p.call('brief',limit=2)
        assert h['through']==12 and h['counts']['shot']==210
        ids={o['key']:o['id']for k in ('paragraph','scene','block','shot')for o in p.list('catalog',kind=k,limit=500)}
        boards={b['episode']:b['board']for b in p.asset('boards')['data']}
        for no in range(1,11):
            spec=read(FIX/f'assets/{no:02}.json')
            head=p.call('brief',limit=1)
            assert not head['pendingFiles'] and head['through']==11+no
            spec.update(project=head['project'],at=head['through'],board=boards[no])
            for item in spec['elements']:
                item['evidence']=[ids[k] for k in item['evidence']]
            with tempfile.TemporaryDirectory()as d:
                f=Path(d)/'spec.json'
                dump(f,spec)
                req=p.asset('plan',f)
                assert req['edits'] and all(x['base']==0 for x in req['edits'])
                p.save(req,no+12)
            stats=p.asset('audit')['data']
            assert not any(stats[k] for k in ('issues','unused','changes','review'))
            assert not next(t for t in stats['coverage']if t['episode']==no)['missing']
            proof['assets'].append(dict(episode=no,**{k:stats[k]for k in ('roots','variants','mapped','selections','components')}))
            print('assets',no,proof['assets'][-1],flush=True)
        assert (stats['roots'],stats['variants'],stats['mapped'])==(52,8,210)
        p.save(read(FIX/'assets/review.json'),23)
        milestone('全局资产、逐镜选用与提取记录')

    p=Project(path)
    verified=p.call('check')
    external=p.db('check')
    assert external['changeCount']==0 and not external['busy']
    assert verified['objects']==external['objects']==819 and verified['references']==external['references']==2486
    assert not list(p.path.rglob('*.sqlite*'))
    versions,events=load_revisions(p.path)
    expected=read(FIX/'expected.json')
    actual=normalized({i:x for (i,v),x in versions.items()})
    diff=sorted(k for k in set(actual)|set(expected)if actual.get(k)!=expected.get(k))
    proof['comparison']=dict(compared=len(actual),changed=diff,receipts=len(events),references=sum(len(x.get('refs',[]))for x in versions.values()))
    proof['native']=dict(objects=external['objects'],references=external['references'],diagnostics=external['diagnosticCount'],pending=external['changeCount'],snapshots=external['snapshots'])
    proof['audit']=p.asset('audit')['data']
    proof['cabinet']=p.asset('uses','七号寿柜','--related','--summary')['data']
    proof['export']=p.call('export',preview=True)
    assert proof['export']['shots']==210 and proof['export']['durationMs']==600000 and not proof['export']['warnings']
    delivery=out/'作品.zip'
    p.call('export',output=str(delivery))
    with zipfile.ZipFile(delivery)as z:
        assert z.testzip() is None and z.namelist()==['01-小说原文.txt','02-剧本.fountain','03-分镜.csv']
        assert z.read(z.namelist()[0])==(FIX/'original.txt').read_bytes()
        assert len(list(csv.reader(io.StringIO(z.read(z.namelist()[2]).decode('utf-8-sig')))))==211
        proof['delivery']={k:sha(z.read(k))for k in z.namelist()}
    assert proof['delivery']==read(FIX/'delivery-hashes.json')
    assert not proof['audit']['pendingReview'] and not proof['audit']['changes']
    dump(out/'replay.json',proof)
    print('comparison',proof['comparison'],flush=True)
    assert not diff and len(events)==23
    return proof

if __name__=='__main__':
    replay(*sys.argv[1:])
