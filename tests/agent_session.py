"""Local write leases and private output destinations. No external services."""
import json
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

from agent_workflow import FLOW, note, run
from agent_workflow_edges import CFG, PLAN
from docdb_common import ENV, STUDIO, Project, dump, read
from original_episodes import original


def invoke(*args, fail=False, env=ENV, stdin=None):
    result = subprocess.run(list(map(str,args)), env=env, capture_output=True, text=True,
                            timeout=60, input=stdin)
    assert bool(result.returncode)==fail, (args[:3],result.returncode,result.stderr[:140],result.stdout[:155])
    return result


def verify(tmp):
    p=Project(tmp/'project')
    p.call('init',title='临时目录')
    output=tmp/'私有目录 with spaces'
    output.mkdir(mode=0o700)
    folder=str(output)+'/'
    actor='agent/short'
    lock=['--with-lock',actor]
    cli=[STUDIO,p.path]
    flow=[sys.executable,'-B',FLOW,p.path]

    def generated(result):
        header='studio output '
        assert result.stderr.startswith(header), result.stderr
        file=Path(json.loads(result.stderr[len(header):]))
        assert file.parent==output.resolve() and file.stat().st_mode & 0o777==0o600
        return file

    def scoped(*args, fail=False, env=ENV):
        result=invoke(*cli,*args,*lock,'--format','json',env=env,fail=fail)
        assert 'STUDIO_SESSION=' not in result.stdout and '"session":' not in result.stdout
        return json.loads(result.stdout)

    episodes=[]
    for i in range(1,102):
        scene=dict(key=f's{i}',location='走廊',time='日',setting='内景',cast=['甲'],
                   blocks=[dict(key=f'b{i}',kind='action',text='开窗。')])
        episodes.append(dict(key=f'e{i}',title=f'第{i}集',scenes=[scene]))
    req=dict(mode='create',requestId='script',product=dict(format='screenplay/1',
                                                          title='分页',episodes=episodes))
    path=tmp/'request.json'
    dump(path,req)
    submit=['submit','@'+str(path)]
    file=tmp/'existing'
    file.write_text('keep')
    for flags in [('--json-out',file),('--compact','--full-out',file),
                  ('--json-out',str(p.path)+'/'),('--compact','--full-out',str(tmp/'absent')+'/')]:
        invoke(*cli,*submit,*lock,*flags,fail=True)
    assert file.read_text()=='keep' and p.call('brief')['through']==0
    assert not p.call('lock-status')['locked']
    with p.lock('agent/busy'):
        assert scoped(*submit,fail=True)['error']['code']=='PROJECT_LOCKED'
        env=dict(ENV,STUDIO_SESSION=p.key)
        assert scoped(*submit,env=env,fail=True)['error']['code']=='INVALID_REQUEST'
        assert p.call('lock-status')['owner']=='agent/busy'
    assert scoped('submit','{}',fail=True)['ok'] is False
    assert not p.call('lock-status')['locked']
    for invalid in [dict(actor='agent/mismatch'),dict(session='invalid')]:
        assert scoped('submit',json.dumps(invalid),fail=True)['error']['code']=='INVALID_REQUEST'
    assert scoped('save','{"preview":true}',fail=True)['error']['code']=='INVALID_REQUEST'
    with_output=invoke(*cli,*submit,*lock,'--format','agent','--json-out',folder)
    stored=read(generated(with_output))
    assert 'summary' in with_output.stdout and 'op="submit"' in with_output.stdout and stored['ok'] and 'session' not in stored['data']
    assert scoped(*submit)==stored and not p.call('lock-status')['locked']
    script=stored['data']
    for arg in [dict(parent=script['id']),dict(kind='episode')]:
        page=p.call('catalog',fields=['id','key'],**arg)
        assert page['nextOffset']==100 and len(page['items'])==100
        last=p.call('catalog',offset=page['nextOffset'],at=page['at'],fields=['key'],**arg)
        assert last['items']==[dict(key='e101')] and 'nextOffset' not in last
        assert p.call('catalog',limit=40,**arg)['nextOffset']==40
    assert p.call('catalog',kind='block')['nextOffset']==40
    b=script['keys']['b1']
    change=dict(requestId='save', ops=[dict(op='update',id=b,ifMatch=p.call('get',id=b)['ifMatch'],
                                            set=dict(text='合窗。'))])
    assert scoped('save',json.dumps(change))['ok']
    assert not p.call('lock-status')['locked']
    assert not scoped('save',json.dumps(dict(change,requestId='stale')),fail=True)['ok']
    assert not p.call('lock-status')['locked']
    imported=scoped('import',json.dumps(dict(novelText='第一章\n新的一天',title='临时',requestId='import')))
    assert imported['ok'] and not p.call('lock-status')['locked']
    for flags in [('brief','--json-out'),('brief','--compact','--full-out'),
                  ('asset','boards','--json-out')]:
        files=[generated(invoke(*cli,*flags,folder)) for _ in range(2)]
        assert files[0]!=files[1] and read(files[0])==read(files[1])
    stream=invoke(*cli,'--json-out',folder,stdin='{"op":"brief"}\n{"op":"lock-status"}\n')
    assert generated(stream).read_text()==stream.stdout
    count=len(list(output.iterdir()))
    invoke(*cli,'read','{"target":"bad"}','--compact','--full-out',folder,fail=True)
    assert len(list(output.iterdir()))==count
    alias=tmp/'alias'
    alias.symlink_to(p.path/'studio', target_is_directory=True)
    for directory in (str(alias)+'/../',str(p.path)+'/'):
        invoke(*cli,'asset','boards','--json-out',directory,fail=True)
        invoke(*cli,'brief','--compact','--full-out',directory,fail=True)
        invoke(*flow,'context',1,'--out',directory,fail=True)
    assert not list(p.path.glob('studio-*.json'))
    with p.lock('agent/editor'):
        note(p,CFG,'{"集数":1}',"cfg")
        note(p,PLAN,'第1集 开窗',"plan")
    ctx=generated(invoke(*flow,'context',1,'--config',CFG,'--plan',PLAN,'--after',0,'--out',folder))
    assert read(ctx)['spec']['config']==CFG and read(ctx)['spec']['plan']==PLAN
    draft=tmp/'draft'
    dump(draft,original(1))
    save=['save',ctx,draft,'--request-id','ep1',*lock]
    with p.lock('agent/editor'):
        run(p,*save,error='STUDIO_SESSION')
        assert p.call('lock-status')['owner']=='agent/editor'
    run(p,*save,'--cite','unknown','bad',error='--note')
    assert not p.call('lock-status')['locked']
    first=invoke(*flow,*save,'--format','json','--out',folder)
    assert read(generated(first))==json.loads(first.stdout)
    assert not p.call('lock-status')['locked']
    assert '已核回执' in run(p,*save)
    assert not p.call('lock-status')['locked'] and p.call('check')['verified']


if __name__=='__main__':
    with TemporaryDirectory() as path:
        verify(Path(path))
    print('Temporary locks, competition, release on failure, 101 index rows and unique outputs OK')
