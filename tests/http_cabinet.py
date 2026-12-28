"""Repeat the previous A–E cabinet tests with real HTTP, CLI and the asset Skill.
Usage: python3 tests/http_cabinet.py BASE OUT.json
"""
from docdb_common import *
from cabinet import copy,work_edits,sync,BLOCK
import management

@contextmanager
def server(p):
    srv=subprocess.Popen([STUDIO,p.path,'serve','{"port":0}'],stdout=subprocess.PIPE,env=ENV)
    try:
        management.info=json.loads(srv.stdout.readline())
        assert management.info['address'].startswith('http://127.0.0.1:')
        yield management.api
    finally:
        srv.terminate()
        srv.wait(timeout=10)

def observe(p,key,expected):
    para,=p.list('catalog',target=key)
    screen,=p.list('catalog',kind='screenplay')
    source=p.call('read',target=screen['id'])['object']['basis']
    history=p.list('history',target=source['target'],scope='tree',after=source['at'])
    assert len(history)==1 and history[0]['id']==key and history[0]['version']==2
    before=p.call('read',target=key,at=source['at'])['object']
    assert para['protected'] and para['version']==2
    rows={k:p.list('catalog',kind=k,limit=500) for k in ('block','shot','asset')}
    def changed(row):
        return [r for r in row['refs'] if r['version']!=r['observedVersion']]
    def changed_refs(kind):
        return {x['key']:[r['kind'],r['version'],r['observedVersion']]for x in rows[kind]for r in changed(x)}
    blocks={x['id']for x in rows['block'] if any(r['target']==key for r in x['refs'])}
    matches=[x for x in rows['shot'] if any(r['target'] in blocks for r in x['refs'])]
    selected={}
    for x in matches:
        episode,no=x['key'][1:].split('m')
        info=p.asset('shot',episode,no)['data']
        assert info['key']==x['key']and info['shotId']==x['id']
        selected[x['key']]=[a['name']for a in info['assets']]
    audit=p.asset('audit')['data']
    assert not audit['pendingReview'] and not audit['issues']
    cards=sorted(x['data']['name']for x in rows['asset']if x['type']=='element-v2' and changed(x))
    observed=dict(paragraph=para['key'],before=before['fields']['text'],after=para['data']['text'],
                  scriptRefVersionChanges=changed_refs('block'),shotSourceVersionChanges=changed_refs('shot'),
                  shotsSelectedThroughScript=selected,assetEvidenceChanges=cards,assetReview=audit['review'],
                  shotsWithReviewAssets=audit['reviewShotCount'])
    compare=dict(expected,assetEvidenceChanges=sorted(expected['assetEvidenceChanges']))
    assert observed==compare,{k:(v,compare[k])for k,v in observed.items() if v!=compare[k]}
    direct=p.list('impact',workspace='both',maxBytes=4096)
    assert {x['id']for x in direct if x['collection']!='notes'}=={x['id']for group in rows.values()for x in group if changed(x)}
    return dict(matchesLegacy=True,observed=observed,basisAt=source['at'],detectedViaNovelHistory=history[0]['commit'],
                operator=history[0]['actor'],directIncludingNotes=len(direct))

def run(base,out):
    cases=read(FIX/'legacy-cabinet.json')
    proof={}
    with tempfile.TemporaryDirectory() as d:
        for case in 'ABCD':
            p=copy(base,Path(d)/case)
            expected=cases[case]
            item,=p.list('find',query=dict(collection='paragraphs',filter=dict(key=expected['paragraph'])))
            key=item['id']
            with server(p) as api:
                before=api('GET','catalog?target='+key)['items'][0]
                assert before['data']['text']==expected['before']
                if case=='D':
                    work_edits(p,{expected['paragraph']:expected['after']})
                    assert api('GET','catalog?target='+key)['items']==[before]
                    assert p.call('live',target=key)['data']['fields']['text']==expected['after']
                session=api('POST','lock?ttl=300')['session']
                try:
                    p.request('lock',actor='agent/next',error='PROJECT_LOCKED')
                    payload=dict(base=before['version'],baseHash=before['hash'],set=dict(text=expected['after']),requestId='ui-'+case)
                    if case=='D':
                        api('PATCH','objects/'+key,session,payload,409)
                    else:
                        result=api('PATCH','objects/'+key,session,payload)
                        assert result==api('PATCH','objects/'+key,session,payload)
                finally:
                    api('POST','unlock',session)
                if case=='D':
                    with p.lock('human/files'):
                        assert sync(p,'files-D')==24
                assert api('GET','catalog?target='+key)['items'][0]['data']['text']==expected['after']
                assert 'workspace/' not in json.dumps(api('GET','refs?target='+key))
            proof[case]=observe(p,key,expected)
            print('legacy match',case,proof[case]['operator'],flush=True)
            if case=='B':
                # Reopen after the UI exits. Use the new paragraph revision
                # and confirm only the single edited block.
                with p.lock('agent/writer'):
                    block,=p.list('find',query=dict(collection='blocks',filter=dict(key='e4b16')))
                    edit=p.edit(block['id'],dict(text=BLOCK),refs=[dict(target=key,kind='adapted_from',version=2)])
                    p.save(dict(mode='edit',requestId='script-E',edits=[edit]),25)
                proof['E']=observe(Project(p.path),key,cases['E'])
                print('legacy match E, after script edit',flush=True)
            dump(Path(out),proof)
    assert len(proof)==5 and proof['B']['observed']==proof['D']['observed']

if __name__=='__main__':
    run(*sys.argv[1:])

