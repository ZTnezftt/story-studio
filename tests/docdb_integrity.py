"""Interrupt our own temporary CLI batch, recover, and test cross-client locks.
Run python3 tests/docdb_integrity.py [RESULT.json]. No existing project is used.
"""
import time
from docdb_common import *

def claim_test(p):
    native=[DOCDB,'-C',p.path,'--all','session']
    with p.lock('agent/exclusive'):
        assert p.db('session','status')['active']
        result=subprocess.run(native+['acquire'],capture_output=True,env=ENV,timeout=30)
        assert result.returncode!=0 and p.call('lock-status')['owner']=='agent/exclusive'
    grant=p.db('session','acquire',json.dumps(dict(ttlSeconds=120)))
    assert p.call('lock-status')['owner']=='docdb'
    try:
        p.request('lock',actor='human/ui',error='PROJECT_LOCKED')
        p.request('lock',actor='agent/contender',error='PROJECT_LOCKED')
    finally:
        subprocess.run(native+['release'],check=True,env=dict(ENV,DOCDB_SESSION=grant['sessionToken']),capture_output=True,timeout=30)
    assert not p.call('lock-status')['locked']
    return dict(studioBlocksNative=True,nativeBlocksHuman=True,nativeBlocksAgent=True)

def crash(p,tmp):
    count=192
    ops=[dict(target='workspace/proof/%04d.md'%j,base=0,set=dict(text='fragment %04d'%j))for j in range(count)]
    req=dict(requestId='interrupt-test',mode='edit',edits=ops)
    arg=tmp/'args.json'
    dump(arg,req)
    intent=p.path/'.docdb/pending.json'
    first=p.path/ops[0]['target']
    last=p.path/ops[-1]['target']
    p.key=p.call('lock',actor='agent/recovery',ttl=600)['session']
    proc=subprocess.Popen([STUDIO,p.path,'submit','@'+str(arg)],env=dict(ENV,STUDIO_SESSION=p.key),stdout=subprocess.PIPE,stderr=subprocess.PIPE)
    try:
        deadline=time.monotonic()+60
        # The first workspace file is installed after evidence and the event.
        # Terminate only our own short-lived child during this private test.
        while proc.poll() is None and time.monotonic()<deadline:
            if first.exists() and intent.exists():
                proc.kill()
                break
            time.sleep(0.0008)
        out,err=proc.communicate(timeout=10)
        assert proc.returncode<0 and intent.exists() and first.exists() and not last.exists(),(out[:100],err[:200])
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait(timeout=10)
    original=intent.read_bytes()
    manifest=json.loads(original)
    entries=manifest['entries']
    partial=len(list(first.parent.glob('*.md')))
    assert 0<partial<count
    for op in ('brief','check','status','review'):
        p.request(op,error='RECOVERY_REQUIRED')
    Project(p.path).request('recover',confirm=True,error='PROJECT_LOCKED')
    # A well-formed but shortened manifest must not publish a partial save.
    archive=intent.parent/('tx-'+manifest['id'])/'intent'
    assert not archive.samefile(intent) and archive.read_bytes()==original
    dump(intent,dict(manifest,entries=entries[:-1]))
    changed=intent.read_bytes()
    p.request('recover',confirm=True,error='RECOVERY_REQUIRED')
    assert intent.read_bytes()==changed and archive.read_bytes()==original
    assert len(list(first.parent.glob('*.md')))==partial
    # Even two matching manifests cannot omit a staged file.
    archive.write_bytes(changed)
    p.request('recover',confirm=True,error='RECOVERY_REQUIRED')
    assert intent.read_bytes()==archive.read_bytes()==changed
    assert len(list(first.parent.glob('*.md')))==partial
    archive.write_bytes(original)
    intent.write_bytes(original)
    # Simulate a second external change before recovery. It must survive.
    old=first.read_bytes()
    first.write_text('外部新稿，不能被恢复流程覆盖',encoding='utf8')
    p.request('recover',confirm=True,error='RECOVERY_REQUIRED')
    assert first.read_text(encoding='utf8')=='外部新稿，不能被恢复流程覆盖' and intent.exists()
    first.write_bytes(old)
    p.request('recover',confirm=True)
    assert not intent.exists()
    expected=p.request('submit',**req)
    assert expected['commit']==1 and p.call('receipt',requestId=req['requestId'])['record']==expected
    assert p.call('recover',confirm=True)['recovered']
    assert all((p.path/o['target']).read_text().endswith(o['set']['text'])for o in ops)
    verified=p.call('check')
    assert verified['saves']==1 and verified['objects']==verified['objectVersions']==count
    p.call('unlock')
    p.key=None
    assert not p.db('session','status')['active']
    return dict(batchFiles=len(entries),totalNotes=count,writtenWhenInterrupted=partial,blockedMixedReads=True,
                deniedOtherSession=True,shortManifestBlocked=True,unlistedCopiesBlocked=True,
                externalEditPreserved=True,verifiedAfterResume=verified['objects'],
                savesAfterRetry=verified['saves'],receiptMatched=True)

def run():
    with tempfile.TemporaryDirectory()as d:
        tmp=Path(d)
        p=Project(tmp/'project')
        p.call('init',title='恢复测试')
        return dict(lease=claim_test(p),recovery=crash(p,tmp))

if __name__=='__main__':
    proof=run()
    if len(sys.argv)>1:dump(sys.argv[1],proof)
    print(json.dumps(proof,ensure_ascii=False,indent=2))
