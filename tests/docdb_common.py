"""CLI acceptance helpers. Every operation starts a new process."""
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from contextlib import contextmanager
from pathlib import Path

ROOT=Path(__file__).resolve().parents[1]
STUDIO=ROOT/'bin/studio'
DOCDB=ROOT/'bin/docdb'
PREPARE=ROOT/'.agents/skills/story-project/scripts/prepare.py'
ENV={k:v for k,v in os.environ.items() if not k.startswith(('STUDIO_', 'DOCDB_', 'GIT_'))}
ENV['PYTHONDONTWRITEBYTECODE']='1'

def read(p):
    return json.loads(Path(p).read_bytes())

def dump(p,o):
    Path(p).write_text(json.dumps(o,indent=2,ensure_ascii=False)+'\n',encoding='utf8')

def sha(b):
    return hashlib.sha256(b).hexdigest()

def cmd(*args):
    c=subprocess.run([str(a)for a in args],capture_output=True,env=ENV,timeout=240)
    if c.returncode:
        raise ValueError((c.stderr or c.stdout).decode()[:800])
    return json.loads(c.stdout)

class Project:
    def __init__(self,path):
        self.path=Path(path).resolve()
        self.key=None

    def request(self,op,error=None,**params):
        env=dict(ENV,STUDIO_SESSION=self.key) if self.key else ENV
        with tempfile.TemporaryDirectory() as folder:
            f=Path(folder)/'input.json'
            dump(f,params)
            c=subprocess.run([STUDIO,self.path,op,'@'+str(f)],capture_output=True,env=env,timeout=240)
        if not c.stdout:
            raise RuntimeError(c.stderr.decode()[:500])
        v=json.loads(c.stdout)
        if error:
            assert c.returncode and v['error']['code']==error,(op,error,v.get('error'))
        elif c.returncode or not v['ok']:
            raise RuntimeError((op,v.get('error')))
        return v

    def call(self,op,**params):
        return self.request(op,**params)['data']

    def list(self,op,**params):
        rows=[]
        while True:
            result=self.request(op,**params)
            page=result['data']
            rows.extend(page['items'])
            if page.get('hasMore') or (op in ('find','context','aggregate','refs') and page.get('next')):
                params['cursor']=page['next']
                if op in ('find','context','aggregate','refs') and 'at' not in params and 'version' not in params and 'formalVersion' not in params:
                    params['at']=result['at']
            elif 'nextOffset' in page:
                params['offset']=page['nextOffset']
            else:
                return rows

    def asset(self,*args):
        return cmd(STUDIO,self.path,'asset',*args)

    def db(self,*args):
        return cmd(DOCDB,'-C',self.path,'--all',*args)

    @contextmanager
    def lock(self,actor):
        assert self.key is None
        self.key=self.call('lock',actor=actor,ttl=1200)['session']
        try:
            yield
        finally:
            self.call('unlock')
            self.key=None

    def save(self,req,expected=None):
        preview=self.call('preview',**req)
        resp=self.request('submit',**req)
        assert preview['changes']>0
        assert resp['data']['summary']==dict(preview['summary'], requestId=req['requestId']), (
            'preview/submit summaries disagree', preview['summary'], resp['data']['summary'])
        if expected is not None:
            assert resp['commit']==expected
        assert self.call('receipt',requestId=req['requestId'])['record']==resp
        return resp['data']

    def review(self):
        summary=self.call('review')
        args={'reviewToken':summary['token'],'limit':500,'maxBytes':1048576}
        files,objects=[],[]
        while True:
            page=self.call('project-diff',**args)
            assert not page.get('incomplete')
            files.extend(x['path']for x in page['files'])
            objects.extend(x['id']for x in page['objects'])
            if not page['hasMore']:break
            args['cursor']=page['next']
        assert len(files)==len(set(files))==page['fileCount']==sum(summary[k]for k in ('added','modified','deleted'))
        assert len(objects)==len(set(objects))==page['objectCount']
        return summary,files,objects

    def snapshot(self,message,expected_stale=0):
        summary,files,objects=self.review()
        assert summary['changedReferences']==expected_stale
        out=self.call('snapshot',message=message,reviewToken=summary['token'],confirm=True)
        assert out['created'] and self.call('status')['uncommittedFiles']==0
        return dict(version=out['version'],git=out['git'],files=len(files),objects=len(objects),stale=out['changedReferences'])

    def edit(self,ident,fields,**kw):
        old=self.call('read',target=ident)
        return dict(target=ident,base=old['object']['version'],baseHash=old['hash'],set=fields,**kw)

def load_revisions(path):
    """Read DocDB evidence independently of Studio's index."""
    p=Path(path)
    records=[]
    head=read(p/'studio/meta/project.json')
    key=head['head']
    while key:
        f=p/'studio/meta/events'/(key+'.json')
        assert sha(f.read_bytes())==key
        e=read(f)
        records.append(e)
        key=e['parent']
    records.reverse()
    versions={}
    for j,e in enumerate(records,1):
        assert e['seq']==j
        for c in e['changes']:
            if not c['after']:continue
            key=c['evidence']
            f=p/'.docdb/snapshots'/(key+'.json')
            assert sha(f.read_bytes())==key
            snap=read(f)
            x=snap['data']
            assert x['id']==snap['target']==c['id'] and x['commit']==j
            if x['kind'] in ('asset','type'):
                x.pop('type')
                x['fields']={'data':x.pop('data')}
            elif x['kind'] in ('note','comment'):
                x['fields']={'text':x.pop('text')}
            versions[x['id'],x['version']]=x
    assert head['seq']==len(records)
    return versions,records

def normalized(objs):
    """Only generated IDs and ID-dependent checkout signatures vary on replay."""
    ids={}
    for i,x in objs.items():
        if 'key'in x:ids[i]=x['key']
        elif x['kind']in ('novel','screenplay'):ids[i]=x['kind']
    for i,x in objs.items():
        if x['kind']=='storyboard':ids[i]='board:'+ids[x['basis']['target']]
        elif i.startswith('assets/shot-use-v4/'):ids[i]='use:'+ids[x['refs'][0]['target']]
    def convert(v):
        if isinstance(v,str):return ids.get(v,v)
        if isinstance(v,dict):return {k:convert(t)for k,t in v.items()}
        if isinstance(v,list):return [convert(t)for t in v]
        return v
    out={}
    for i,x in objs.items():
        v=convert(x)
        if 'basis'in v:
            assert v['basis'].pop('project') and v['basis'].pop('snapshot')
        assert v['id'] not in out
        out[v['id']]=sha(json.dumps(v,ensure_ascii=False,sort_keys=True,separators=(',',':')).encode())
    return out
