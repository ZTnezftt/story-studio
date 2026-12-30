"""Local smoke test. Uses only temporary directories and loopback networking."""
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import select
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT / 'bin/studio'
ENV = {k:v for k,v in os.environ.items() if k not in ('STUDIO_TOKEN','STUDIO_SESSION','STUDIO_ORIGIN','STUDIO_FORMAT')}
ENV['PATH'] = os.environ['PATH']  # DocDB initializes a dedicated Git repository.
client = urllib.request.build_opener(urllib.request.ProxyHandler({}))

def run(op, key=None, error=None, **fields):
    env = ENV if not key else dict(ENV, STUDIO_SESSION=key)
    result = subprocess.run([CLI,project,op,*([json.dumps(fields)] if fields else [])],env=env,capture_output=True,timeout=20)
    res = json.loads(result.stdout)
    if error:
        assert not res['ok'] and res['error']['code']==error,(op,error,res.get('error'))
        return
    assert res['ok'] and not result.returncode,(op,res.get('error'))
    return res['data']

def api(method,path,key=None,payload=None,status=200):
    headers={'Authorization':'Bearer '+info['token'],'Content-Type':'application/json'}
    if key: headers['X-Studio-Session']=key
    req=urllib.request.Request(info['address']+'/'+path,method=method,headers=headers,
                               data=json.dumps(payload).encode() if payload else None)
    try: resp=client.open(req,timeout=20)
    except urllib.error.HTTPError as e: resp=e
    body=json.load(resp)
    assert resp.status==status,(path,resp.status,body.get('error'))
    return body.get('data')

def compete(i):
    q=subprocess.run([CLI,project,'lock',json.dumps(dict(actor='agent/'+str(i)))],capture_output=True,env=ENV,timeout=15)
    return json.loads(q.stdout)

def expect_watch(message):
    ready, _, _ = select.select([srv.stderr], [], [], 10)
    assert ready and message in srv.stderr.readline(), message

def exercise():
    line=ids['dialogue']
    with ThreadPoolExecutor(max_workers=12) as pool:
        results=list(pool.map(compete,range(12)))
    assert sum(x['ok'] for x in results)==1
    assert all(x['ok'] or x['error']['code']=='PROJECT_LOCKED' for x in results)
    owner=next(x['data']['session'] for x in results if x['ok'])
    assert run('lock-status')['locked']
    assert api('GET','lock')['locked']
    api('POST','lock',status=423)
    api('PATCH','objects/'+line,payload={'base':1,'set':{'text':'conflict'},'requestId':'blocked'},status=423)
    run('submit',error='PROJECT_LOCKED',actor='agent/other')
    run('renew',owner)
    run('unlock',owner)
    print('12 CLI writers, one owner, competing HTTP writer rejected')
    human=api('POST','lock?ttl=60')['session']
    api('POST','renew',human)
    run('lock',actor='agent/reader',error='PROJECT_LOCKED')
    run('unlock',owner,error='SESSION_INVALID')
    for i in (1,2):
        obj=api('GET','catalog?target='+line)['items'][0]
        payload={'base':obj['version'],'baseHash':obj['hash'],'set':{'text':'new text '+str(i)},'requestId':'edit-'+str(i)}
        reply=api('PATCH','objects/'+line,human,payload)
        assert reply==api('PATCH','objects/'+line,human,payload)
    assert run('read',target=line)['object']['version']==3
    current=api('GET','catalog?target='+line)['items'][0]
    api('PATCH','objects/'+line,human,dict(payload,base=3,requestId='different'),409)
    assert current['data']['text']=='new text 2'
    api('POST','unlock',human)
    print('human can revise twice, idempotent retry, stale content rejected')
    # A fresh process discovers facts without any conversation handoff.
    new=run('lock',actor='agent/new')['session']
    ctx=run('brief')
    item=ctx['recent'][0]
    assert item['id']==line and item['after']==3 and item['actor']=='human/ui'
    refs=run('refs',target=item['id'],workspace='both')
    assert {r['kind'] for r in refs['users']}=={'audio','about'}
    assert all(r['usesVersion']==1 for r in refs['users'])
    run('restore',new,target=line,version=1,error='PROTECTED')
    assert run('history',target=ids['board'],scope='tree',after=4)['items']==[]
    note='workspace/review.md'
    path=project/note
    path.write_text('A')
    p=run('sync',new)
    path.write_text('B')
    expect_watch(b"pending external changes")
    assert run('brief')['pendingFiles'][0]['path']==note
    run('sync',new,confirm=True,requestId='sync',previewId=p['previewId'],error='PREVIEW_CHANGED')
    proof=run('sync',new)['previewId']
    run('sync',new,confirm=True,requestId='sync',previewId=proof)
    expect_watch(b"no pending external changes")
    assert run('read',target=note)['object']['fields']['text']=='B'
    assert 'workspace/' not in json.dumps(api('GET','changes?after=4'))
    run('unlock',new)
    print('fresh process, pinned references, protected manual edit, detection-only watch and sync confirmation')
    abandoned=run('lock',actor='agent/exit',ttl=1)['session']
    run('lock',actor='agent/new',error='PROJECT_LOCKED')
    time.sleep(1.15)
    successor=api('POST','lock')['session']
    run('renew',abandoned,error='SESSION_INVALID')
    run('unlock',abandoned,error='SESSION_INVALID')
    api('POST','unlock',successor)
    assert (project/'.git').is_dir() and (project/'docdb.json').is_file() and not list(project.glob('*.sqlite*'))
    print('expiry, stale credential rejection, DocDB-only project, no SQLite')

if __name__=='__main__':
    with tempfile.TemporaryDirectory() as d:
        project=Path(d)/'test'
        ids=run('demo')
        srv=subprocess.Popen([CLI,project,'serve','{"port":0,"watch":true}'],
                             stdout=subprocess.PIPE,stderr=subprocess.PIPE,env=ENV)
        try:
            info=json.loads(srv.stdout.readline())
            assert info['address'].startswith('http://127.0.0.1:')
            exercise()
            owner=api('POST','lock')['session']
        finally:
            srv.terminate()
            srv.wait(timeout=10)
        shutdown=srv.stderr.read()
        assert b'unlock' in shutdown and b'lease' in shutdown and owner.encode() not in shutdown, shutdown
        assert run('lock-status')['locked']
        run('unlock',owner)
        print('watch reports recovery, service shutdown preserves lease and explains unlock')
